package tests

import (
	"errors"
	"net/http"
	"testing"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/pkg/httputil"
)

func TestEscapeLikePattern(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"report", "report"},
		{"100%", `100\%`},
		{"a_b", `a\_b`},
		{`a\b`, `a\\b`},
		{`%_\`, `\%\_\\`},
	}
	for _, tt := range tests {
		if got := repository.EscapeLikePattern(tt.input); got != tt.want {
			t.Errorf("EscapeLikePattern(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestServiceErrorStatus(t *testing.T) {
	status, code := httputil.ServiceErrorStatus(model.ErrShareLocked)
	if status != http.StatusUnauthorized || code != "SHARE_LOCKED" {
		t.Errorf("ErrShareLocked mapped to %d %q", status, code)
	}

	status, code = httputil.ServiceErrorStatus(model.ErrNotFound)
	if status != http.StatusNotFound || code != "NOT_FOUND" {
		t.Errorf("ErrNotFound mapped to %d %q", status, code)
	}

	status, code = httputil.ServiceErrorStatus(errors.New("boom"))
	if status != http.StatusInternalServerError || code != "INTERNAL_ERROR" {
		t.Errorf("unknown error mapped to %d %q", status, code)
	}
}
