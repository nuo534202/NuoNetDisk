package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/internal/storage"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

func TestP2FeaturesIntegration(t *testing.T) {
	dsn := os.Getenv("E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("E2E_DATABASE_URL not set")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	email := fmt.Sprintf("p2_it_%d@example.com", time.Now().UnixNano())
	var userID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, 'password-hash', 'P2 Integration') RETURNING id`, email).Scan(&userID); err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM pending_objects WHERE user_id = $1`, userID); err != nil {
			t.Errorf("cleanup pending objects: %v", err)
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})

	fileRepo := repository.NewFileRepository(pool)
	folderRepo := repository.NewFolderRepository(pool)
	storageRepo := repository.NewStorageRepository(pool)
	activityRepo := repository.NewActivityRepository(pool)
	requestRepo := repository.NewUploadRequestRepository(pool)
	objectStorage := newP2FakeStorage()

	var folderID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name) VALUES ($1, 'Incoming') RETURNING id`, userID).
		Scan(&folderID); err != nil {
		t.Fatalf("create folder: %v", err)
	}

	requestService := service.NewUploadRequestService(requestRepo, folderRepo, activityRepo, 100, 7*24*time.Hour)
	maxUses := 2
	created, err := requestService.Create(ctx, userID, service.UploadRequestInput{
		Title: "Trip photos", Description: "Please upload your best photos.",
		Password: "request-password", DestinationFolderID: nullable.UUID{
			Valid: true, UUID: &folderID,
		}, MaxUses: &maxUses, MaxFileSize: int64Ptr(50),
	})
	if err != nil {
		t.Fatalf("create upload request: %v", err)
	}
	if created.Token == "" || !created.RequiresPassword || created.RemainingUses == nil || *created.RemainingUses != 2 {
		t.Fatalf("unexpected created request: %+v", created)
	}

	if _, err := pool.Exec(ctx, `UPDATE folders SET is_deleted = TRUE WHERE id = $1`, folderID); err != nil {
		t.Fatalf("soft-delete request destination: %v", err)
	}
	if _, err := requestService.Public(ctx, created.Token); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected request with deleted destination to be unavailable, got %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE folders SET is_deleted = FALSE WHERE id = $1`, folderID); err != nil {
		t.Fatalf("restore request destination: %v", err)
	}

	publicRequest, err := requestService.Public(ctx, created.Token)
	if err != nil {
		t.Fatalf("read public request: %v", err)
	}
	if !publicRequest.RequiresPassword || publicRequest.MaxFileSize != 50 {
		t.Fatalf("unexpected public request: %+v", publicRequest)
	}

	if _, err := requestService.BeginUpload(ctx, created.Token, "wrong-password"); !errors.Is(err, model.ErrIncorrectPassword) {
		t.Fatalf("expected password rejection, got %v", err)
	}
	reservedRequest, err := requestService.BeginUpload(ctx, created.Token, "request-password")
	if err != nil {
		t.Fatalf("reserve request upload: %v", err)
	}
	if reservedRequest.UseCount != 1 || reservedRequest.ID.String() != created.ID {
		t.Fatalf("unexpected reserved request: %+v", reservedRequest)
	}
	requestService.ReleaseUse(ctx, reservedRequest.ID)

	if err := requestService.Revoke(ctx, reservedRequest.ID, userID); err != nil {
		t.Fatalf("revoke request: %v", err)
	}
	if _, err := requestService.Public(ctx, created.Token); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected revoked request to be unavailable, got %v", err)
	}

	mediaNames := []string{"image.jpg", "song.mp3", "notes.txt"}
	mediaTypes := []string{"image/jpeg", "audio/mpeg", "text/plain"}
	for index, name := range mediaNames {
		if _, err := pool.Exec(ctx, `
			INSERT INTO files (user_id, name, object_key, size, mime_type, sha256_hash)
			VALUES ($1, $2, $3, $4, $5, $6)`, userID, name,
			"objects/"+uuid.NewString(), index+1, mediaTypes[index], "hash"); err != nil {
			t.Fatalf("insert media file: %v", err)
		}
	}
	allMedia, total, err := fileRepo.ListMedia(ctx, userID, "", 0, 20)
	if err != nil || total != 2 || len(allMedia) != 2 {
		t.Fatalf("all media = (%d items, total %d), err %v", len(allMedia), total, err)
	}
	audioMedia, total, err := fileRepo.ListMedia(ctx, userID, "audio", 0, 20)
	if err != nil || total != 1 || len(audioMedia) != 1 || audioMedia[0].Name != "song.mp3" {
		t.Fatalf("audio media = (%d items, total %d), err %v", len(audioMedia), total, err)
	}

	fileService := service.NewFileService(fileRepo, folderRepo, objectStorage, 100, storageRepo)
	folderService := service.NewFolderService(folderRepo)
	webDAVService := service.NewWebDAVService(fileService, folderService, fileRepo, folderRepo, objectStorage, 100)
	userCtx := service.WithWebDAVUser(ctx, userID)

	if err := webDAVService.Mkdir(userCtx, "/Requests", 0777); err != nil {
		t.Fatalf("webdav mkdir: %v", err)
	}
	if err := webDAVService.Mkdir(userCtx, "/Requests", 0777); !os.IsExist(err) {
		t.Fatalf("expected duplicate webdav mkdir to conflict, got %v", err)
	}
	uploadCtx := service.WithWebDAVUploadSize(userCtx, 5)
	file, err := webDAVService.OpenFile(uploadCtx, "/Requests/photo.jpg", os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		t.Fatalf("webdav open for write: %v", err)
	}
	if _, err := file.Write([]byte("hello")); err != nil {
		t.Fatalf("webdav write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("webdav close write: %v", err)
	}

	requestsFolder, err := folderRepo.GetByName(ctx, userID, "Requests")
	if err != nil {
		t.Fatalf("read webdav folder: %v", err)
	}
	uploaded, err := fileRepo.GetByNameAndParent(ctx, userID, "photo.jpg", &requestsFolder.ID)
	if err != nil || uploaded.Size != 5 {
		t.Fatalf("uploaded webdav file = %+v, err %v", uploaded, err)
	}
	if uploaded.ObjectKey == "" || strings.Contains(uploaded.ObjectKey, userID.String()) ||
		strings.Contains(uploaded.ObjectKey, "photo.jpg") {
		t.Fatalf("webdav object key is not opaque: %q", uploaded.ObjectKey)
	}
	if _, err := objectStorage.Download(ctx, uploaded.ObjectKey); err != nil {
		t.Fatalf("uploaded webdav object is unavailable: %v", err)
	}

	if err := webDAVService.Rename(userCtx, "/Requests/photo.jpg", "/Requests/image.jpg"); err != nil {
		t.Fatalf("webdav rename: %v", err)
	}
	info, err := webDAVService.Stat(userCtx, "/Requests/image.jpg")
	if err != nil || info.Name() != "image.jpg" || info.Size() != 5 {
		t.Fatalf("webdav stat after rename = %+v, err %v", info, err)
	}

	source, err := webDAVService.OpenFile(userCtx, "/Requests/image.jpg", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("webdav open source: %v", err)
	}
	copyCtx := service.WithWebDAVUploadSize(userCtx, info.Size())
	destination, err := webDAVService.OpenFile(copyCtx, "/Requests/copy.jpg", os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		t.Fatalf("webdav open destination: %v", err)
	}
	if _, err := io.Copy(destination, source); err != nil {
		t.Fatalf("webdav copy bytes: %v", err)
	}
	if err := errors.Join(source.Close(), destination.Close()); err != nil {
		t.Fatalf("webdav close copy: %v", err)
	}
	copied, err := fileRepo.GetByNameAndParent(ctx, userID, "copy.jpg", &requestsFolder.ID)
	if err != nil || copied.Size != 5 || copied.ObjectKey == uploaded.ObjectKey {
		t.Fatalf("webdav copied file = %+v, err %v", copied, err)
	}

	directory, err := webDAVService.OpenFile(userCtx, "/Requests", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("webdav open directory: %v", err)
	}
	entries, err := directory.Readdir(-1)
	if err != nil || len(entries) != 2 {
		t.Fatalf("webdav directory entries = %d, err %v", len(entries), err)
	}
	if err := directory.Close(); err != nil {
		t.Fatalf("webdav close directory: %v", err)
	}

	if err := webDAVService.RemoveAll(userCtx, "/Requests/image.jpg"); err != nil {
		t.Fatalf("webdav remove: %v", err)
	}
	deleted, err := fileRepo.GetByID(ctx, uploaded.ID, userID)
	if err != nil || !deleted.IsDeleted {
		t.Fatalf("webdav remove should soft-delete: %+v err %v", deleted, err)
	}
}

func int64Ptr(value int64) *int64 { return &value }

type p2SeekCloser struct {
	*bytes.Reader
}

func (p2SeekCloser) Close() error { return nil }

type p2FakeStorage struct {
	objects map[string][]byte
}

func newP2FakeStorage() *p2FakeStorage {
	return &p2FakeStorage{objects: map[string][]byte{}}
}

func (s *p2FakeStorage) Upload(_ context.Context, key string, reader io.Reader, size int64, _ string) error {
	var data bytes.Buffer
	if _, err := io.Copy(&data, reader); err != nil {
		return err
	}
	if int64(data.Len()) != size {
		return io.ErrUnexpectedEOF
	}
	s.objects[key] = data.Bytes()
	return nil
}

func (s *p2FakeStorage) Download(_ context.Context, key string) (io.ReadSeekCloser, error) {
	data, ok := s.objects[key]
	if !ok {
		return nil, model.ErrNotFound
	}
	return p2SeekCloser{bytes.NewReader(data)}, nil
}

func (s *p2FakeStorage) Stat(_ context.Context, key string) (int64, string, error) {
	data, ok := s.objects[key]
	if !ok {
		return 0, "", model.ErrNotFound
	}
	return int64(len(data)), "application/octet-stream", nil
}

func (s *p2FakeStorage) Delete(_ context.Context, key string) error {
	delete(s.objects, key)
	return nil
}

func (s *p2FakeStorage) Copy(_ context.Context, sourceKey, destinationKey string) error {
	data, ok := s.objects[sourceKey]
	if !ok {
		return model.ErrNotFound
	}
	s.objects[destinationKey] = append([]byte(nil), data...)
	return nil
}

func (s *p2FakeStorage) HealthCheck(_ context.Context) error { return nil }

var _ storage.FileStorage = (*p2FakeStorage)(nil)
