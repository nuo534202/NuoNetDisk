package tests

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

func TestTeamSpacesIntegration(t *testing.T) {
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

	suffix := time.Now().UnixNano()
	owner, editor, viewer, outsider := createTeamTestUser(t, ctx, pool, "owner", suffix),
		createTeamTestUser(t, ctx, pool, "editor", suffix),
		createTeamTestUser(t, ctx, pool, "viewer", suffix),
		createTeamTestUser(t, ctx, pool, "outsider", suffix)

	t.Cleanup(func() {
		for _, userID := range []uuid.UUID{owner, editor, viewer, outsider} {
			if _, err := pool.Exec(context.Background(), `DELETE FROM pending_objects WHERE user_id = $1`, userID); err != nil {
				t.Errorf("cleanup pending objects: %v", err)
			}
			if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
				t.Errorf("cleanup user: %v", err)
			}
		}
	})

	userRepo := repository.NewUserRepository(pool)
	fileRepo := repository.NewFileRepository(pool)
	folderRepo := repository.NewFolderRepository(pool)
	storageRepo := repository.NewStorageRepository(pool)
	searchRepo := repository.NewSearchRepository(pool)
	shareRepo := repository.NewShareRepository(pool)
	recycleRepo := repository.NewRecycleBinRepository(pool)
	activityRepo := repository.NewActivityRepository(pool)
	teamRepo := repository.NewTeamRepository(pool)
	objectStorage := newP2FakeStorage()

	fileService := service.NewFileService(fileRepo, folderRepo, objectStorage, 100, storageRepo)
	folderService := service.NewFolderService(folderRepo)
	shareService := service.NewShareService(shareRepo, fileRepo, folderRepo, objectStorage, "test-secret", 7*24*time.Hour)
	recycleService := service.NewRecycleBinService(fileRepo, folderRepo, recycleRepo, storageRepo, objectStorage, 720*time.Hour)
	teamService := service.NewTeamService(
		teamRepo, userRepo, fileRepo, folderRepo, searchRepo, fileService, folderService,
		recycleService, shareService, activityRepo,
	)

	space, err := teamService.CreateSpace(ctx, owner, "Engineering", "Shared engineering documents")
	if err != nil {
		t.Fatalf("create space: %v", err)
	}
	if space.RootFolderID == nil || space.Role != string(model.TeamRoleOwner) {
		t.Fatalf("unexpected created space: %+v", space)
	}
	spaceID, err := uuid.Parse(space.ID)
	if err != nil {
		t.Fatalf("parse space ID: %v", err)
	}
	rootID, err := uuid.Parse(*space.RootFolderID)
	if err != nil {
		t.Fatalf("parse root ID: %v", err)
	}
	listedSpaces, listedTotal, err := teamService.ListSpaces(ctx, owner, 0, 20)
	if err != nil || listedTotal != 1 || len(listedSpaces) != 1 ||
		listedSpaces[0].ID != space.ID || listedSpaces[0].Name != "Engineering" || listedSpaces[0].Role != "owner" {
		t.Fatalf("owner space list = %+v (total %d), err %v", listedSpaces, listedTotal, err)
	}

	editorMember, err := teamService.AddMember(ctx, owner, spaceID, fmt.Sprintf("team_editor_%d@example.com", suffix), model.TeamRoleEditor)
	if err != nil {
		t.Fatalf("add editor: %v", err)
	}
	if editorMember.UserID != editor {
		t.Fatalf("editor member = %+v, want user %s", editorMember, editor)
	}
	if _, err := teamService.AddMember(ctx, owner, spaceID, fmt.Sprintf("team_viewer_%d@example.com", suffix), model.TeamRoleViewer); err != nil {
		t.Fatalf("add viewer: %v", err)
	}

	if _, err := teamService.GetSpace(ctx, outsider, spaceID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("outsider could read space: %v", err)
	}

	rootFolders, total, err := teamService.ListFolders(ctx, viewer, spaceID, nil, 0, 20)
	if err != nil || total != 0 || len(rootFolders) != 0 {
		t.Fatalf("viewer root folders = (%d, total %d), err %v", len(rootFolders), total, err)
	}

	projects, err := teamService.CreateFolder(ctx, editor, spaceID, "Projects", &rootID)
	if err != nil {
		t.Fatalf("editor create folder: %v", err)
	}
	if _, err := teamService.CreateFolder(ctx, viewer, spaceID, "Denied", &rootID); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected viewer create rejection, got %v", err)
	}

	projectsID, err := uuid.Parse(projects.ID)
	if err != nil {
		t.Fatalf("parse projects ID: %v", err)
	}
	renamedName := "Project files"
	renamedFolder, err := teamService.UpdateFolder(ctx, editor, spaceID, projectsID, &renamedName, nullable.UUID{})
	if err != nil || renamedFolder.Name != renamedName {
		t.Fatalf("rename team folder = %+v, err %v", renamedFolder, err)
	}

	uploaded, err := teamService.Upload(ctx, editor, spaceID, &projectsID, "architecture.txt", stringReader("team architecture"), 17)
	if err != nil {
		t.Fatalf("editor upload: %v", err)
	}
	if uploaded.UserID != owner || uploaded.ParentFolderID == nil || *uploaded.ParentFolderID != projectsID {
		t.Fatalf("unexpected uploaded file: %+v", uploaded)
	}
	usage, err := storageRepo.Usage(ctx, owner)
	if err != nil || usage.ActiveBytes != 17 {
		t.Fatalf("owner usage = %+v, err %v; want 17 active bytes", usage, err)
	}

	uploadedID := uploaded.ID
	newName := "system-architecture.txt"
	rootParent := nullable.UUID{Valid: true, UUID: &rootID}
	movedFile, err := teamService.UpdateFile(ctx, editor, spaceID, uploadedID, &newName, rootParent)
	if err != nil || movedFile.Name != newName || movedFile.ParentFolderID == nil || *movedFile.ParentFolderID != rootID {
		t.Fatalf("move/rename team file = %+v, err %v", movedFile, err)
	}
	projectsParent := nullable.UUID{Valid: true, UUID: &projectsID}
	if _, err := teamService.UpdateFile(ctx, editor, spaceID, uploadedID, nil, projectsParent); err != nil {
		t.Fatalf("move team file back: %v", err)
	}

	download, name, size, err := teamService.Download(ctx, viewer, spaceID, uploadedID)
	if err != nil || name != "system-architecture.txt" || size != 17 {
		t.Fatalf("viewer download = (%q, %d), err %v", name, size, err)
	}
	if err := download.Close(); err != nil {
		t.Fatalf("close download: %v", err)
	}
	if err := teamService.DeleteFile(ctx, viewer, spaceID, uploadedID); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected viewer delete rejection, got %v", err)
	}

	version, err := teamService.UploadVersion(ctx, editor, spaceID, uploadedID, stringReader("architecture v2"), 15)
	if err != nil {
		t.Fatalf("editor upload version: %v", err)
	}
	if version.Number != 2 || !version.IsCurrent {
		t.Fatalf("unexpected team version: %+v", version)
	}
	restored, err := teamService.RestoreVersion(ctx, editor, spaceID, uploadedID, 1)
	if err != nil || restored.Number != 1 || !restored.IsCurrent {
		t.Fatalf("unexpected restored team version: %+v err %v", restored, err)
	}

	restricted, err := teamService.CreateFolder(ctx, owner, spaceID, "Viewer only", &rootID)
	if err != nil {
		t.Fatalf("owner create restricted folder: %v", err)
	}
	permissions := &service.TeamFolderPermissionsDTO{
		InheritPermissions: false,
		Members:            []service.TeamFolderPermissionMemberDTO{{UserID: viewer.String(), Role: string(model.TeamRoleViewer)}},
	}
	restrictedID, err := uuid.Parse(restricted.ID)
	if err != nil {
		t.Fatalf("parse restricted ID: %v", err)
	}
	if _, err := teamService.SetFolderPermissions(ctx, owner, spaceID, restrictedID, false, permissions.Members); err != nil {
		t.Fatalf("set folder permissions: %v", err)
	}
	if _, _, err := teamService.ListFolders(ctx, editor, spaceID, &rootID, 0, 20); err != nil {
		t.Fatalf("editor root list after restriction: %v", err)
	}
	if _, _, err := teamService.ListFolders(ctx, editor, spaceID, &restrictedID, 0, 20); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected editor restriction, got %v", err)
	}
	if _, total, err := teamService.ListFolders(ctx, viewer, spaceID, &restrictedID, 0, 20); err != nil || total != 0 {
		t.Fatalf("viewer restricted folder = total %d, err %v", total, err)
	}

	// P4-0: team search, media, usage, recycle, and share management.
	viewerResults, total, err := teamService.Search(ctx, viewer, spaceID, service.SearchInput{
		Query: "architecture", Type: "all", Sort: "name", Order: "asc", Offset: 0, Limit: 20,
	})
	if err != nil || total == 0 || len(viewerResults) == 0 {
		t.Fatalf("viewer team search = (%d results, total %d), err %v", len(viewerResults), total, err)
	}
	for _, result := range viewerResults {
		if result.SpaceID == nil || *result.SpaceID != spaceID.String() {
			t.Fatalf("team search result missing space ID: %+v", result)
		}
	}

	editorResults, _, err := teamService.Search(ctx, editor, spaceID, service.SearchInput{
		Query: "Viewer only", Type: "folder", Offset: 0, Limit: 20,
	})
	if err != nil || len(editorResults) != 0 {
		t.Fatalf("editor restricted search = (%d results), err %v", len(editorResults), err)
	}
	viewerResults, _, err = teamService.Search(ctx, viewer, spaceID, service.SearchInput{
		Query: "Viewer only", Type: "folder", Offset: 0, Limit: 20,
	})
	if err != nil || len(viewerResults) != 1 || viewerResults[0].ID != restrictedID {
		t.Fatalf("viewer restricted search = %+v, err %v", viewerResults, err)
	}
	if _, _, err := teamService.Search(ctx, outsider, spaceID, service.SearchInput{
		Query: "architecture", Offset: 0, Limit: 20,
	}); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected outsider team search rejection, got %v", err)
	}

	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	image, err := teamService.Upload(ctx, editor, spaceID, &projectsID, "team-photo.png", bytes.NewReader(png), int64(len(png)))
	if err != nil {
		t.Fatalf("editor upload team image: %v", err)
	}
	media, mediaTotal, err := teamService.ListMedia(ctx, viewer, spaceID, "image", 0, 20)
	if err != nil || mediaTotal != 1 || len(media) != 1 || media[0].ID != image.ID {
		t.Fatalf("team media = (%d items, total %d), err %v", len(media), mediaTotal, err)
	}

	pendingKey, _, err := fileService.ReserveTeamUpload(ctx, owner, spaceID, 7)
	if err != nil {
		t.Fatalf("reserve team upload: %v", err)
	}
	usage, err = teamService.Storage(ctx, viewer, spaceID)
	if err != nil || usage.PendingBytes != 7 {
		t.Fatalf("team usage pending = %+v, err %v", usage, err)
	}
	fileService.ReleaseUpload(ctx, pendingKey, false)

	if err := teamService.DeleteFile(ctx, editor, spaceID, image.ID); err != nil {
		t.Fatalf("editor delete team image: %v", err)
	}
	if _, _, err := teamService.ListDeletedFiles(ctx, viewer, spaceID, 0, 20); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected viewer recycle rejection, got %v", err)
	}
	deletedFiles, deletedTotal, err := teamService.ListDeletedFiles(ctx, editor, spaceID, 0, 20)
	if err != nil || deletedTotal != 1 || len(deletedFiles) != 1 || deletedFiles[0].ID != image.ID {
		t.Fatalf("deleted team files = (%d items, total %d), err %v", len(deletedFiles), deletedTotal, err)
	}
	if _, err := teamService.RestoreFile(ctx, editor, spaceID, image.ID); err != nil {
		t.Fatalf("editor restore team image: %v", err)
	}

	trashFolder, err := teamService.CreateFolder(ctx, owner, spaceID, "Trash folder", &rootID)
	if err != nil {
		t.Fatalf("owner create trash folder: %v", err)
	}
	trashFolderID, err := uuid.Parse(trashFolder.ID)
	if err != nil {
		t.Fatalf("parse trash folder ID: %v", err)
	}
	if err := teamService.DeleteFolder(ctx, owner, spaceID, trashFolderID); err != nil {
		t.Fatalf("owner delete trash folder: %v", err)
	}
	deletedFolders, deletedFolderTotal, err := teamService.ListDeletedFolders(ctx, editor, spaceID, 0, 20)
	if err != nil || deletedFolderTotal != 1 || len(deletedFolders) != 1 || deletedFolders[0].ID != trashFolderID.String() {
		t.Fatalf("deleted team folders = (%d items, total %d), err %v", len(deletedFolders), deletedFolderTotal, err)
	}
	if _, err := teamService.RestoreFolder(ctx, editor, spaceID, trashFolderID); err != nil {
		t.Fatalf("editor restore trash folder: %v", err)
	}
	if _, err := teamService.Purge(ctx, viewer, spaceID, image.ID, model.ResourceTypeFile); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected viewer purge rejection, got %v", err)
	}

	share, err := teamService.CreateShare(ctx, owner, spaceID, service.TeamShareInput{
		ResourceType: model.ResourceTypeFolder, ResourceID: projectsID,
	})
	if err != nil {
		t.Fatalf("owner create team share: %v", err)
	}
	if _, err := teamService.CreateShare(ctx, editor, spaceID, service.TeamShareInput{
		ResourceType: model.ResourceTypeFolder, ResourceID: projectsID,
	}); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected editor share rejection, got %v", err)
	}
	shares, err := teamService.ListShares(ctx, owner, spaceID)
	if err != nil || len(shares) != 1 || shares[0].ID != share.ID {
		t.Fatalf("team shares = %+v, err %v", shares, err)
	}
	if err := teamService.RevokeShare(ctx, owner, spaceID, share.ID); err != nil {
		t.Fatalf("owner revoke team share: %v", err)
	}

	if err := teamService.RemoveMember(ctx, owner, spaceID, editor); err != nil {
		t.Fatalf("remove editor: %v", err)
	}
	if _, err := teamService.GetSpace(ctx, editor, spaceID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("removed editor could read space: %v", err)
	}

	rootName := "Renamed root"
	if _, err := teamService.UpdateFolder(ctx, owner, spaceID, rootID, &rootName, nullable.UUID{}); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected team root update rejection, got %v", err)
	}
	if err := teamService.DeleteFolder(ctx, owner, spaceID, rootID); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected team root delete rejection, got %v", err)
	}
	if _, err := folderService.Update(ctx, rootID, owner, &rootName, nullable.UUID{}); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected personal team-root update rejection, got %v", err)
	}
	if err := folderService.Delete(ctx, rootID, owner); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected personal team-root delete rejection, got %v", err)
	}

	if err := teamService.DeleteSpace(ctx, owner, spaceID); err != nil {
		t.Fatalf("delete space: %v", err)
	}
	deletedRoot, err := folderRepo.GetByID(ctx, rootID, owner)
	if err != nil || !deletedRoot.IsDeleted {
		t.Fatalf("team root after delete = %+v, err %v", deletedRoot, err)
	}
}

func createTeamTestUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, role string, suffix int64) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	email := fmt.Sprintf("team_%s_%d@example.com", role, suffix)
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, 'password-hash', $2) RETURNING id`, email, role).
		Scan(&id); err != nil {
		t.Fatalf("create %s user: %v", role, err)
	}
	return id
}
