package pluginhost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/playnux/core/pluginapi"
)

const (
	defaultReadLimit   = 4 << 20
	defaultSearchLimit = 500
	maxSearchDepth     = 8
)

// FileSystem is the default implementation of the files capability. The Core
// delivers it to plugins that declare CapabilityFileSystem; no plugin opens
// the disk on its own.
type FileSystem struct {
	ReadLimit   int64
	SearchLimit int
}

// NewFileSystem creates the broker with conservative limits.
func NewFileSystem() *FileSystem {
	return &FileSystem{ReadLimit: defaultReadLimit, SearchLimit: defaultSearchLimit}
}

func (fs *FileSystem) HomeDir() (string, error) {
	return os.UserHomeDir()
}

func (fs *FileSystem) ReadFile(ctx context.Context, path string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resolved, err := resolvePath(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("filesystem: %s is a directory", resolved)
	}
	max := fs.ReadLimit
	if max <= 0 {
		max = defaultReadLimit
	}
	if limit <= 0 || limit > max {
		limit = max
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("filesystem: %s exceeds the %d byte limit", resolved, limit)
	}
	return data, nil
}

var errSearchLimit = errors.New("result limit reached")

func (fs *FileSystem) Search(ctx context.Context, request pluginapi.SearchRequest) ([]pluginapi.FileInfo, error) {
	if len(request.Roots) == 0 {
		return nil, fmt.Errorf("filesystem: provide at least one root")
	}
	limit := request.Limit
	if limit <= 0 || (fs.SearchLimit > 0 && limit > fs.SearchLimit) {
		limit = fs.SearchLimit
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	depth := request.MaxDepth
	if depth <= 0 {
		depth = 3
	}
	if depth > maxSearchDepth {
		depth = maxSearchDepth
	}
	names := newLookup(request.Names, false)
	extensions := newLookup(request.Extensions, true)

	results := make([]pluginapi.FileInfo, 0)
	appendEntry := func(path string, entry os.DirEntry) {
		if len(results) >= limit {
			return
		}
		if len(names) > 0 && !names[strings.ToLower(entry.Name())] {
			return
		}
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if len(extensions) > 0 && !extensions[extension] {
			return
		}
		info, err := entry.Info()
		if err != nil {
			return
		}
		results = append(results, pluginapi.FileInfo{
			Path:     path,
			Name:     entry.Name(),
			Size:     info.Size(),
			Modified: info.ModTime(),
		})
	}

	for _, rawRoot := range request.Roots {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		root, err := resolvePath(rawRoot)
		if err != nil {
			continue
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if path == root {
				return nil
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			currentDepth := strings.Count(relative, string(filepath.Separator)) + 1
			if entry.IsDir() {
				if currentDepth >= depth || strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			appendEntry(path, entry)
			if len(results) >= limit {
				return errSearchLimit
			}
			return nil
		})
		if err != nil && !errors.Is(err, errSearchLimit) {
			return results, err
		}
		if len(results) >= limit {
			break
		}
	}
	return results, nil
}

func newLookup(values []string, extensions bool) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	lookup := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if extensions && !strings.HasPrefix(value, ".") {
			value = "." + value
		}
		lookup[value] = true
	}
	return lookup
}

// resolvePath expands "~" and returns a clean absolute path. Relative paths
// are resolved from the Core's current directory.
func resolvePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("filesystem: empty path")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}
