package service

import (
	"strings"
	"testing"
)

func TestDetectMimeTypeUsesContent(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	if got := detectMimeType("photo.png", png); got != "image/png" {
		t.Errorf("png = %q", got)
	}

	html := []byte("<!DOCTYPE html><html><body>hello</body></html>")
	if got := detectMimeType("page.html", html); !strings.HasPrefix(got, "text/html") {
		t.Errorf("html = %q", got)
	}
}

func TestDetectMimeTypeRejectsSpoofedExtension(t *testing.T) {
	html := []byte("<!DOCTYPE html><html><script>alert(1)</script></html>")
	got := detectMimeType("innocent.png", html)
	if strings.HasPrefix(got, "image/") {
		t.Fatalf("client-controlled extension was trusted: %q", got)
	}
	if !strings.HasPrefix(got, "text/html") {
		t.Errorf("expected HTML to be detected, got %q", got)
	}
}

func TestDetectMimeTypeOfficeContainers(t *testing.T) {
	zipHeader := []byte("PK\x03\x04\x14\x00\x00\x00")
	wantDocx := "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	if got := detectMimeType("report.docx", zipHeader); got != wantDocx {
		t.Errorf("docx = %q, want %q", got, wantDocx)
	}

	wantXlsx := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if got := detectMimeType("sheet.xlsx", zipHeader); got != wantXlsx {
		t.Errorf("xlsx = %q, want %q", got, wantXlsx)
	}
}

func TestDetectMimeTypeTextExtensions(t *testing.T) {
	if got := detectMimeType("notes.txt", []byte("hello")); got != "text/plain" {
		t.Errorf("txt = %q", got)
	}
	if got := detectMimeType("data.json", []byte(`{"a":1}`)); got != "application/json" {
		t.Errorf("json = %q", got)
	}
	if got := detectMimeType("logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)); got != "image/svg+xml" {
		t.Errorf("svg = %q", got)
	}
}

func TestDetectMimeTypeUnknownBinary(t *testing.T) {
	got := detectMimeType("blob.bin", []byte{0x00, 0x01, 0x02, 0x03})
	if got != "application/octet-stream" {
		t.Errorf("unknown binary = %q", got)
	}
}
