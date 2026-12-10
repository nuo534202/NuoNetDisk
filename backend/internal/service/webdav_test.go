package service

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestWebDAVBodyReaderAcceptsExactLength(t *testing.T) {
	reader := NewWebDAVBodyReader(strings.NewReader("hello"), 5)
	var output strings.Builder
	if _, err := io.Copy(&output, reader); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if output.String() != "hello" || reader.Invalid() {
		t.Fatalf("output=%q invalid=%v", output.String(), reader.Invalid())
	}
}

func TestWebDAVBodyReaderRejectsIncompleteBody(t *testing.T) {
	reader := NewWebDAVBodyReader(strings.NewReader("hi"), 5)
	if _, err := io.Copy(io.Discard, reader); !errors.Is(err, io.ErrUnexpectedEOF) || !reader.Invalid() {
		t.Fatalf("err=%v invalid=%v", err, reader.Invalid())
	}
}

func TestWebDAVBodyReaderRejectsOversizedBody(t *testing.T) {
	reader := NewWebDAVBodyReader(strings.NewReader("hello world"), 5)
	if _, err := io.Copy(io.Discard, reader); !errors.Is(err, os.ErrInvalid) || !reader.Invalid() {
		t.Fatalf("err=%v invalid=%v", err, reader.Invalid())
	}
}

func TestSplitWebDAVPathCleansTraversal(t *testing.T) {
	got := splitWebDAVPath("/../safe/../name.txt")
	want := []string{"name.txt"}
	if strings.Join(got, "/") != strings.Join(want, "/") {
		t.Fatalf("path=%v want=%v", got, want)
	}
	if splitWebDAVPath("/") != nil {
		t.Fatal("root path should produce no segments")
	}
}
