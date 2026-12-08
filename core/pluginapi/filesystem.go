package pluginapi

import (
	"context"
	"time"
)

// FileInfo describes a file the Core found on behalf of a plugin.
type FileInfo struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// SearchRequest is the search instruction sent by the plugin. The plugin never
// walks the disk: it provides the roots, names, and extensions, and the Core
// returns the files it found.
type SearchRequest struct {
	Roots      []string `json:"roots"`
	Names      []string `json:"names,omitempty"`      // exact file names
	Extensions []string `json:"extensions,omitempty"` // extensions, with or without a dot
	MaxDepth   int      `json:"max_depth,omitempty"`  // depth from the root
	Limit      int      `json:"limit,omitempty"`
}

// FileSystem is the disk access capability granted by the Core. Only plugins
// that declare CapabilityFileSystem receive this interface; reads and searches
// are limited and executed by the Core.
type FileSystem interface {
	// HomeDir returns the user's home directory, so the plugin can build
	// paths without calling the operating system directly.
	HomeDir() (string, error)
	// ReadFile reads a file and returns its contents up to the given limit.
	ReadFile(ctx context.Context, path string, limit int64) ([]byte, error)
	// Search walks the requested roots and returns the files that match the
	// names or extensions.
	Search(ctx context.Context, request SearchRequest) ([]FileInfo, error)
}
