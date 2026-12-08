// Package archive contains pure helpers for building safe ZIP entry names.
package archive

import (
	"fmt"
	"strings"
)

// SanitizeSegment makes a single file or folder name safe to use as one path
// segment inside a ZIP archive. Path separators and control characters are
// replaced, and traversal segments are neutralised.
func SanitizeSegment(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if r == '/' || r == '\\' || r < 0x20 || r == 0x7f {
			b.WriteRune('_')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "_"
	}
	return cleaned
}

// SanitizePath sanitizes every segment of a slash-separated relative path.
func SanitizePath(path string) string {
	segments := strings.Split(path, "/")
	for i := range segments {
		segments[i] = SanitizeSegment(segments[i])
	}
	return strings.Join(segments, "/")
}

// UniqueName returns name if it is unused, otherwise appends " (2)", " (3)", ...
// before the file extension (or before the trailing slash for directories).
func UniqueName(used map[string]struct{}, name string) string {
	if _, exists := used[name]; !exists {
		used[name] = struct{}{}
		return name
	}

	isDir := strings.HasSuffix(name, "/")
	trimmed := strings.TrimSuffix(name, "/")
	directory := ""
	base := trimmed
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		directory = trimmed[:i+1]
		base = trimmed[i+1:]
	}

	if isDir {
		for n := 2; ; n++ {
			candidate := fmt.Sprintf("%s%s (%d)/", directory, base, n)
			if _, exists := used[candidate]; !exists {
				used[candidate] = struct{}{}
				return candidate
			}
		}
	}

	ext := ""
	if i := strings.LastIndex(base, "."); i > 0 {
		ext = base[i:]
		base = base[:i]
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s%s (%d)%s", directory, base, n, ext)
		if _, exists := used[candidate]; !exists {
			used[candidate] = struct{}{}
			return candidate
		}
	}
}

// ZipFilename derives a display filename for an archive from a folder name.
func ZipFilename(name string) string {
	base := SanitizeSegment(strings.TrimSpace(name))
	if base == "_" || base == "" {
		return "download.zip"
	}
	if strings.HasSuffix(strings.ToLower(base), ".zip") {
		return base
	}
	return base + ".zip"
}
