package service

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

func TestParseUploadConflict(t *testing.T) {
	tests := []struct {
		input string
		want  UploadConflictStrategy
	}{
		{"", ConflictError},
		{"error", ConflictError},
		{"rename", ConflictRename},
		{" REPLACE ", ConflictReplace},
		{"Skip", ConflictSkip},
	}
	for _, tt := range tests {
		got, err := ParseUploadConflict(tt.input)
		if err != nil {
			t.Fatalf("ParseUploadConflict(%q) returned error: %v", tt.input, err)
		}
		if got != tt.want {
			t.Errorf("ParseUploadConflict(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}

	if _, err := ParseUploadConflict("overwrite"); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected invalid conflict policy error, got %v", err)
	}
}

func TestNumberedUploadName(t *testing.T) {
	tests := []struct {
		name   string
		number int
		want   string
	}{
		{"report.txt", 1, "report (1).txt"},
		{"archive.tar.gz", 2, "archive.tar (2).gz"},
		{"README", 3, "README (3)"},
		{"café.txt", 1, "café (1).txt"},
	}
	for _, tt := range tests {
		if got := numberedUploadName(tt.name, tt.number); got != tt.want {
			t.Errorf("numberedUploadName(%q, %d) = %q, want %q", tt.name, tt.number, got, tt.want)
		}
	}

	longName := strings.Repeat("a", 300) + ".txt"
	numbered := numberedUploadName(longName, 12)
	if count := utf8.RuneCountInString(numbered); count > 255 {
		t.Fatalf("numbered name has %d runes, want at most 255", count)
	}
	if !strings.HasSuffix(numbered, " (12).txt") {
		t.Fatalf("numbered name %q lost its suffix or extension", numbered)
	}
}
