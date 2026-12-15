package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/auth"
	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

type fakeShareLinkStore struct {
	link         *model.ShareLink
	links        []*model.ShareLink
	incrementErr error
}

func (f *fakeShareLinkStore) Insert(context.Context, *model.ShareLink) error { return nil }

func (f *fakeShareLinkStore) GetByID(_ context.Context, id uuid.UUID, _ uuid.UUID) (*model.ShareLink, error) {
	if f.link == nil || f.link.ID != id {
		return nil, model.ErrNotFound
	}
	return f.link, nil
}

func (f *fakeShareLinkStore) GetByToken(_ context.Context, token string) (*model.ShareLink, error) {
	if f.link == nil || f.link.Token != token {
		return nil, model.ErrNotFound
	}
	return f.link, nil
}

func (f *fakeShareLinkStore) ListByUser(context.Context, uuid.UUID) ([]*model.ShareLink, error) {
	return f.links, nil
}

func (f *fakeShareLinkStore) IncrementDownloadCount(context.Context, uuid.UUID) error {
	if f.incrementErr != nil {
		return f.incrementErr
	}
	if f.link == nil {
		return model.ErrNotFound
	}
	f.link.DownloadCount++
	return nil
}

func (f *fakeShareLinkStore) Revoke(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type fakeShareFileStore struct {
	files map[uuid.UUID]*model.File
}

func (f *fakeShareFileStore) GetByID(_ context.Context, id uuid.UUID, _ uuid.UUID) (*model.File, error) {
	file, ok := f.files[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return file, nil
}

func (f *fakeShareFileStore) ListByFolder(_ context.Context, _ uuid.UUID, folderID *uuid.UUID, _ int, _ int, _ string, _ string) ([]*model.File, int, error) {
	var result []*model.File
	for _, file := range f.files {
		if folderID == nil {
			if file.ParentFolderID == nil {
				result = append(result, file)
			}
		} else if file.ParentFolderID != nil && *file.ParentFolderID == *folderID {
			result = append(result, file)
		}
	}
	return result, len(result), nil
}

type fakeShareFolderStore struct {
	folders      map[uuid.UUID]*model.Folder
	isDescendant map[string]bool
}

func descendantKey(ancestor, folder uuid.UUID) string {
	return ancestor.String() + "|" + folder.String()
}

func (f *fakeShareFolderStore) GetByID(_ context.Context, id uuid.UUID, _ uuid.UUID) (*model.Folder, error) {
	folder, ok := f.folders[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return folder, nil
}

func (f *fakeShareFolderStore) ListByParent(_ context.Context, _ uuid.UUID, parentID *uuid.UUID) ([]*model.Folder, error) {
	var result []*model.Folder
	for _, folder := range f.folders {
		if parentID == nil {
			if folder.ParentFolderID == nil {
				result = append(result, folder)
			}
		} else if folder.ParentFolderID != nil && *folder.ParentFolderID == *parentID {
			result = append(result, folder)
		}
	}
	return result, nil
}

func (f *fakeShareFolderStore) GetAncestors(_ context.Context, folderID uuid.UUID, _ uuid.UUID) ([]repository.AncestorRow, error) {
	folder, ok := f.folders[folderID]
	if !ok {
		return nil, model.ErrNotFound
	}

	var chain []repository.AncestorRow
	for folder != nil {
		chain = append(chain, repository.AncestorRow{
			ID:             folder.ID,
			Name:           folder.Name,
			ParentFolderID: folder.ParentFolderID,
		})
		if folder.ParentFolderID == nil {
			break
		}
		folder = f.folders[*folder.ParentFolderID]
	}

	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, nil
}

func (f *fakeShareFolderStore) IsDescendant(_ context.Context, folderID, ancestorID uuid.UUID, _ uuid.UUID) (bool, error) {
	return f.isDescendant[descendantKey(ancestorID, folderID)], nil
}

func newTestShareLink(resourceType model.ResourceType, resourceID uuid.UUID, passwordHash string) *model.ShareLink {
	return &model.ShareLink{
		ID:           uuid.New(),
		UserID:       uuid.New(),
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Token:        "share-token",
		Permission:   model.SharePermissionRead,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now(),
	}
}

func newTestFolder(name string, parent *uuid.UUID) *model.Folder {
	return &model.Folder{ID: uuid.New(), Name: name, ParentFolderID: parent}
}

func TestShareViewRequiresPassword(t *testing.T) {
	file := newTestFile("secret.txt", "obj-secret")
	hash, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	link := newTestShareLink(model.ResourceTypeFile, file.ID, hash)
	links := &fakeShareLinkStore{link: link}
	files := &fakeShareFileStore{files: map[uuid.UUID]*model.File{file.ID: file}}
	svc := NewShareService(links, files, &fakeShareFolderStore{}, &fakeStorage{objects: map[string]string{"obj-secret": "data"}}, "test-secret", time.Hour)

	view, err := svc.GetSharedView(context.Background(), link.Token, "", nil)
	if err != nil {
		t.Fatalf("GetSharedView failed: %v", err)
	}
	if !view.RequiresPassword {
		t.Fatal("expected requires_password")
	}
	if view.Resource != nil {
		t.Fatal("locked share must not expose resource data")
	}
	if view.Share.ResourceName != "" {
		t.Fatalf("locked share leaked resource name %q", view.Share.ResourceName)
	}

	access, _, err := svc.Unlock(context.Background(), link.Token, "correct horse")
	if err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}

	view, err = svc.GetSharedView(context.Background(), link.Token, access, nil)
	if err != nil {
		t.Fatalf("unlocked GetSharedView failed: %v", err)
	}
	if view.RequiresPassword || view.Resource == nil || view.Resource.File == nil {
		t.Fatal("expected unlocked file resource")
	}
	if view.Resource.File.Name != "secret.txt" {
		t.Errorf("file name = %q", view.Resource.File.Name)
	}

	if _, _, err := svc.Unlock(context.Background(), link.Token, "wrong"); !errors.Is(err, model.ErrShareLocked) {
		t.Fatalf("expected ErrShareLocked, got %v", err)
	}
}

func TestSharedFolderScopesBrowsingAndFiles(t *testing.T) {
	root := newTestFolder("Root", nil)
	child := newTestFolder("Child", &root.ID)
	outside := newTestFolder("Outside", nil)

	insideFile := newTestFile("inside.txt", "obj-inside")
	insideFile.ParentFolderID = &child.ID
	outsideFile := newTestFile("outside.txt", "obj-outside")
	outsideFile.ParentFolderID = &outside.ID

	link := newTestShareLink(model.ResourceTypeFolder, root.ID, "")
	links := &fakeShareLinkStore{link: link}
	files := &fakeShareFileStore{files: map[uuid.UUID]*model.File{
		insideFile.ID:  insideFile,
		outsideFile.ID: outsideFile,
	}}
	folders := &fakeShareFolderStore{
		folders: map[uuid.UUID]*model.Folder{
			root.ID:    root,
			child.ID:   child,
			outside.ID: outside,
		},
		isDescendant: map[string]bool{
			descendantKey(root.ID, child.ID): true,
		},
	}
	svc := NewShareService(links, files, folders, &fakeStorage{objects: map[string]string{
		"obj-inside":  "inside",
		"obj-outside": "outside",
	}}, "test-secret", time.Hour)

	view, err := svc.GetSharedView(context.Background(), link.Token, "", nil)
	if err != nil {
		t.Fatalf("GetSharedView failed: %v", err)
	}
	if view.Resource == nil || view.Resource.Folder == nil || view.Resource.Folder.ID != root.ID {
		t.Fatal("expected root folder view")
	}

	view, err = svc.GetSharedView(context.Background(), link.Token, "", &child.ID)
	if err != nil {
		t.Fatalf("subfolder view failed: %v", err)
	}
	if len(view.Resource.Breadcrumbs) != 2 {
		t.Fatalf("breadcrumbs = %+v", view.Resource.Breadcrumbs)
	}

	if _, err := svc.GetSharedView(context.Background(), link.Token, "", &outside.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected outside folder to be rejected, got %v", err)
	}

	reader, _, err := svc.OpenSharedFile(context.Background(), link.Token, insideFile.ID, "", false)
	if err != nil {
		t.Fatalf("inside file download failed: %v", err)
	}
	var data bytes.Buffer
	_, copyErr := io.Copy(&data, reader)
	closeErr := reader.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy=%v close=%v", copyErr, closeErr)
	}
	if data.String() != "inside" {
		t.Errorf("content = %q", data.String())
	}

	if _, _, err := svc.OpenSharedFile(context.Background(), link.Token, outsideFile.ID, "", false); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected outside file to be rejected, got %v", err)
	}
}

func TestSharedFileLinkOnlyServesItsFile(t *testing.T) {
	shared := newTestFile("shared.txt", "obj-shared")
	other := newTestFile("other.txt", "obj-other")
	link := newTestShareLink(model.ResourceTypeFile, shared.ID, "")
	links := &fakeShareLinkStore{link: link}
	files := &fakeShareFileStore{files: map[uuid.UUID]*model.File{
		shared.ID: shared,
		other.ID:  other,
	}}
	svc := NewShareService(links, files, &fakeShareFolderStore{}, &fakeStorage{objects: map[string]string{
		"obj-shared": "shared",
		"obj-other":  "other",
	}}, "test-secret", time.Hour)

	if _, _, err := svc.OpenSharedFile(context.Background(), link.Token, other.ID, "", false); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected other file to be rejected, got %v", err)
	}
}

func TestShareDownloadLimit(t *testing.T) {
	file := newTestFile("limited.txt", "obj-limited")
	link := newTestShareLink(model.ResourceTypeFile, file.ID, "")
	limit := 1
	link.MaxDownloads = &limit
	link.DownloadCount = 1

	links := &fakeShareLinkStore{link: link}
	files := &fakeShareFileStore{files: map[uuid.UUID]*model.File{file.ID: file}}
	svc := NewShareService(links, files, &fakeShareFolderStore{}, &fakeStorage{objects: map[string]string{"obj-limited": "data"}}, "test-secret", time.Hour)

	if _, err := svc.GetSharedView(context.Background(), link.Token, "", nil); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected exhausted share to be unavailable, got %v", err)
	}

	link.DownloadCount = 0
	links.incrementErr = model.ErrNotFound
	if _, _, err := svc.OpenSharedFile(context.Background(), link.Token, file.ID, "", true); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected increment failure to surface as NotFound, got %v", err)
	}
}

func TestShareExpiryAndRevocation(t *testing.T) {
	file := newTestFile("file.txt", "obj")
	link := newTestShareLink(model.ResourceTypeFile, file.ID, "")
	links := &fakeShareLinkStore{link: link}
	files := &fakeShareFileStore{files: map[uuid.UUID]*model.File{file.ID: file}}
	svc := NewShareService(links, files, &fakeShareFolderStore{}, &fakeStorage{}, "test-secret", time.Hour)

	past := time.Now().Add(-time.Minute)
	link.ExpiresAt = &past
	if _, err := svc.GetSharedView(context.Background(), link.Token, "", nil); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected expired share to be unavailable, got %v", err)
	}

	link.ExpiresAt = nil
	link.IsRevoked = true
	if _, err := svc.GetSharedView(context.Background(), link.Token, "", nil); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected revoked share to be unavailable, got %v", err)
	}
}

func TestSharedFolderArchiveValidation(t *testing.T) {
	root := newTestFolder("Archive", nil)
	link := newTestShareLink(model.ResourceTypeFolder, root.ID, "")
	links := &fakeShareLinkStore{link: link}
	folders := &fakeShareFolderStore{folders: map[uuid.UUID]*model.Folder{root.ID: root}, isDescendant: map[string]bool{}}
	svc := NewShareService(links, &fakeShareFileStore{}, folders, &fakeStorage{}, "test-secret", time.Hour)

	userID, folderID, name, err := svc.GetSharedFolderForArchive(context.Background(), link.Token, "", nil)
	if err != nil {
		t.Fatalf("GetSharedFolderForArchive failed: %v", err)
	}
	if userID != link.UserID || folderID != root.ID || name != "Archive" {
		t.Fatalf("unexpected archive target: %v %v %q", userID, folderID, name)
	}
	if link.DownloadCount != 1 {
		t.Errorf("archive should count one download, count = %d", link.DownloadCount)
	}

	child := newTestFolder("Nested", &root.ID)
	outside := newTestFolder("Outside", nil)
	folders.folders[child.ID] = child
	folders.folders[outside.ID] = outside
	folders.isDescendant[descendantKey(root.ID, child.ID)] = true

	_, nestedID, nestedName, err := svc.GetSharedFolderForArchive(context.Background(), link.Token, "", &child.ID)
	if err != nil {
		t.Fatalf("GetSharedFolderForArchive nested failed: %v", err)
	}
	if nestedID != child.ID || nestedName != "Nested" {
		t.Fatalf("unexpected nested archive target: %v %q", nestedID, nestedName)
	}
	if link.DownloadCount != 2 {
		t.Errorf("nested archive should count another download, count = %d", link.DownloadCount)
	}
	if _, _, _, err := svc.GetSharedFolderForArchive(context.Background(), link.Token, "", &outside.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected outside folder rejection, got %v", err)
	}

	fileLink := newTestShareLink(model.ResourceTypeFile, uuid.New(), "")
	links.link = fileLink
	if _, _, _, err := svc.GetSharedFolderForArchive(context.Background(), fileLink.Token, "", nil); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for file share, got %v", err)
	}
}
