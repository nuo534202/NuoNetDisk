package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type RecycleBinRepository struct {
	pool *pgxpool.Pool
}

func NewRecycleBinRepository(pool *pgxpool.Pool) *RecycleBinRepository {
	return &RecycleBinRepository{pool: pool}
}

type DeletedItem struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Type   model.ResourceType
}

func (r *RecycleBinRepository) Expired(ctx context.Context, cutoff time.Time, limit int) ([]DeletedItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, kind FROM (
		    SELECT id, user_id, 'folder' AS kind, deleted_at FROM folders
		    WHERE is_deleted AND deleted_at <= $1
		    UNION ALL
		    SELECT id, user_id, 'file', deleted_at FROM files
		    WHERE is_deleted AND deleted_at <= $1
		) expired ORDER BY deleted_at, kind DESC, id LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []DeletedItem
	for rows.Next() {
		var item DeletedItem
		if err := rows.Scan(&item.ID, &item.UserID, &item.Type); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *RecycleBinRepository) Purge(ctx context.Context, item DeletedItem, cutoff *time.Time) ([]string, error) {
	var keys []string
	err := withUserWrite(ctx, r.pool, item.UserID, func(tx pgx.Tx) error {
		fileIDs := []uuid.UUID{item.ID}
		var folderIDs []uuid.UUID
		if item.Type == model.ResourceTypeFile {
			if err := requireDeleted(ctx, tx, "files", item, cutoff); err != nil {
				return err
			}
		} else {
			if err := requireDeleted(ctx, tx, "folders", item, cutoff); err != nil {
				return err
			}
			var err error
			folderIDs, fileIDs, err = deletedTree(ctx, tx, item)
			if err != nil {
				return err
			}
		}

		var err error
		keys, err = queueDeletedObjects(ctx, tx, item.UserID, fileIDs)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM files WHERE id = ANY($1) AND user_id = $2 AND is_deleted`, fileIDs, item.UserID); err != nil {
			return err
		}
		if len(folderIDs) > 0 {
			_, err = tx.Exec(ctx, `DELETE FROM folders WHERE id = ANY($1) AND user_id = $2 AND is_deleted`, folderIDs, item.UserID)
		}
		return err
	})
	return keys, err
}

func requireDeleted(ctx context.Context, tx pgx.Tx, table string, item DeletedItem, cutoff *time.Time) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM `+table+` WHERE id = $1 AND user_id = $2 AND is_deleted
		AND ($3::timestamptz IS NULL OR deleted_at <= $3)`, item.ID, item.UserID, cutoff).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}

func deletedTree(ctx context.Context, tx pgx.Tx, item DeletedItem) (folders, files []uuid.UUID, err error) {
	rows, err := tx.Query(ctx, `
		WITH RECURSIVE tree AS (
		    SELECT $1::uuid AS id
		    UNION
		    SELECT f.id FROM folders f JOIN tree t ON f.parent_folder_id = t.id
		    WHERE f.user_id = $2 AND f.is_deleted
		)
		SELECT id, 'folder' FROM tree
		UNION ALL
		SELECT f.id, CASE WHEN f.user_id = $2 AND f.is_deleted THEN 'file' ELSE 'blocked' END
		FROM files f JOIN tree t ON f.parent_folder_id = t.id
		UNION ALL
		SELECT f.id, 'blocked' FROM folders f JOIN tree t ON f.parent_folder_id = t.id
		WHERE f.user_id <> $2 OR NOT f.is_deleted`, item.ID, item.UserID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, nil, err
		}
		switch kind {
		case "folder":
			folders = append(folders, id)
		case "file":
			files = append(files, id)
		default:
			// A legacy invalid tree must not cascade into live or foreign items.
			return nil, nil, model.ErrConflict
		}
	}
	return folders, files, rows.Err()
}

func queueDeletedObjects(ctx context.Context, tx pgx.Tx, userID uuid.UUID, fileIDs []uuid.UUID) ([]string, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		INSERT INTO pending_objects (object_key, user_id, size, cleanup_after)
		SELECT object_key, user_id, size, NOW() FROM files WHERE id = ANY($1) AND user_id = $2 AND is_deleted
		UNION ALL
		SELECT v.object_key, f.user_id, v.size, NOW()
		FROM file_versions v JOIN files f ON v.file_id = f.id
		WHERE f.id = ANY($1) AND f.user_id = $2 AND f.is_deleted
		RETURNING object_key`, fileIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (r *RecycleBinRepository) RestoreFile(ctx context.Context, userID, id uuid.UUID) (*model.File, error) {
	var file *model.File
	err := withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		var err error
		var parent *uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT parent_folder_id FROM files WHERE id = $1 AND user_id = $2 AND is_deleted`, id, userID).Scan(&parent)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err = checkRestoreParent(ctx, tx, userID, parent); err != nil {
			return err
		}
		file, err = scanFile(tx.QueryRow(ctx, `
			UPDATE files SET is_deleted = FALSE, deleted_at = NULL, version = version + 1, updated_at = NOW()
			WHERE id = $1 AND user_id = $2 RETURNING `+fileColumns, id, userID))
		return writeConflict(err)
	})
	return file, err
}

func (r *RecycleBinRepository) RestoreFolder(ctx context.Context, userID, id uuid.UUID) (*model.Folder, error) {
	var folder model.Folder
	err := withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		var deletedAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT parent_folder_id, deleted_at FROM folders WHERE id = $1 AND user_id = $2 AND is_deleted`,
			id, userID).Scan(&folder.ParentFolderID, &deletedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := checkRestoreParent(ctx, tx, userID, folder.ParentFolderID); err != nil {
			return err
		}
		// Only restore items soft-deleted with this folder. Independently
		// deleted children keep their own recycle bin state and expiration.
		_, err = tx.Exec(ctx, `
			WITH RECURSIVE tree AS (
			    SELECT $1::uuid AS id
			    UNION
			    SELECT f.id FROM folders f JOIN tree t ON f.parent_folder_id = t.id
			    WHERE f.user_id = $2 AND f.is_deleted AND f.deleted_at = $3
			), restored AS (
			    UPDATE folders SET is_deleted = FALSE, deleted_at = NULL, version = version + 1, updated_at = NOW()
			    WHERE id IN (SELECT id FROM tree) RETURNING id
			)
			UPDATE files SET is_deleted = FALSE, deleted_at = NULL, version = version + 1, updated_at = NOW()
			WHERE user_id = $2 AND is_deleted AND deleted_at = $3
			  AND parent_folder_id IN (SELECT id FROM restored)`, id, userID, deletedAt)
		if err != nil {
			return writeConflict(err)
		}
		return tx.QueryRow(ctx, `
			SELECT id, user_id, name, version, created_at, updated_at FROM folders WHERE id = $1`, id).
			Scan(&folder.ID, &folder.UserID, &folder.Name, &folder.Version, &folder.CreatedAt, &folder.UpdatedAt)
	})
	return &folder, err
}

func checkRestoreParent(ctx context.Context, tx pgx.Tx, userID uuid.UUID, parentID *uuid.UUID) error {
	err := requireLiveFolder(ctx, tx, userID, parentID)
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrRestoreParent
	}
	return err
}
