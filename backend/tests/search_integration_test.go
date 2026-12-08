package tests

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/service"
)

// TestSearchIntegration exercises the search SQL against a real PostgreSQL
// instance. It is opt-in: set E2E_DATABASE_URL to run it, otherwise it skips.
func TestSearchIntegration(t *testing.T) {
	dsn := os.Getenv("E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("E2E_DATABASE_URL not set")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	email := fmt.Sprintf("it_%d@example.com", time.Now().UnixNano())
	var userID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, 'x', 'it') RETURNING id`,
		email,
	).Scan(&userID); err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("cleanup test user: %v", err)
		}
	})

	var folderID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO folders (user_id, name) VALUES ($1, 'it-folder') RETURNING id`,
		userID,
	).Scan(&folderID); err != nil {
		t.Fatalf("create test folder: %v", err)
	}

	fileID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO files (id, user_id, name, object_key, size, mime_type, sha256_hash, parent_folder_id)
		 VALUES ($1, $2, 'hello.txt', $3, 11, 'text/plain', 'hash', $4)`,
		fileID, userID, "objects/"+uuid.New().String(), folderID,
	); err != nil {
		t.Fatalf("create test file: %v", err)
	}

	searchService := service.NewSearchService(
		repository.NewSearchRepository(pool),
		repository.NewFolderRepository(pool),
	)

	results, total, err := searchService.Search(ctx, userID, service.SearchInput{
		Query: "hello",
		Type:  "all",
		Sort:  "name",
		Order: "asc",
		Limit: 50,
	})
	if err != nil {
		t.Fatalf("search by name failed: %v", err)
	}
	if total != 1 || len(results) != 1 {
		t.Fatalf("expected 1 result, got total=%d len=%d", total, len(results))
	}
	if results[0].ID != fileID {
		t.Errorf("result id = %v, want %v", results[0].ID, fileID)
	}
	if results[0].Location != "it-folder" {
		t.Errorf("location = %q, want it-folder", results[0].Location)
	}

	_, _, err = searchService.Search(ctx, userID, service.SearchInput{
		Category: "document",
		Sort:     "name",
		Order:    "asc",
		Limit:    50,
	})
	if err != nil {
		t.Fatalf("search by category failed: %v", err)
	}

	sizeMin := int64(0)
	_, _, err = searchService.Search(ctx, userID, service.SearchInput{
		Sort:    "size",
		Order:   "desc",
		SizeMin: &sizeMin,
		Limit:   50,
	})
	if err != nil {
		t.Fatalf("search sorted by size failed: %v", err)
	}
}
