package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestWithRootName(t *testing.T) {
	tests := []struct {
		relPath  string
		rootName string
		want     string
	}{
		{"Photos", "Photos", "Photos"},
		{"Photos/2026", "Photos (2)", "Photos (2)/2026"},
		{"Photos/2026/a.jpg", "Trips", "Trips/2026/a.jpg"},
	}
	for _, tt := range tests {
		if got := withRootName(tt.relPath, tt.rootName); got != tt.want {
			t.Errorf("withRootName(%q, %q) = %q, want %q", tt.relPath, tt.rootName, got, tt.want)
		}
	}
}

func TestUniqueUUIDs(t *testing.T) {
	a := uuid.New()
	b := uuid.New()

	result := uniqueUUIDs([]uuid.UUID{a, b, a, b, a})
	if len(result) != 2 {
		t.Fatalf("expected 2 unique IDs, got %d", len(result))
	}
	if result[0] != a || result[1] != b {
		t.Fatalf("uniqueUUIDs did not preserve order: %v", result)
	}
}
