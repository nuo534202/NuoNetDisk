package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type TagRepository struct {
	pool *pgxpool.Pool
}

func NewTagRepository(pool *pgxpool.Pool) *TagRepository {
	return &TagRepository{pool: pool}
}

const tagColumns = `id, user_id, name, color, created_at, updated_at`

func scanTag(row pgx.Row) (*model.Tag, error) {
	tag := &model.Tag{}
	err := row.Scan(&tag.ID, &tag.UserID, &tag.Name, &tag.Color, &tag.CreatedAt, &tag.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return tag, nil
}

func (r *TagRepository) List(ctx context.Context, userID uuid.UUID) ([]*model.Tag, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+tagColumns+` FROM tags
		WHERE user_id = $1 ORDER BY lower(name), id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]*model.Tag, 0)
	for rows.Next() {
		tag, err := scanTag(rows)
		if err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (r *TagRepository) Create(ctx context.Context, userID uuid.UUID, name, color string) (*model.Tag, error) {
	tag, err := scanTag(r.pool.QueryRow(ctx, `
		INSERT INTO tags (user_id, name, color) VALUES ($1, $2, $3)
		RETURNING `+tagColumns, userID, name, color))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, writeConflict(err)
	}
	return tag, err
}

func (r *TagRepository) Update(ctx context.Context, userID, tagID uuid.UUID, name, color *string) (*model.Tag, error) {
	tag, err := scanTag(r.pool.QueryRow(ctx, `
		UPDATE tags
		SET name = COALESCE($3, name), color = COALESCE($4, color), updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING `+tagColumns, tagID, userID, name, color))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, err
		}
		return nil, writeConflict(err)
	}
	return tag, nil
}

func (r *TagRepository) Delete(ctx context.Context, userID, tagID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM tags WHERE id = $1 AND user_id = $2`, tagID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *TagRepository) ListForFile(ctx context.Context, userID, fileID uuid.UUID) ([]*model.Tag, error) {
	if err := r.requireFile(ctx, userID, fileID); err != nil {
		return nil, err
	}
	return r.listAssigned(ctx, "file_tags", "file_id", userID, fileID)
}

func (r *TagRepository) ListForFolder(ctx context.Context, userID, folderID uuid.UUID) ([]*model.Tag, error) {
	if err := r.requireFolder(ctx, userID, folderID); err != nil {
		return nil, err
	}
	return r.listAssigned(ctx, "folder_tags", "folder_id", userID, folderID)
}

func (r *TagRepository) listAssigned(ctx context.Context, table, column string, userID, resourceID uuid.UUID) ([]*model.Tag, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.user_id, t.name, t.color, t.created_at, t.updated_at
		FROM `+table+` rt JOIN tags t ON t.id = rt.tag_id
		WHERE rt.`+column+` = $1 AND t.user_id = $2
		ORDER BY lower(t.name), t.id`, resourceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]*model.Tag, 0)
	for rows.Next() {
		tag, err := scanTag(rows)
		if err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (r *TagRepository) SetForFile(ctx context.Context, userID, fileID uuid.UUID, tagIDs []uuid.UUID) error {
	return r.setAssigned(ctx, userID, fileID, tagIDs, "files", "file_tags", "file_id")
}

func (r *TagRepository) SetForFolder(ctx context.Context, userID, folderID uuid.UUID, tagIDs []uuid.UUID) error {
	return r.setAssigned(ctx, userID, folderID, tagIDs, "folders", "folder_tags", "folder_id")
}

func (r *TagRepository) setAssigned(ctx context.Context, userID, resourceID uuid.UUID, tagIDs []uuid.UUID, resourceTable, joinTable, resourceColumn string) error {
	return withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM `+resourceTable+` WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, resourceID, userID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if len(tagIDs) > 0 {
			var count int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM tags WHERE user_id = $1 AND id = ANY($2)`, userID, tagIDs).Scan(&count); err != nil {
				return err
			}
			if count != len(tagIDs) {
				return model.ErrInvalidInput
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM `+joinTable+` WHERE `+resourceColumn+` = $1`, resourceID); err != nil {
			return err
		}
		for _, tagID := range tagIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO `+joinTable+` (`+resourceColumn+`, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, resourceID, tagID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *TagRepository) requireFile(ctx context.Context, userID, fileID uuid.UUID) error {
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT id FROM files WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, fileID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}

func (r *TagRepository) requireFolder(ctx context.Context, userID, folderID uuid.UUID) error {
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT id FROM folders WHERE id = $1 AND user_id = $2 AND NOT is_deleted`, folderID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}

func (r *TagRepository) GetByID(ctx context.Context, userID, tagID uuid.UUID) (*model.Tag, error) {
	return scanTag(r.pool.QueryRow(ctx, `
		SELECT `+tagColumns+` FROM tags WHERE id = $1 AND user_id = $2`, tagID, userID))
}
