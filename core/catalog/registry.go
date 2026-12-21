// Package catalog reads the official catalog registry.json and applies the
// security rules before any download: known category, exact SemVer version,
// HTTPS URL, and exact SHA-256. Several items may share one repository; each
// has its own version and hash.
package catalog

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Category is a category accepted by the catalog.
type Category string

const (
	CategoryStore    Category = "store"
	CategoryMetadata Category = "metadata"
	CategoryMisc     Category = "misc"
	CategoryTheme    Category = "theme"
)

func (c Category) valid() bool {
	switch c {
	case CategoryStore, CategoryMetadata, CategoryMisc, CategoryTheme:
		return true
	}
	return false
}

// Entry is an approved plugin or theme. Repository may repeat across entries.
// Author, Icon, and Updated are the store card metadata; they stay optional so
// entries approved before them keep working.
type RegistryEntry struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Category      Category `json:"category"`
	Version       string   `json:"version"`
	DownloadURL   string   `json:"downloadUrl"`
	SHA256        string   `json:"sha256"`
	Signature     string   `json:"signature"`
	KeyID         string   `json:"keyId,omitempty"`
	Repository    string   `json:"repository,omitempty"`
	Author        string   `json:"author,omitempty"`
	Description   string   `json:"description,omitempty"`
	ReadmeURL     string   `json:"readmeUrl,omitempty"`
	Homepage      string   `json:"homepage,omitempty"`
	Icon          string   `json:"icon,omitempty"`
	Updated       string   `json:"updated,omitempty"`
	ReviewStatus  string   `json:"reviewStatus,omitempty"`
	ReviewVersion string   `json:"reviewVersion,omitempty"`
}

// Registry is the catalog root document.
type Registry struct {
	SchemaVersion int             `json:"schemaVersion"`
	Entries       []RegistryEntry `json:"entries"`
}

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)
	semverPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	shaPattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	keyIDPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

// Validate refuses the whole registry if any entry breaks the contract. The
// message names the id so the PR is easy to fix.
func (r Registry) Validate() error {
	if r.SchemaVersion != 1 {
		return fmt.Errorf("catalog: schemaVersion must be 1")
	}
	seen := make(map[string]bool, len(r.Entries))
	for index, entry := range r.Entries {
		if err := entry.Validate(); err != nil {
			return fmt.Errorf("catalog: entries[%d]: %w", index, err)
		}
		if seen[entry.ID] {
			return fmt.Errorf("catalog: duplicate id %q", entry.ID)
		}
		seen[entry.ID] = true
	}
	return nil
}

// Validate checks one entry.
func (e RegistryEntry) Validate() error {
	return e.validate(false)
}

// ValidateUnsigned checks one entry without requiring an Ed25519 signature
// (used only for local loopback development catalogs).
func (e RegistryEntry) ValidateUnsigned() error {
	return e.validate(true)
}

func (e RegistryEntry) validate(allowUnsigned bool) error {
	if !idPattern.MatchString(e.ID) {
		return fmt.Errorf("invalid id %q", e.ID)
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("%s: empty name", e.ID)
	}
	if !e.Category.valid() {
		return fmt.Errorf("%s: invalid category %q", e.ID, e.Category)
	}
	if !semverPattern.MatchString(e.Version) {
		return fmt.Errorf("%s: version %q is not exact SemVer", e.ID, e.Version)
	}
	if err := validateHTTPS(e.ID, "downloadUrl", e.DownloadURL); err != nil {
		return err
	}
	if !shaPattern.MatchString(e.SHA256) {
		return fmt.Errorf("%s: sha256 must be 64 lowercase hex characters", e.ID)
	}
	if !allowUnsigned && !validSignature(e.Signature) {
		return fmt.Errorf("%s: signature must be a 64-byte base64 Ed25519 signature", e.ID)
	}
	if e.KeyID != "" && !keyIDPattern.MatchString(e.KeyID) {
		return fmt.Errorf("%s: invalid keyId %q", e.ID, e.KeyID)
	}
	if e.Repository != "" && !repoPattern.MatchString(e.Repository) {
		return fmt.Errorf("%s: repository must be owner/repo", e.ID)
	}
	if e.Homepage != "" {
		if err := validateHTTPS(e.ID, "homepage", e.Homepage); err != nil {
			return err
		}
	}
	if e.ReadmeURL != "" {
		if len(e.ReadmeURL) > 2048 {
			return fmt.Errorf("%s: readmeUrl exceeds 2048 characters", e.ID)
		}
		if err := validateHTTPS(e.ID, "readmeUrl", e.ReadmeURL); err != nil {
			return err
		}
	}
	if len(e.Description) > 280 {
		return fmt.Errorf("%s: description exceeds 280 characters", e.ID)
	}
	if len(e.Author) > 80 {
		return fmt.Errorf("%s: author exceeds 80 characters", e.ID)
	}
	if e.ReviewStatus != "" && e.ReviewStatus != "investigating" {
		return fmt.Errorf("%s: invalid reviewStatus %q", e.ID, e.ReviewStatus)
	}
	if e.ReviewStatus != "" && e.ReviewVersion == "" {
		return fmt.Errorf("%s: reviewVersion is required with reviewStatus", e.ID)
	}
	if e.ReviewStatus == "" && e.ReviewVersion != "" {
		return fmt.Errorf("%s: reviewVersion requires reviewStatus", e.ID)
	}
	if e.ReviewVersion != "" && !semverPattern.MatchString(e.ReviewVersion) {
		return fmt.Errorf("%s: reviewVersion %q is not exact SemVer", e.ID, e.ReviewVersion)
	}
	if e.Icon != "" {
		if err := validateHTTPS(e.ID, "icon", e.Icon); err != nil {
			return err
		}
	}
	// The store shows the date as-is, so the registry has to send a plain
	// YYYY-MM-DD value instead of a free-form timestamp.
	if e.Updated != "" {
		if _, err := time.Parse("2006-01-02", e.Updated); err != nil {
			return fmt.Errorf("%s: updated must be a YYYY-MM-DD date", e.ID)
		}
	}
	return nil
}

func validSignature(value string) bool {
	decoded, err := base64.StdEncoding.DecodeString(value)
	return err == nil && len(decoded) == ed25519.SignatureSize
}

func validateHTTPS(id, field, value string) error {
	parsed, err := url.Parse(value)
	host := parsed.Hostname()
	isLoopbackHTTP := parsed.Scheme == "http" && (host == "127.0.0.1" || host == "localhost" || host == "::1")
	if err != nil || (parsed.Scheme != "https" && !isLoopbackHTTP) || parsed.Host == "" {
		return fmt.Errorf("%s: %s must be an HTTPS URL", id, field)
	}
	if parsed.User != nil {
		return fmt.Errorf("%s: %s must not contain credentials", id, field)
	}
	return nil
}

// ErrVersionReused means an approved version tried to change its artifact.
var ErrVersionReused = errors.New("version already published with another hash or URL")

// ValidateUpdate compares the new registry with the base branch one. It is the
// lock that prevents swapping the package while keeping the same version.
func ValidateUpdate(next, previous Registry) error {
	before := make(map[string]RegistryEntry, len(previous.Entries))
	for _, entry := range previous.Entries {
		before[entry.ID] = entry
	}
	for _, entry := range next.Entries {
		old, ok := before[entry.ID]
		if !ok {
			continue
		}
		if CompareSemver(entry.Version, old.Version) < 0 {
			return fmt.Errorf("%s: version %s is older than the published %s", entry.ID, entry.Version, old.Version)
		}
		if entry.Version == old.Version && (entry.SHA256 != old.SHA256 || entry.DownloadURL != old.DownloadURL || entry.Signature != old.Signature || entry.KeyID != old.KeyID) {
			return fmt.Errorf("%s: %w %s", entry.ID, ErrVersionReused, old.Version)
		}
	}
	return nil
}

// CompareSemver returns -1 when left is older than right, 0 when both
// versions are equal, and 1 when left is newer. Both values must be SemVer.
func CompareSemver(left, right string) int {
	a, apre := semverParts(left)
	b, bpre := semverParts(right)
	for index := range a {
		if a[index] != b[index] {
			return a[index] - b[index]
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

func semverParts(version string) ([3]int, string) {
	base := strings.SplitN(version, "+", 2)[0]
	pre := ""
	if index := strings.Index(base, "-"); index >= 0 {
		pre = base[index+1:]
		base = base[:index]
	}
	var result [3]int
	for index, part := range strings.SplitN(base, ".", 3) {
		if index > 2 {
			break
		}
		value := 0
		for _, digit := range part {
			value = value*10 + int(digit-'0')
		}
		result[index] = value
	}
	return result, pre
}
