package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type FavoritesRepository struct {
	pool *pgxpool.Pool
}

func NewFavoritesRepository(pool *pgxpool.Pool) *FavoritesRepository {
	return &FavoritesRepository{pool: pool}
}

func (r *FavoritesRepository) Set(ctx context.Context, userID, resourceID uuid.UUID, resourceType model.ResourceType, favorite bool) error {
	var table, column string
	switch resourceType {
	case model.ResourceTypeFile:
		table, column = "files", "file_id"
	case model.ResourceTypeFolder:
		table, column = "folders", "folder_id"
	default:
		return model.ErrInvalidInput
	}

	return withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM `+table+` WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
			resourceID, userID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		query := `DELETE FROM favorites WHERE user_id = $1 AND ` + column + ` = $2`
		if favorite {
			query = `INSERT INTO favorites (user_id, ` + column + `) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		}
		_, err = tx.Exec(ctx, query, userID, id)
		return err
	})
}

func (r *FavoritesRepository) List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.DriveShortcut, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT f.id, 'file' AS kind, f.name, f.parent_folder_id, s.created_at AS recorded_at
		FROM favorites s JOIN files f ON f.id = s.file_id AND f.user_id = s.user_id
		WHERE s.user_id = $1 AND NOT f.is_deleted
		UNION ALL
		SELECT f.id, 'folder', f.name, f.parent_folder_id, s.created_at
		FROM favorites s JOIN folders f ON f.id = s.folder_id AND f.user_id = s.user_id
		WHERE s.user_id = $1 AND NOT f.is_deleted
		ORDER BY recorded_at DESC, kind, id OFFSET $2 LIMIT $3`, userID, offset, limit)
	return scanShortcuts(rows, err)
}

func (r *FavoritesRepository) ListRecent(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.DriveShortcut, error) {
	rows, err := r.pool.Query(ctx, `
		WITH last_access AS (
		    SELECT resource_id, MAX(recorded_at) AS recorded_at FROM drive_activity
		    WHERE user_id = $1 AND resource_type = 'file' AND NOT via_share
		      AND action IN ('upload', 'download', 'preview', 'version_upload', 'version_download', 'version_restore')
		    GROUP BY resource_id
		)
		SELECT f.id, 'file', f.name, f.parent_folder_id, a.recorded_at
		FROM last_access a JOIN files f ON f.id = a.resource_id
		WHERE f.user_id = $1 AND NOT f.is_deleted
		ORDER BY a.recorded_at DESC, f.id OFFSET $2 LIMIT $3`, userID, offset, limit)
	return scanShortcuts(rows, err)
}

func scanShortcuts(rows pgx.Rows, err error) ([]model.DriveShortcut, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]model.DriveShortcut, 0)
	for rows.Next() {
		var item model.DriveShortcut
		if err := rows.Scan(&item.ID, &item.ResourceType, &item.Name, &item.ParentID, &item.RecordedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
