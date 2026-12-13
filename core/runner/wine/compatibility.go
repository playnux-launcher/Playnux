package wine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/sources/contracts"
)

// Runner is a Proton/Wine version found on the system.
type Runner struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Version     string `json:"version,omitempty"`
	Recommended bool   `json:"recommended"`
}

// DiscoverRunners lists Proton (Steam/GE) and the system Wine. The folders
// come from the store plugins; the runner knows no specific client.
func DiscoverRunners(toolDirectories []string, locations ...store.RuntimeLocations) []Runner {
	seen := make(map[string]bool)
	runners := make([]Runner, 0, 8)
	addProton := func(path string) {
		path = filepath.Clean(path)
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		if seen[path] {
			return
		}
		info, statErr := os.Stat(path)
		if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return
		}
		seen[path] = true
		runners = append(runners, Runner{
			Name:    protonLabel(path),
			Path:    path,
			Kind:    "proton",
			Version: protonBuild(path),
		})
	}

	var bases []string
	for _, locations := range locations {
		if locations == nil {
			continue
		}
		for _, root := range locations.Roots() {
			bases = append(bases, filepath.Join(root, "compatibilitytools.d"))
		}
		for _, library := range locations.LibraryDirectories() {
			bases = append(bases, filepath.Join(library, "common"))
		}
	}
	bases = append(bases, toolDirectories...)
	for _, base := range bases {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			path := filepath.Join(base, entry.Name(), "proton")
			if strings.Contains(strings.ToLower(entry.Name()), "proton") || protonBuild(path) != "" {
				addProton(path)
			}
		}
	}

	if wine, lookupErr := exec.LookPath("wine"); lookupErr == nil {
		runners = append(runners, Runner{
			Name: "System Wine",
			Path: wine,
			Kind: "wine",
		})
	}

	sort.SliceStable(runners, func(i, j int) bool {
		left, right := runners[i], runners[j]
		if left.Kind != right.Kind {
			return left.Kind == "proton"
		}
		leftVersion, rightVersion := stableVersion(left.Name), stableVersion(right.Name)
		if leftVersion != rightVersion {
			return leftVersion > rightVersion
		}
		return strings.ToLower(left.Name) > strings.ToLower(right.Name)
	})
	return runners
}

func protonBuild(executable string) string {
	path := filepath.Join(filepath.Dir(executable), "version")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 {
		return ""
	}
	build := protonArchitecture.ReplaceAllString(fields[1], "")
	if match := protonValveBuild.FindStringSubmatch(build); match != nil {
		return "Proton " + match[1]
	}
	if match := protonGEBuild.FindStringSubmatch(build); match != nil {
		return "GE-Proton" + match[1]
	}
	return ""
}

var (
	protonArchitecture = regexp.MustCompile(`(?i)-(x86_64(?:_v[0-9]+)?|arm64|aarch64)$`)
	protonValveBuild   = regexp.MustCompile(`(?i)^proton[- ](\d+\.\d+(?:-\d+[a-z0-9]*)?)$`)
	protonGEBuild      = regexp.MustCompile(`(?i)^GE-Proton[ -]?(\d+-\d+[a-z0-9]*)$`)
	protonDisplayName  = regexp.MustCompile(`(?im)^\s*"display_name"\s+"([^"
]+)"`)
)

func protonLabel(executable string) string {
	dir := filepath.Dir(executable)
	manifest := filepath.Join(dir, "compatibilitytool.vdf")
	if info, err := os.Stat(manifest); err == nil && info.Mode().IsRegular() && info.Size() <= 64<<10 {
		if data, err := os.ReadFile(manifest); err == nil {
			if match := protonDisplayName.FindSubmatch(data); match != nil {
				return strings.TrimSpace(string(match[1]))
			}
		}
	}
	if name := filepath.Base(dir); strings.Contains(strings.ToLower(name), "proton") {
		return name
	}
	if version := protonBuild(executable); version != "" {
		return version
	}
	return filepath.Base(dir)
}

var stableProton = regexp.MustCompile(`(?i)^Proton (\d+)\.(\d+)$`)

func stableVersion(name string) int {
	match := stableProton.FindStringSubmatch(name)
	if match == nil {
		return 0
	}
	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	return 1 + major*100 + minor
}

// ManualWindowsExecutable returns the .exe of a manually added game, when
// present. Manual games store the path in GameID, in Executable, or in the
// first argument, depending on the chosen file type.
func ManualWindowsExecutable(game *gamemodel.Game) string {
	if game == nil {
		return ""
	}
	candidates := make([]string, 0, 2+len(game.Arguments))
	if path := strings.TrimPrefix(game.GameID, "manual:"); path != game.GameID {
		candidates = append(candidates, path)
	}
	candidates = append(candidates, game.Executable)
	candidates = append(candidates, game.Arguments...)
	for _, path := range candidates {
		path = strings.TrimSpace(path)
		if path == "" || !strings.EqualFold(filepath.Ext(path), ".exe") {
			continue
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		return path
	}
	return ""
}

// WindowsExecutable resolves the Windows .exe behind a manual, Steam, GOG, or
// Epic game. GOG/Epic ask the store plugin for the location; Steam and manual
// games fall back to a shallow scan of the install folder.
func WindowsExecutable(game *gamemodel.Game, locators ...store.InstallLocator) string {
	if game == nil {
		return ""
	}
	if exe := ManualWindowsExecutable(game); exe != "" {
		return exe
	}
	if strings.EqualFold(filepath.Ext(game.Executable), ".exe") {
		if info, err := os.Stat(game.Executable); err == nil && !info.IsDir() {
			return game.Executable
		}
	}
	if len(locators) > 0 && locators[0] != nil {
		if install, ok := locators[0].LocateInstall(game.GameID); ok {
			if strings.EqualFold(install.Platform, "linux") {
				return ""
			}
			if info, err := os.Stat(install.InstallDirectory); err == nil && info.IsDir() {
				if exe := install.ExecutablePath(); exe != "" && strings.EqualFold(filepath.Ext(exe), ".exe") {
					if info, err := os.Stat(exe); err == nil && !info.IsDir() {
						return exe
					}
				}
				if exe := findExecutable(install.InstallDirectory, game.Name); exe != "" {
					return exe
				}
			}
		}
	}
	if game.InstallDirectory != "" {
		if info, err := os.Stat(game.InstallDirectory); err == nil && info.IsDir() {
			return findExecutable(game.InstallDirectory, game.Name)
		}
	}
	return ""
}

var ignoredExecutableWords = []string{
	"unins", "setup", "install", "redist", "vcredist", "dxsetup", "dxwebsetup",
	"crash", "report", "launcher_installer", "eula", "activation",
}

func findExecutable(root, name string) string {
	candidates := make(map[string]string)
	title := executableKey(name)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			if rel != "." {
				depth := len(strings.Split(filepath.ToSlash(rel), "/"))
				if depth >= 3 {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".exe") {
			return nil
		}
		lower := strings.ToLower(filepath.Base(path))
		for _, word := range ignoredExecutableWords {
			if strings.Contains(lower, word) {
				return nil
			}
		}
		key := executableKey(strings.TrimSuffix(lower, ".exe"))
		current := candidates[key]
		if current == "" || (is64BitPath(path) && !is64BitPath(current)) {
			candidates[key] = path
		}
		return nil
	})
	if candidate := candidates[title]; candidate != "" {
		return candidate
	}
	if len(candidates) == 1 {
		for _, candidate := range candidates {
			return candidate
		}
	}
	return ""
}

func executableKey(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(name))
}

func is64BitPath(path string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		switch strings.ToLower(segment) {
		case "x64", "win64", "64bit", "x86_64":
			return true
		}
	}
	return false
}

// Apply builds an isolated Proton/Wine invocation. Native store launchers stay
// the default; a custom runner is only used when the user explicitly selects
// it (manual games also honour the automatic Proton mode).
// Wiring connects Wine to the store plugin capabilities without coupling the
// runner to a specific builtin.
type Wiring struct {
	InstallLocator  store.InstallLocator
	Locations       []store.RuntimeLocations
	ToolDirectories []string
}

func Apply(options *launcher.Options, game *gamemodel.Game, dataDir string, wiring ...Wiring) error {
	if game == nil || options == nil {
		return nil
	}
	runner := strings.TrimSpace(options.Runner)
	protonPath := strings.TrimSpace(options.ProtonPath)
	if runner == "" {
		runner = "auto"
	}

	if runner == "auto" && ManualWindowsExecutable(game) == "" {
		return nil
	}
	var locator store.InstallLocator
	var locations []store.RuntimeLocations
	var toolDirectories []string
	if len(wiring) > 0 {
		locator = wiring[0].InstallLocator
		locations = wiring[0].Locations
		toolDirectories = wiring[0].ToolDirectories
	}
	exe := WindowsExecutable(game, locator)
	if runner == "wine" {
		if exe == "" {
			return fmt.Errorf("could not locate this game's Windows executable")
		}
		wine, err := exec.LookPath("wine")
		if err != nil {
			return fmt.Errorf("system Wine was not found")
		}
		options.Command = wine
		options.CommandArgs = []string{exe}
		if options.Directory == "" {
			options.Directory = filepath.Dir(exe)
		}
		return nil
	}

	if runner == "auto" {
		if exe == "" {
			return nil
		}
		for _, candidate := range DiscoverRunners(toolDirectories, locations...) {
			if candidate.Kind == "proton" {
				protonPath = candidate.Path
				break
			}
		}
		if protonPath == "" {
			return nil
		}
		runner = "proton"
	}
	if runner != "proton" {
		return fmt.Errorf("unknown compatibility runner")
	}
	if exe == "" {
		return fmt.Errorf("could not locate this game's Windows executable")
	}
	info, err := os.Stat(protonPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("the selected Proton is missing or is not executable")
	}

	prefix := filepath.Join(dataDir, "compatdata", prefixID(game.ID))
	if err := os.MkdirAll(prefix, 0o700); err != nil {
		return fmt.Errorf("create Proton prefix: %w", err)
	}
	options.Command = protonPath
	options.CommandArgs = []string{"run", exe}
	options.Environment = map[string]string{
		"STEAM_COMPAT_DATA_PATH":           prefix,
		"STEAM_COMPAT_CLIENT_INSTALL_PATH": steamInstallRoot(protonPath, locations),
	}
	if options.Directory == "" {
		options.Directory = filepath.Dir(exe)
	}
	return nil
}

func prefixID(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

func steamInstallRoot(protonPath string, locations []store.RuntimeLocations) string {
	var roots []string
	for _, location := range locations {
		if location != nil {
			roots = append(roots, location.Roots()...)
		}
	}
	for _, root := range roots {
		if strings.HasPrefix(protonPath, root+string(filepath.Separator)) {
			return root
		}
	}
	if len(roots) > 0 {
		return roots[0]
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".steam/root")
}

// RunnerName returns the readable name of a Proton/Wine version from its path.
func RunnerName(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if filepath.Base(path) == "proton" {
		if build := protonBuild(path); build != "" {
			name := protonLabel(path)
			if strings.Contains(strings.ToLower(name), "experimental") || strings.Contains(strings.ToLower(name), "hotfix") {
				return name + " (" + build + ")"
			}
			return build
		}
		return protonLabel(path)
	}
	return filepath.Base(path)
}
