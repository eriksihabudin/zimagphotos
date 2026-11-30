package web

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RootInfo describes a browsable root directory exposed to the UI.
type RootInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// FSEntry describes a single file or directory in a directory listing.
type FSEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"isDir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	IsMedia bool      `json:"isMedia"`
}

// FSListResponse is returned by GET /api/fs/list.
type FSListResponse struct {
	Path    string    `json:"path"`
	Parent  string    `json:"parent,omitempty"`
	Entries []FSEntry `json:"entries"`
}

var mediaExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
	".webp": true, ".heic": true, ".heif": true, ".avif": true,
	".bmp": true, ".tif": true, ".tiff": true, ".dng": true,
	".raw": true, ".cr2": true, ".cr3": true, ".nef": true,
	".arw": true, ".orf": true, ".rw2": true, ".pef": true,
	".mp4": true, ".mov": true, ".m4v": true, ".mkv": true,
	".avi": true, ".webm": true, ".3gp": true, ".mts": true,
	".m2ts": true, ".mpg": true, ".mpeg": true, ".wmv": true,
}

// ResolveBrowseRoots returns the allowed browse roots from env or common NAS mount points.
func ResolveBrowseRoots(env string) []RootInfo {
	var candidates []string
	if strings.TrimSpace(env) != "" {
		for _, part := range strings.Split(env, ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				candidates = append(candidates, filepath.Clean(p))
			}
		}
	} else {
		candidates = []string{"/photos", "/data", "/media", "/DATA"}
	}

	var roots []RootInfo
	seen := make(map[string]bool)
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil || seen[abs] {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			continue
		}
		seen[abs] = true
		name := filepath.Base(abs)
		if abs == "/" {
			name = "Root (/)"
		}
		roots = append(roots, RootInfo{Name: name, Path: abs})
	}

	if len(roots) == 0 {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			roots = append(roots, RootInfo{Name: "Home", Path: home})
		} else {
			roots = append(roots, RootInfo{Name: "Root (/)", Path: "/"})
		}
	}
	return roots
}

// IsPathAllowed checks whether targetPath is inside one of the allowed roots.
func IsPathAllowed(targetPath string, roots []RootInfo) bool {
	abs, err := filepath.Abs(filepath.Clean(targetPath))
	if err != nil {
		return false
	}
	for _, r := range roots {
		rootAbs, err := filepath.Abs(filepath.Clean(r.Path))
		if err != nil {
			continue
		}
		if rootAbs == "/" {
			return true
		}
		if abs == rootAbs || strings.HasPrefix(abs, rootAbs+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// ListDirectory lists subdirectories and files inside dirPath.
func ListDirectory(dirPath string, roots []RootInfo, showHidden bool) (FSListResponse, error) {
	if strings.TrimSpace(dirPath) == "" && len(roots) > 0 {
		dirPath = roots[0].Path
	}
	abs, err := filepath.Abs(filepath.Clean(dirPath))
	if err != nil {
		return FSListResponse{}, fmt.Errorf("invalid path: %w", err)
	}
	if !IsPathAllowed(abs, roots) {
		return FSListResponse{}, fmt.Errorf("path %q is outside allowed browse roots", abs)
	}

	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		return FSListResponse{}, fmt.Errorf("read directory: %w", err)
	}

	entries := make([]FSEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		isDir := de.IsDir()
		ext := strings.ToLower(filepath.Ext(name))
		entries = append(entries, FSEntry{
			Name:    name,
			Path:    filepath.Join(abs, name),
			IsDir:   isDir,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			IsMedia: !isDir && mediaExtensions[ext],
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	parent := ""
	p := filepath.Dir(abs)
	if p != abs && IsPathAllowed(p, roots) {
		parent = p
	}

	return FSListResponse{
		Path:    abs,
		Parent:  parent,
		Entries: entries,
	}, nil
}
