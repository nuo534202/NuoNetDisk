package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

type fakeArchiveFileStore struct {
	byIDs     []*model.File
	recursive []repository.FileRecursiveRow
}

func (f *fakeArchiveFileStore) ListByIDs(context.Context, uuid.UUID, []uuid.UUID) ([]*model.File, error) {
	return f.byIDs, nil
}

func (f *fakeArchiveFileStore) ListFilesRecursive(context.Context, uuid.UUID, []uuid.UUID) ([]repository.FileRecursiveRow, error) {
	return f.recursive, nil
}

type fakeArchiveFolderStore struct {
	byID        *model.Folder
	byIDs       []*model.Folder
	descendants []repository.FolderDescendant
}

func (f *fakeArchiveFolderStore) GetByID(context.Context, uuid.UUID, uuid.UUID) (*model.Folder, error) {
	if f.byID == nil {
		return nil, model.ErrNotFound
	}
	return f.byID, nil
}

func (f *fakeArchiveFolderStore) ListByIDs(context.Context, uuid.UUID, []uuid.UUID) ([]*model.Folder, error) {
	return f.byIDs, nil
}

func (f *fakeArchiveFolderStore) ListDescendants(context.Context, uuid.UUID, []uuid.UUID) ([]repository.FolderDescendant, error) {
	return f.descendants, nil
}

type fakeStorage struct {
	objects map[string]string
}

func (f *fakeStorage) Upload(context.Context, string, io.Reader, int64, string) error { return nil }
func (f *fakeStorage) Download(_ context.Context, key string) (io.ReadSeekCloser, error) {
	content, ok := f.objects[key]
	if !ok {
		return nil, errors.New("missing object")
	}
	return fakeSeekCloser{strings.NewReader(content)}, nil
}

type fakeSeekCloser struct {
	*strings.Reader
}

func (fakeSeekCloser) Close() error                                        { return nil }
func (f *fakeStorage) Stat(context.Context, string) (int64, string, error) { return 0, "", nil }
func (f *fakeStorage) Delete(context.Context, string) error                { return nil }
func (f *fakeStorage) Copy(context.Context, string, string) error          { return nil }
func (f *fakeStorage) HealthCheck(context.Context) error                   { return nil }

func newTestFile(name, key string) *model.File {
	return &model.File{
		ID:         uuid.New(),
		Name:       name,
		ObjectKey:  key,
		Size:       int64(len(key)),
		UpdatedAt:  time.Now(),
		IsDeleted:  false,
		MimeType:   "text/plain",
		SHA256Hash: "hash",
	}
}

func TestPlanBatchArchiveAndWrite(t *testing.T) {
	root := &model.Folder{ID: uuid.New(), Name: "Trip"}
	sub := &model.Folder{ID: uuid.New(), Name: "Day 1"}
	photo := newTestFile("photo.jpg", "obj-photo")
	notes := newTestFile("notes.txt", "obj-notes")

	files := &fakeArchiveFileStore{
		byIDs: []*model.File{notes},
		recursive: []repository.FileRecursiveRow{
			{RootID: root.ID, FolderPath: "Trip/Day 1", File: photo},
		},
	}
	folders := &fakeArchiveFolderStore{
		byIDs: []*model.Folder{root},
		descendants: []repository.FolderDescendant{
			{RootID: root.ID, ID: root.ID, Name: root.Name, RelPath: "Trip"},
			{RootID: root.ID, ID: sub.ID, Name: sub.Name, RelPath: "Trip/Day 1"},
		},
	}
	store := &fakeStorage{objects: map[string]string{
		"obj-photo": "photo-bytes",
		"obj-notes": "notes-bytes",
	}}

	svc := NewArchiveService(files, folders, store)
	plan, err := svc.PlanBatchArchive(context.Background(), uuid.New(), []uuid.UUID{notes.ID}, []uuid.UUID{root.ID})
	if err != nil {
		t.Fatalf("PlanBatchArchive failed: %v", err)
	}

	names := make([]string, len(plan.Entries))
	for i, entry := range plan.Entries {
		names[i] = entry.Name
	}
	want := []string{"Trip/", "Trip/Day 1/", "Trip/Day 1/photo.jpg", "notes.txt"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("entries = %v, want %v", names, want)
	}

	var buf bytes.Buffer
	if err := svc.Write(context.Background(), &buf, plan); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	contents := map[string]string{}
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			contents[file.Name] = ""
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", file.Name, err)
		}
		var data bytes.Buffer
		_, copyErr := io.Copy(&data, rc)
		closeErr := rc.Close()
		if copyErr != nil || closeErr != nil {
			t.Fatalf("read %s: copy=%v close=%v", file.Name, copyErr, closeErr)
		}
		contents[file.Name] = data.String()
	}

	if contents["Trip/Day 1/photo.jpg"] != "photo-bytes" {
		t.Errorf("photo content = %q", contents["Trip/Day 1/photo.jpg"])
	}
	if contents["notes.txt"] != "notes-bytes" {
		t.Errorf("notes content = %q", contents["notes.txt"])
	}
	if _, ok := contents["Trip/"]; !ok {
		t.Error("missing root directory entry")
	}
}

func TestPlanBatchArchiveDeduplicatesSelectedFilesInFolders(t *testing.T) {
	root := &model.Folder{ID: uuid.New(), Name: "Docs"}
	file := newTestFile("report.pdf", "obj-report")

	files := &fakeArchiveFileStore{
		byIDs: []*model.File{file},
		recursive: []repository.FileRecursiveRow{
			{RootID: root.ID, FolderPath: "Docs", File: file},
		},
	}
	folders := &fakeArchiveFolderStore{
		byIDs: []*model.Folder{root},
		descendants: []repository.FolderDescendant{
			{RootID: root.ID, ID: root.ID, Name: root.Name, RelPath: "Docs"},
		},
	}
	svc := NewArchiveService(files, folders, &fakeStorage{})

	plan, err := svc.PlanBatchArchive(context.Background(), uuid.New(), []uuid.UUID{file.ID}, []uuid.UUID{root.ID})
	if err != nil {
		t.Fatalf("PlanBatchArchive failed: %v", err)
	}

	count := 0
	for _, entry := range plan.Entries {
		if entry.Name == "Docs/report.pdf" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one report entry, got %d entries: %+v", count, plan.Entries)
	}
}

func TestPlanBatchArchiveUniqueFileNames(t *testing.T) {
	first := newTestFile("a.txt", "obj-1")
	second := newTestFile("a.txt", "obj-2")
	files := &fakeArchiveFileStore{byIDs: []*model.File{first, second}}
	svc := NewArchiveService(files, &fakeArchiveFolderStore{}, &fakeStorage{})

	plan, err := svc.PlanBatchArchive(context.Background(), uuid.New(), []uuid.UUID{first.ID, second.ID}, nil)
	if err != nil {
		t.Fatalf("PlanBatchArchive failed: %v", err)
	}

	if plan.Entries[0].Name != "a.txt" || plan.Entries[1].Name != "a (2).txt" {
		t.Fatalf("unexpected names: %q %q", plan.Entries[0].Name, plan.Entries[1].Name)
	}
	if !strings.HasSuffix(plan.Filename, ".zip") {
		t.Errorf("filename = %q", plan.Filename)
	}
}

func TestPlanBatchArchiveSanitizesNames(t *testing.T) {
	file := newTestFile("../evil.txt", "obj-evil")
	files := &fakeArchiveFileStore{byIDs: []*model.File{file}}
	svc := NewArchiveService(files, &fakeArchiveFolderStore{}, &fakeStorage{})

	plan, err := svc.PlanBatchArchive(context.Background(), uuid.New(), []uuid.UUID{file.ID}, nil)
	if err != nil {
		t.Fatalf("PlanBatchArchive failed: %v", err)
	}

	name := plan.Entries[0].Name
	if strings.Contains(name, "/") || name == ".." || name == "." {
		t.Fatalf("unsafe zip entry name: %q", name)
	}
}

func TestPlanBatchArchiveRejectsMissingItems(t *testing.T) {
	files := &fakeArchiveFileStore{byIDs: []*model.File{newTestFile("a.txt", "obj")}}
	svc := NewArchiveService(files, &fakeArchiveFolderStore{}, &fakeStorage{})

	_, err := svc.PlanBatchArchive(context.Background(), uuid.New(), []uuid.UUID{uuid.New(), uuid.New()}, nil)
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	_, err = svc.PlanBatchArchive(context.Background(), uuid.New(), nil, []uuid.UUID{uuid.New()})
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing folder, got %v", err)
	}

	_, err = svc.PlanBatchArchive(context.Background(), uuid.New(), nil, nil)
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty selection, got %v", err)
	}
}

func TestPlanFolderArchiveUsesFolderName(t *testing.T) {
	folder := &model.Folder{ID: uuid.New(), Name: "Photos"}
	folders := &fakeArchiveFolderStore{
		byID: folder,
		descendants: []repository.FolderDescendant{
			{RootID: folder.ID, ID: folder.ID, Name: folder.Name, RelPath: "Photos"},
		},
	}
	svc := NewArchiveService(&fakeArchiveFileStore{}, folders, &fakeStorage{})

	plan, err := svc.PlanFolderArchive(context.Background(), uuid.New(), folder.ID)
	if err != nil {
		t.Fatalf("PlanFolderArchive failed: %v", err)
	}
	if plan.Filename != "Photos.zip" {
		t.Errorf("filename = %q, want Photos.zip", plan.Filename)
	}
}

func TestWriteReportsMissingObjects(t *testing.T) {
	plan := &ArchivePlan{
		Filename: "test.zip",
		Entries:  []ArchiveEntry{{Name: "missing.txt", ObjectKey: "missing-key"}},
	}
	svc := NewArchiveService(&fakeArchiveFileStore{}, &fakeArchiveFolderStore{}, &fakeStorage{})

	var buf bytes.Buffer
	if err := svc.Write(context.Background(), &buf, plan); err == nil {
		t.Fatal("expected Write to fail for a missing object")
	}
}
