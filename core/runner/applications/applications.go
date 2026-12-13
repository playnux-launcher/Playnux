// Package applications resolves the external clients declared by plugins.
package applications

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/playnux/core/sources/contracts"
)

type application struct {
	name     string
	binaries []string
	flatpak  string
	scheme   string
}

// Registry keeps the catalog built from the plugin manifests. The Core knows no
// Steam, Heroic, or Legendary: it only resolves what was declared.
type Registry struct {
	mu      sync.RWMutex
	catalog map[store.ApplicationID]application
}

func NewRegistry() *Registry {
	return &Registry{catalog: make(map[store.ApplicationID]application)}
}

// Register adds a plugin's declarations. The first declaration of an ID wins,
// so two plugins that use the same client do not duplicate the status in the
// interface.
func (r *Registry) Register(specs []store.ApplicationSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, spec := range specs {
		if spec.ID == "" {
			continue
		}
		if _, exists := r.catalog[spec.ID]; exists {
			continue
		}
		r.catalog[spec.ID] = application{
			name:     spec.Name,
			binaries: append([]string(nil), spec.Binaries...),
			flatpak:  spec.Flatpak,
			scheme:   spec.Scheme,
		}
	}
}

func (r *Registry) Name(id store.ApplicationID) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.catalog[id].name
}

func (r *Registry) Command(id store.ApplicationID, args ...string) (string, []string, bool) {
	r.mu.RLock()
	app, ok := r.catalog[id]
	r.mu.RUnlock()
	if !ok {
		return "", nil, false
	}
	return resolve(app, args...)
}

func resolve(app application, args ...string) (string, []string, bool) {
	for _, binary := range app.binaries {
		if command, err := exec.LookPath(binary); err == nil {
			return command, args, true
		}
	}
	if app.flatpak != "" {
		if flatpak, err := exec.LookPath("flatpak"); err == nil && installed(flatpak, "info", app.flatpak) {
			return flatpak, append([]string{"run", app.flatpak}, args...), true
		}
	}
	// An AppImage or a distribution package can register a URI handler without a PATH entry.
	if app.scheme != "" && hasURIHandler(app.scheme) &&
		(len(args) == 0 || (len(args) == 1 && strings.HasPrefix(args[0], app.scheme+"://"))) {
		if opener, err := exec.LookPath("xdg-open"); err == nil {
			return opener, args, true
		}
	}
	return "", nil, false
}

func installed(command string, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	return exec.CommandContext(ctx, command, args...).Run() == nil
}

func hasURIHandler(scheme string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	output, err := exec.CommandContext(ctx, "xdg-mime", "query", "default", "x-scheme-handler/"+scheme).Output()
	id := strings.TrimSpace(string(output))
	if err != nil || filepath.Base(id) != id || !strings.HasSuffix(id, ".desktop") {
		return false
	}
	dirs := filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))
	if len(dirs) == 0 {
		dirs = []string{"/usr/local/share", "/usr/share"}
	}
	userData := os.Getenv("XDG_DATA_HOME")
	if userData == "" {
		if home, err := os.UserHomeDir(); err == nil {
			userData = filepath.Join(home, ".local", "share")
		}
	}
	if userData != "" {
		dirs = append([]string{userData}, dirs...)
	}
	for _, dir := range dirs {
		if entry, err := os.Stat(filepath.Join(dir, "applications", id)); err == nil && entry.Mode().IsRegular() {
			return true
		}
	}
	return false
}
