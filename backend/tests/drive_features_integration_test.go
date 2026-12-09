package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

func TestDriveFeaturesIntegration(t *testing.T) {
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

	email := fmt.Sprintf("drive_it_%d@example.com", time.Now().UnixNano())
	userEmail := email
	var userID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name, storage_quota_bytes)
		VALUES ($1, 'password-hash', 'Drive Integration', 10)
		RETURNING id`, email).Scan(&userID); err != nil {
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

	storageRepo := repository.NewStorageRepository(pool)
	fileRepo := repository.NewFileRepository(pool)
	folderRepo := repository.NewFolderRepository(pool)
	favoritesRepo := repository.NewFavoritesRepository(pool)
	activityRepo := repository.NewActivityRepository(pool)
	trashRepo := repository.NewRecycleBinRepository(pool)
	refreshRepo := repository.NewRefreshTokenRepository(pool)

	usage, err := storageRepo.Usage(ctx, userID)
	if err != nil {
		t.Fatalf("read usage: %v", err)
	}
	if usage.QuotaBytes == nil || *usage.QuotaBytes != 10 || usage.UsedBytes != 0 {
		t.Fatalf("unexpected initial usage: %+v", usage)
	}

	reservationKey := "objects/" + uuid.NewString()
	if _, err := storageRepo.Reserve(ctx, userID, reservationKey, 5, false); err != nil {
		t.Fatalf("reserve upload: %v", err)
	}
	if _, err := storageRepo.Reserve(ctx, userID, "objects/"+uuid.NewString(), 6, false); !errors.Is(err, model.ErrQuotaExceeded) {
		t.Fatalf("expected quota error, got %v", err)
	}
	usage, err = storageRepo.Usage(ctx, userID)
	if err != nil {
		t.Fatalf("read reserved usage: %v", err)
	}
	if usage.PendingBytes != 5 {
		t.Fatalf("pending bytes = %d, want 5", usage.PendingBytes)
	}
	if pending, err := storageRepo.ReleaseUpload(ctx, reservationKey, true); err != nil || !pending {
		t.Fatalf("release upload reservation: pending=%v err=%v", pending, err)
	}
	if err := storageRepo.DeleteDueObject(ctx, reservationKey, func(context.Context, string) error { return nil }); err != nil {
		t.Fatalf("delete released object: %v", err)
	}

	var parentID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name) VALUES ($1, 'Parent') RETURNING id`, userID).
		Scan(&parentID); err != nil {
		t.Fatalf("create parent folder: %v", err)
	}
	var childID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name, parent_folder_id) VALUES ($1, 'Child', $2) RETURNING id`, userID, parentID).
		Scan(&childID); err != nil {
		t.Fatalf("create child folder: %v", err)
	}

	currentKey := "objects/" + uuid.NewString()
	var fileID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO files (user_id, name, object_key, size, mime_type, sha256_hash, parent_folder_id)
		VALUES ($1, 'report.txt', $2, 3, 'text/plain', 'current-hash', $3)
		RETURNING id`, userID, currentKey, childID).Scan(&fileID); err != nil {
		t.Fatalf("create file: %v", err)
	}

	nextKey := "objects/" + uuid.NewString()
	if _, err := storageRepo.Reserve(ctx, userID, nextKey, 4, false); err != nil {
		t.Fatalf("reserve version upload: %v", err)
	}
	nextVersion := &model.FileVersion{
		ObjectKey: nextKey, Size: 4, MimeType: "text/plain", SHA256Hash: "next-hash",
	}
	if err := fileRepo.InsertVersion(ctx, userID, fileID, nextVersion); err != nil {
		t.Fatalf("insert version: %v", err)
	}
	versions, err := fileRepo.ListVersions(ctx, userID, fileID, 0, 10)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Number != 2 || !versions[0].IsCurrent || versions[1].Number != 1 {
		t.Fatalf("unexpected versions: %+v", versions)
	}

	restored, err := fileRepo.RestoreVersion(ctx, userID, fileID, 1)
	if err != nil {
		t.Fatalf("restore version: %v", err)
	}
	if restored.Number != 1 || !restored.IsCurrent || restored.ObjectKey != currentKey {
		t.Fatalf("unexpected restored version: %+v", restored)
	}
	versions, err = fileRepo.ListVersions(ctx, userID, fileID, 0, 10)
	if err != nil {
		t.Fatalf("list restored versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Number != 1 || versions[1].ObjectKey != nextKey {
		t.Fatalf("unexpected restored version list: %+v", versions)
	}

	if err := favoritesRepo.Set(ctx, userID, fileID, model.ResourceTypeFile, true); err != nil {
		t.Fatalf("add favorite: %v", err)
	}
	favorites, err := favoritesRepo.List(ctx, userID, 0, 10)
	if err != nil {
		t.Fatalf("list favorites: %v", err)
	}
	if len(favorites) != 1 || favorites[0].ID != fileID || favorites[0].Name != "report.txt" {
		t.Fatalf("unexpected favorites: %+v", favorites)
	}
	if err := favoritesRepo.Set(ctx, userID, fileID, model.ResourceTypeFile, false); err != nil {
		t.Fatalf("remove favorite: %v", err)
	}

	activities, err := activityRepo.List(ctx, userID, 0, 50)
	if err != nil {
		t.Fatalf("list activities: %v", err)
	}
	actions := make(map[string]bool)
	for _, activity := range activities {
		actions[activity.Action] = true
	}
	for _, action := range []string{"create", "upload", "version_upload", "version_restore"} {
		if !actions[action] {
			t.Fatalf("missing activity action %q, have %v", action, actions)
		}
	}

	deletedAt := time.Now()
	if _, err := pool.Exec(ctx, `
		UPDATE folders SET is_deleted = TRUE, deleted_at = $3
		WHERE id IN ($1, $2) AND user_id = $4`, childID, parentID, deletedAt, userID); err != nil {
		t.Fatalf("soft-delete folders: %v", err)
	}
	if _, err := trashRepo.RestoreFolder(ctx, userID, childID); !errors.Is(err, model.ErrRestoreParent) {
		t.Fatalf("expected parent-first restore error, got %v", err)
	}
	if _, err := trashRepo.RestoreFolder(ctx, userID, parentID); err != nil {
		t.Fatalf("restore parent folder: %v", err)
	}
	parent, err := folderRepo.GetByID(ctx, parentID, userID)
	if err != nil || parent.IsDeleted {
		t.Fatalf("parent not restored: folder=%+v err=%v", parent, err)
	}
	child, err := folderRepo.GetByID(ctx, childID, userID)
	if err != nil || child.IsDeleted {
		t.Fatalf("child not restored with parent: folder=%+v err=%v", child, err)
	}

	if err := fileRepo.SoftDelete(ctx, fileID, userID); err != nil {
		t.Fatalf("soft-delete file: %v", err)
	}
	keys, err := trashRepo.Purge(ctx, repository.DeletedItem{
		UserID: userID, ID: fileID, Type: model.ResourceTypeFile,
	}, nil)
	if err != nil {
		t.Fatalf("purge file: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("purge queued %d object keys, want 2: %v", len(keys), keys)
	}
	for _, key := range keys {
		if err := storageRepo.DeleteDueObject(ctx, key, func(context.Context, string) error { return nil }); err != nil {
			t.Fatalf("delete queued object %q: %v", key, err)
		}
	}
	var fileCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM files WHERE id = $1`, fileID).Scan(&fileCount); err != nil {
		t.Fatalf("count purged file: %v", err)
	}
	if fileCount != 0 {
		t.Fatalf("file still exists after purge, count=%d", fileCount)
	}
	var pendingCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_objects WHERE user_id = $1`, userID).Scan(&pendingCount); err != nil {
		t.Fatalf("count pending objects: %v", err)
	}
	if pendingCount != 0 {
		t.Fatalf("pending objects remain, count=%d", pendingCount)
	}

	sessionID := uuid.New()
	refreshToken := &model.RefreshToken{
		ID: uuid.New(), UserID: userID, SessionID: sessionID, TokenHash: "old-hash",
		ExpiresAt: time.Now().Add(time.Hour), Device: "Test client",
	}
	if err := refreshRepo.Insert(ctx, refreshToken, "password-hash"); err != nil {
		t.Fatalf("insert refresh token: %v", err)
	}
	email, isAdmin, err := refreshRepo.SessionAccount(ctx, userID, sessionID)
	if err != nil || email != userEmail || isAdmin {
		t.Fatalf("session account = (%q, %v, %v), want signed-in non-admin", email, isAdmin, err)
	}
	sessions, err := refreshRepo.ListSessions(ctx, userID, sessionID)
	if err != nil || len(sessions) != 1 || !sessions[0].IsCurrent {
		t.Fatalf("unexpected sessions: %+v err=%v", sessions, err)
	}
	nextToken := &model.RefreshToken{
		ID: uuid.New(), UserID: userID, SessionID: sessionID, TokenHash: "new-hash",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := refreshRepo.Rotate(ctx, refreshToken.ID, nextToken); err != nil {
		t.Fatalf("rotate refresh token: %v", err)
	}
	oldToken, err := refreshRepo.GetByID(ctx, refreshToken.ID)
	if err != nil || !oldToken.IsRevoked {
		t.Fatalf("old refresh token = %+v, err=%v; want a retained revoked token", oldToken, err)
	}
	if _, _, err := refreshRepo.SessionAccount(ctx, userID, sessionID); err != nil {
		t.Fatalf("rotated session should remain active: %v", err)
	}
	if err := refreshRepo.RevokeSession(ctx, userID, sessionID); err != nil {
		t.Fatalf("revoke session: %v", err)
	}
	if _, _, err := refreshRepo.SessionAccount(ctx, userID, sessionID); !errors.Is(err, model.ErrTokenRevoked) {
		t.Fatalf("revoked session still authorizes: %v", err)
	}

	usage, err = storageRepo.Usage(ctx, userID)
	if err != nil {
		t.Fatalf("read final usage: %v", err)
	}
	if usage.UsedBytes != 0 {
		t.Fatalf("final used bytes = %d, want 0", usage.UsedBytes)
	}
}
