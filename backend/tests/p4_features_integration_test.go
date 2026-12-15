package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
)

func TestP4FeaturesIntegration(t *testing.T) {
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

	ownerID := p4CreateUser(t, pool, "p4_owner")
	otherID := p4CreateUser(t, pool, "p4_other")
	insightsUserID := p4CreateUser(t, pool, "p4_insights")
	emptyUserID := p4CreateUser(t, pool, "p4_empty")
	for _, id := range []uuid.UUID{ownerID, otherID, insightsUserID, emptyUserID} {
		userID := id
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), `DELETE FROM pending_objects WHERE user_id = $1`, userID); err != nil {
				t.Errorf("cleanup pending objects: %v", err)
			}
			if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
				t.Errorf("cleanup user: %v", err)
			}
		})
	}

	fileRepo := repository.NewFileRepository(pool)
	folderRepo := repository.NewFolderRepository(pool)
	storageRepo := repository.NewStorageRepository(pool)
	tagRepo := repository.NewTagRepository(pool)
	smartFilterRepo := repository.NewSmartFilterRepository(pool)
	searchService := service.NewSearchService(repository.NewSearchRepository(pool), folderRepo)
	fileService := service.NewFileService(fileRepo, folderRepo, newP2FakeStorage(), 1024*1024, storageRepo)
	tagService := service.NewTagService(tagRepo)
	filterService := service.NewSmartFilterService(smartFilterRepo, tagRepo)

	// Upload conflict policies.
	original, err := p4Upload(ctx, fileService, ownerID, nil, "report.txt", "first", service.ConflictError)
	if err != nil {
		t.Fatalf("upload initial file: %v", err)
	}
	if _, err := p4Upload(ctx, fileService, ownerID, nil, "report.txt", "duplicate", service.ConflictError); !errors.Is(err, model.ErrConflict) {
		t.Fatalf("expected conflict error, got %v", err)
	}
	renamed, err := p4Upload(ctx, fileService, ownerID, nil, "report.txt", "second", service.ConflictRename)
	if err != nil {
		t.Fatalf("rename conflict: %v", err)
	}
	if renamed.Name != "report (1).txt" || renamed.ID == original.ID {
		t.Fatalf("unexpected renamed file: %+v", renamed)
	}
	replaced, err := p4Upload(ctx, fileService, ownerID, nil, "report.txt", "updated", service.ConflictReplace)
	if err != nil {
		t.Fatalf("replace conflict: %v", err)
	}
	if replaced.ID != original.ID || replaced.Version != 2 || replaced.Size != 7 {
		t.Fatalf("unexpected replaced file: %+v", replaced)
	}
	versions, err := fileService.ListVersions(ctx, ownerID, original.ID, 0, 10)
	if err != nil {
		t.Fatalf("list replaced versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Number != 2 || !versions[0].IsCurrent || versions[1].Number != 1 || versions[1].Size != 5 {
		t.Fatalf("unexpected versions after replace: %+v", versions)
	}
	skipped, err := p4Upload(ctx, fileService, ownerID, nil, "report.txt", "ignored", service.ConflictSkip)
	if err != nil {
		t.Fatalf("skip conflict: %v", err)
	}
	if skipped.ID != original.ID || skipped.Version != 2 || skipped.Size != 7 {
		t.Fatalf("skip changed the existing file: %+v", skipped)
	}

	// Tags: CRUD, assignment, authorization, and tag-only search.
	work, err := tagService.Create(ctx, ownerID, "  Work  ", "blue")
	if err != nil {
		t.Fatalf("create work tag: %v", err)
	}
	if work.Name != "Work" || work.Color != "blue" {
		t.Fatalf("unexpected work tag: %+v", work)
	}
	urgent, err := tagService.Create(ctx, ownerID, "Urgent", "red")
	if err != nil {
		t.Fatalf("create urgent tag: %v", err)
	}
	if _, err := tagService.Create(ctx, ownerID, "work", "green"); !errors.Is(err, model.ErrConflict) {
		t.Fatalf("expected case-insensitive tag conflict, got %v", err)
	}
	newName, newColor := "Projects", "green"
	work, err = tagService.Update(ctx, ownerID, work.ID, &newName, &newColor)
	if err != nil {
		t.Fatalf("update work tag: %v", err)
	}
	if work.Name != "Projects" || work.Color != "green" {
		t.Fatalf("unexpected updated tag: %+v", work)
	}

	assigned, err := tagService.SetForFile(ctx, ownerID, original.ID, []uuid.UUID{work.ID, urgent.ID, work.ID})
	if err != nil {
		t.Fatalf("assign file tags: %v", err)
	}
	if len(assigned) != 2 || assigned[0].ID != work.ID || assigned[1].ID != urgent.ID {
		t.Fatalf("unexpected assigned tags: %+v", assigned)
	}
	assigned, err = tagService.SetForFile(ctx, ownerID, original.ID, []uuid.UUID{urgent.ID})
	if err != nil || len(assigned) != 1 || assigned[0].ID != urgent.ID {
		t.Fatalf("replace file tags: tags=%+v err=%v", assigned, err)
	}

	var folderID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name) VALUES ($1, 'Tagged folder') RETURNING id`, ownerID).
		Scan(&folderID); err != nil {
		t.Fatalf("create tagged folder: %v", err)
	}
	folderTags, err := tagService.SetForFolder(ctx, ownerID, folderID, []uuid.UUID{work.ID})
	if err != nil || len(folderTags) != 1 || folderTags[0].ID != work.ID {
		t.Fatalf("assign folder tags: tags=%+v err=%v", folderTags, err)
	}
	if _, err := tagService.SetForFile(ctx, ownerID, original.ID, []uuid.UUID{work.ID}); err != nil {
		t.Fatalf("reassign work tag: %v", err)
	}

	results, total, err := searchService.Search(ctx, ownerID, service.SearchInput{
		Type: "all", Sort: "name", Order: "asc", Limit: 50, TagID: &work.ID,
	})
	if err != nil {
		t.Fatalf("search by tag without query: %v", err)
	}
	if total != 2 || len(results) != 2 {
		t.Fatalf("tag search = total %d, len %d, want 2", total, len(results))
	}

	otherTag, err := tagService.Create(ctx, otherID, "Work", "blue")
	if err != nil {
		t.Fatalf("create same-named tag for another user: %v", err)
	}
	if list, err := tagService.List(ctx, otherID); err != nil || len(list) != 1 || list[0].ID != otherTag.ID {
		t.Fatalf("other user's tag list = %+v, err %v", list, err)
	}
	if _, err := tagService.ListForFile(ctx, otherID, original.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected cross-user file tags not found, got %v", err)
	}
	if _, err := tagService.SetForFile(ctx, otherID, original.ID, []uuid.UUID{otherTag.ID}); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected cross-user assignment not found, got %v", err)
	}
	if _, err := tagService.SetForFile(ctx, ownerID, original.ID, []uuid.UUID{otherTag.ID}); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected foreign tag assignment invalid input, got %v", err)
	}

	// Smart filters: validation, persistence, ownership, and update/delete.
	sizeMin, sizeMax := int64(1), int64(1024)
	withinDays := 30
	filter, err := filterService.Create(ctx, ownerID, service.SmartFilterInput{
		Name: "  Recent documents  ", Query: " report ", Type: "file", Category: "document",
		SizeMin: &sizeMin, SizeMax: &sizeMax, UpdatedWithinDays: &withinDays,
		Sort: "updated_at", Order: "desc", TagID: &work.ID,
	})
	if err != nil {
		t.Fatalf("create smart filter: %v", err)
	}
	if filter.Name != "Recent documents" || filter.Query != "report" || filter.TagID == nil || *filter.TagID != work.ID {
		t.Fatalf("unexpected smart filter: %+v", filter)
	}
	if list, err := filterService.List(ctx, ownerID); err != nil || len(list) != 1 || list[0].ID != filter.ID {
		t.Fatalf("smart filter list = %+v, err %v", list, err)
	}
	if list, err := filterService.List(ctx, otherID); err != nil || len(list) != 0 {
		t.Fatalf("other user's smart filters = %+v, err %v", list, err)
	}
	if _, err := filterService.Update(ctx, otherID, filter.ID, service.SmartFilterInput{Name: "Stolen"}); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected cross-user filter update not found, got %v", err)
	}
	if err := filterService.Delete(ctx, otherID, filter.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected cross-user filter delete not found, got %v", err)
	}

	badFilterCases := []service.SmartFilterInput{
		{Name: "   "},
		{Name: "Bad type", Type: "invalid"},
		{Name: "Bad range", SizeMin: &sizeMax, SizeMax: &sizeMin},
		{Name: "Bad days", UpdatedWithinDays: func() *int { value := 0; return &value }()},
		{Name: "Foreign tag", TagID: &otherTag.ID},
	}
	for index, input := range badFilterCases {
		if _, err := filterService.Create(ctx, ownerID, input); err == nil {
			t.Fatalf("invalid smart filter case %d unexpectedly succeeded", index)
		}
	}

	updatedDays := 7
	updated, err := filterService.Update(ctx, ownerID, filter.ID, service.SmartFilterInput{
		Name: "All projects", Type: "all", UpdatedWithinDays: &updatedDays,
		Sort: "name", Order: "asc", TagID: &urgent.ID,
	})
	if err != nil {
		t.Fatalf("update smart filter: %v", err)
	}
	if updated.Name != "All projects" || updated.Type != "all" || updated.TagID == nil || *updated.TagID != urgent.ID {
		t.Fatalf("unexpected updated smart filter: %+v", updated)
	}
	if err := filterService.Delete(ctx, ownerID, filter.ID); err != nil {
		t.Fatalf("delete smart filter: %v", err)
	}

	cascadeFilter, err := filterService.Create(ctx, ownerID, service.SmartFilterInput{Name: "Projects only", TagID: &work.ID})
	if err != nil {
		t.Fatalf("create filter for tag deletion: %v", err)
	}
	if err := tagService.Delete(ctx, ownerID, work.ID); err != nil {
		t.Fatalf("delete work tag: %v", err)
	}
	if folderTags, err := tagService.ListForFolder(ctx, ownerID, folderID); err != nil || len(folderTags) != 0 {
		t.Fatalf("folder tags after tag deletion = %+v, err %v", folderTags, err)
	}
	filtersAfterDelete, err := filterService.List(ctx, ownerID)
	if err != nil {
		t.Fatalf("list filters after tag deletion: %v", err)
	}
	if len(filtersAfterDelete) != 1 || filtersAfterDelete[0].ID != cascadeFilter.ID || filtersAfterDelete[0].TagID != nil {
		t.Fatalf("tag deletion did not clear smart filter tag: %+v", filtersAfterDelete)
	}
	if results, total, err := searchService.Search(ctx, ownerID, service.SearchInput{
		Type: "all", Sort: "name", Order: "asc", Limit: 50, TagID: &work.ID,
	}); err != nil || total != 0 || len(results) != 0 {
		t.Fatalf("deleted tag search returned %d/%d, err %v", len(results), total, err)
	}

	// Storage insights: usage, categories, recursive folder totals, and duplicate groups.
	var parentFolderID, childFolderID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name) VALUES ($1, 'Parent') RETURNING id`, insightsUserID).
		Scan(&parentFolderID); err != nil {
		t.Fatalf("create insights parent folder: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO folders (user_id, name, parent_folder_id) VALUES ($1, 'Child', $2) RETURNING id`,
		insightsUserID, parentFolderID).Scan(&childFolderID); err != nil {
		t.Fatalf("create insights child folder: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO folders (user_id, name) VALUES ($1, 'Empty')`, insightsUserID); err != nil {
		t.Fatalf("create empty folder: %v", err)
	}

	p4InsertFile(t, pool, insightsUserID, &childFolderID, "big-video.mp4", 100, "video/mp4", "dup-hash", false)
	p4InsertFile(t, pool, insightsUserID, &parentFolderID, "copy-video.mp4", 100, "video/mp4", "dup-hash", false)
	p4InsertFile(t, pool, insightsUserID, &childFolderID, "notes.txt", 20, "text/plain", "notes-hash", false)
	p4InsertFile(t, pool, insightsUserID, nil, "photo.jpg", 50, "image/jpeg", "image-hash", false)
	p4InsertFile(t, pool, insightsUserID, nil, "trashed.bin", 999, "application/octet-stream", "dup-hash", true)
	p4InsertFile(t, pool, otherID, nil, "other-copy.mp4", 100, "video/mp4", "dup-hash", false)

	insights, err := storageRepo.Insights(ctx, insightsUserID)
	if err != nil {
		t.Fatalf("get storage insights: %v", err)
	}
	if insights.Usage.ActiveBytes != 270 || insights.Usage.TrashBytes != 999 || insights.Usage.UsedBytes != 1269 {
		t.Fatalf("unexpected insights usage: %+v", insights.Usage)
	}
	if len(insights.Categories) != 3 ||
		insights.Categories[0].Category != "video" || insights.Categories[0].Bytes != 200 || insights.Categories[0].Count != 2 ||
		insights.Categories[1].Category != "image" || insights.Categories[2].Category != "document" {
		t.Fatalf("unexpected category insights: %+v", insights.Categories)
	}
	if len(insights.TopFiles) != 4 || insights.TopFiles[0].Size != 100 || insights.TopFiles[3].Name != "notes.txt" {
		t.Fatalf("unexpected top files: %+v", insights.TopFiles)
	}
	folderBytes := make(map[string]int64)
	folderPaths := make(map[string]string)
	for _, folder := range insights.TopFolders {
		folderBytes[folder.Name] = folder.Bytes
		folderPaths[folder.Name] = folder.Path
	}
	if len(insights.TopFolders) != 2 || folderBytes["Parent"] != 220 || folderBytes["Child"] != 120 ||
		folderPaths["Parent"] != "Parent" || folderPaths["Child"] != "Parent/Child" {
		t.Fatalf("unexpected top folders: %+v", insights.TopFolders)
	}
	if len(insights.DuplicateGroups) != 1 {
		t.Fatalf("duplicate groups = %d, want 1", len(insights.DuplicateGroups))
	}
	group := insights.DuplicateGroups[0]
	if group.FileCount != 2 || group.BytesPerFile != 100 || group.ReclaimableBytes != 100 || len(group.Files) != 2 {
		t.Fatalf("unexpected duplicate group: %+v", group)
	}

	otherInsights, err := storageRepo.Insights(ctx, otherID)
	if err != nil {
		t.Fatalf("get other user's insights: %v", err)
	}
	if otherInsights.Usage.ActiveBytes != 100 || len(otherInsights.DuplicateGroups) != 0 {
		t.Fatalf("other user's insights leaked data: %+v", otherInsights)
	}
	emptyInsights, err := storageRepo.Insights(ctx, emptyUserID)
	if err != nil {
		t.Fatalf("get empty user's insights: %v", err)
	}
	if emptyInsights.Categories == nil || emptyInsights.TopFiles == nil || emptyInsights.TopFolders == nil || emptyInsights.DuplicateGroups == nil {
		t.Fatalf("empty insights returned nil arrays: %+v", emptyInsights)
	}
}

func p4CreateUser(t *testing.T, pool *pgxpool.Pool, prefix string) uuid.UUID {
	t.Helper()
	email := fmt.Sprintf("%s_%d@example.com", prefix, time.Now().UnixNano())
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, 'password-hash', $2) RETURNING id`, email, prefix).Scan(&id); err != nil {
		t.Fatalf("create user %s: %v", prefix, err)
	}
	return id
}

func p4Upload(
	ctx context.Context,
	files *service.FileService,
	userID uuid.UUID,
	parentID *uuid.UUID,
	name, content string,
	conflict service.UploadConflictStrategy,
) (*service.FileDTO, error) {
	key, _, err := files.ReserveUpload(ctx, userID, int64(len(content)), false)
	if err != nil {
		return nil, err
	}
	actualName, existing, err := files.ResolveUploadConflict(ctx, userID, parentID, name, conflict)
	if err != nil {
		files.ReleaseUpload(ctx, key, false)
		return nil, err
	}
	if conflict == service.ConflictSkip && existing != nil {
		files.ReleaseUpload(ctx, key, false)
		return files.GetFile(ctx, existing.ID, userID)
	}
	if conflict == service.ConflictReplace && existing != nil {
		if _, err := files.UploadVersion(ctx, userID, existing.ID, key, existing.Name, strings.NewReader(content), int64(len(content))); err != nil {
			files.ReleaseUpload(ctx, key, true)
			return nil, err
		}
		return files.GetFile(ctx, existing.ID, userID)
	}
	uploaded, err := files.Upload(ctx, userID, key, actualName, strings.NewReader(content), int64(len(content)), parentID)
	if err != nil {
		files.ReleaseUpload(ctx, key, true)
		return nil, err
	}
	return uploaded, nil
}

func p4InsertFile(
	t *testing.T,
	pool *pgxpool.Pool,
	userID uuid.UUID,
	parentID *uuid.UUID,
	name string,
	size int64,
	mimeType, hash string,
	deleted bool,
) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO files (user_id, name, object_key, size, mime_type, sha256_hash, parent_folder_id, is_deleted, deleted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $8 THEN NOW() ELSE NULL END)`,
		userID, name, "objects/"+uuid.NewString(), size, mimeType, hash, parentID, deleted); err != nil {
		t.Fatalf("insert file %s: %v", name, err)
	}
}
