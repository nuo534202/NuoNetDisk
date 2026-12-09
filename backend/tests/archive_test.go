package tests

import (
	"strings"
	"testing"

	archiveutil "github.com/nuonuo/nuonetdisk/internal/archive"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

func TestSanitizeSegment(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "report.txt", "report.txt"},
		{"slash", "a/b", "a_b"},
		{"backslash", `a\b`, "a_b"},
		{"traversal", "..", "_"},
		{"dot", ".", "_"},
		{"empty", "   ", "_"},
		{"control", "a\x00b", "a_b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := archiveutil.SanitizeSegment(tt.input); got != tt.want {
				t.Errorf("SanitizeSegment(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSanitizePath(t *testing.T) {
	got := archiveutil.SanitizePath("a/../b/c")
	want := "a/_/b/c"
	if got != want {
		t.Errorf("SanitizePath = %q, want %q", got, want)
	}
}

func TestUniqueName(t *testing.T) {
	used := map[string]struct{}{}

	first := archiveutil.UniqueName(used, "photo.jpg")
	second := archiveutil.UniqueName(used, "photo.jpg")
	third := archiveutil.UniqueName(used, "photo.jpg")
	if first != "photo.jpg" || second != "photo (2).jpg" || third != "photo (3).jpg" {
		t.Fatalf("unexpected file names: %q %q %q", first, second, third)
	}

	dir1 := archiveutil.UniqueName(used, "Photos/")
	dir2 := archiveutil.UniqueName(used, "Photos/")
	if dir1 != "Photos/" || dir2 != "Photos (2)/" {
		t.Fatalf("unexpected directory names: %q %q", dir1, dir2)
	}

	nested1 := archiveutil.UniqueName(used, "A/report.txt")
	nested2 := archiveutil.UniqueName(used, "A/report.txt")
	if nested1 != "A/report.txt" || nested2 != "A/report (2).txt" {
		t.Fatalf("unexpected nested names: %q %q", nested1, nested2)
	}
}

func TestZipFilename(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Photos", "Photos.zip"},
		{"a/b", "a_b.zip"},
		{"archive.zip", "archive.zip"},
		{"", "download.zip"},
	}
	for _, tt := range tests {
		if got := archiveutil.ZipFilename(tt.input); got != tt.want {
			t.Errorf("ZipFilename(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestContentDisposition(t *testing.T) {
	ascii := httputil.ContentDisposition("attachment", "report.txt")
	if !strings.Contains(ascii, "attachment") || !strings.Contains(ascii, "report.txt") {
		t.Errorf("unexpected ASCII header: %q", ascii)
	}

	unicode := httputil.ContentDisposition("attachment", "caf\u00e9.txt")
	if !strings.Contains(unicode, "filename*=utf-8''") {
		t.Errorf("expected RFC 5987 encoding, got %q", unicode)
	}

	malicious := httputil.ContentDisposition("attachment", "a\r\nX-Injected: yes.txt")
	if strings.ContainsAny(malicious, "\r\n") {
		t.Errorf("header injection not prevented: %q", malicious)
	}
}
