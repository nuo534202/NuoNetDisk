package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type FileRepository struct {
	pool *pgxpool.Pool
}

func NewFileRepository(pool *pgxpool.Pool) *FileRepository {
	return &FileRepository{pool: pool}
}

func (r *FileRepository) GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.File, error) {
	query := `
		SELECT id, user_id, name, object_key, size, mime_type, sha256_hash,
		       parent_folder_id, is_deleted, deleted_at, version, created_at, updated_at,
 EXISTS (SELECT 1 FROM favorites s WHERE s.user_id = $2 AND s.file_id = files.id)
		FROM files WHERE id = $1 AND user_id = $2`
	file := &model.File{}
	err := r.pool.QueryRow(ctx, query, id, userID).
		Scan(&file.ID, &file.UserID, &file.Name, &file.ObjectKey, &file.Size, &file.MimeType,
			&file.SHA256Hash, &file.ParentFolderID, &file.IsDeleted, &file.DeletedAt,
			&file.Version, &file.CreatedAt, &file.UpdatedAt, &file.IsFavorite)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return file, nil
}

func (r *FileRepository) ListByFolder(ctx context.Context, userID uuid.UUID, folderID *uuid.UUID, offset, limit int, sort, order string) ([]*model.File, int, error) {
	if order != "asc" && order != "desc" {
		order = "asc"
	}
	validSorts := map[string]bool{"name": true, "size": true, "created_at": true, "updated_at": true}
	if !validSorts[sort] {
		sort = "name"
	}

	countQuery := `
		SELECT COUNT(*) FROM files
		WHERE user_id = $1 AND parent_folder_id IS NOT DISTINCT FROM $2 AND is_deleted = FALSE`
	var total int
	err := r.pool.QueryRow(ctx, countQuery, userID, folderID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, user_id, name, object_key, size, mime_type, sha256_hash,
		       parent_folder_id, is_deleted, deleted_at, version, created_at, updated_at,
		       EXISTS (SELECT 1 FROM favorites s WHERE s.user_id = $1 AND s.file_id = files.id)
		FROM files
		WHERE user_id = $1 AND parent_folder_id IS NOT DISTINCT FROM $2 AND is_deleted = FALSE
		ORDER BY %s %s
		OFFSET $3 LIMIT $4`, sort, order)

	rows, err := r.pool.Query(ctx, query, userID, folderID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var files []*model.File
	for rows.Next() {
		f := &model.File{}
		err := rows.Scan(&f.ID, &f.UserID, &f.Name, &f.ObjectKey, &f.Size, &f.MimeType,
			&f.SHA256Hash, &f.ParentFolderID, &f.IsDeleted, &f.DeletedAt,
			&f.Version, &f.CreatedAt, &f.UpdatedAt, &f.IsFavorite)
		if err != nil {
			return nil, 0, err
		}
		files = append(files, f)
	}
	return files, total, rows.Err()
}

func (r *FileRepository) Update(ctx context.Context, file *model.File) error {
	query := `
		UPDATE files SET name = $1, parent_folder_id = $2, version = version + 1, updated_at = NOW()
		WHERE id = $3 AND user_id = $4 AND version = $5 AND is_deleted = FALSE
		RETURNING version, updated_at`
	return withUserWrite(ctx, r.pool, file.UserID, func(tx pgx.Tx) error {
		if err := requireLiveFolder(ctx, tx, file.UserID, file.ParentFolderID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, query, file.Name, file.ParentFolderID, file.ID, file.UserID, file.Version).Scan(&file.Version, &file.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrConflict
		}
		return writeConflict(err)
	})
}

func (r *FileRepository) SoftDelete(ctx context.Context, id, userID uuid.UUID) error {
	return withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE files SET is_deleted=TRUE, deleted_at=NOW(), version=version+1, updated_at=NOW()
            WHERE id=$1 AND user_id=$2 AND NOT is_deleted`, id, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return model.ErrNotFound
		}
		return nil
	})
}

func (r *FileRepository) ListDeleted(ctx context.Context, userID uuid.UUID, offset, limit int) ([]*model.File, int, error) {
	countQuery := `SELECT COUNT(*) FROM files WHERE user_id = $1 AND is_deleted = TRUE`
	var total int
	err := r.pool.QueryRow(ctx, countQuery, userID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, user_id, name, object_key, size, mime_type, sha256_hash,
		       parent_folder_id, is_deleted, deleted_at, version, created_at, updated_at
		FROM files
		WHERE user_id = $1 AND is_deleted = TRUE
		ORDER BY deleted_at DESC
		OFFSET $2 LIMIT $3`

	rows, err := r.pool.Query(ctx, query, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var files []*model.File
	for rows.Next() {
		f := &model.File{}
		err := rows.Scan(&f.ID, &f.UserID, &f.Name, &f.ObjectKey, &f.Size, &f.MimeType,
			&f.SHA256Hash, &f.ParentFolderID, &f.IsDeleted, &f.DeletedAt,
			&f.Version, &f.CreatedAt, &f.UpdatedAt)
		if err != nil {
			return nil, 0, err
		}
		files = append(files, f)
	}
	return files, total, rows.Err()
}

const fileColumns = `id, user_id, name, object_key, size, mime_type, sha256_hash,
	parent_folder_id, is_deleted, deleted_at, version, created_at, updated_at`

func scanFile(row pgx.Row) (*model.File, error) {
	file := &model.File{}
	err := row.Scan(&file.ID, &file.UserID, &file.Name, &file.ObjectKey, &file.Size, &file.MimeType,
		&file.SHA256Hash, &file.ParentFolderID, &file.IsDeleted, &file.DeletedAt,
		&file.Version, &file.CreatedAt, &file.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return file, nil
}

func (r *FileRepository) GetByNameAndParent(ctx context.Context, userID uuid.UUID, name string, parentID *uuid.UUID) (*model.File, error) {
	query := `SELECT ` + fileColumns + `
		FROM files
		WHERE user_id = $1 AND name = $2 AND parent_folder_id IS NOT DISTINCT FROM $3
		  AND is_deleted = FALSE`
	return scanFile(r.pool.QueryRow(ctx, query, userID, name, parentID))
}

func (r *FileRepository) ListByIDs(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]*model.File, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	query := `SELECT ` + fileColumns + `
		FROM files WHERE user_id = $1 AND id = ANY($2) AND is_deleted = FALSE`
	rows, err := r.pool.Query(ctx, query, userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*model.File
	for rows.Next() {
		file, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

// FileRecursiveRow is a file found under one of the selected root folders.
// FolderPath starts with the root folder's name.
type FileRecursiveRow struct {
	RootID     uuid.UUID
	FolderPath string
	File       *model.File
}

// ListFilesRecursive returns all non-deleted files under the given root
// folders, scoped to the owner. It is used to build ZIP archives.
func (r *FileRepository) ListFilesRecursive(ctx context.Context, userID uuid.UUID, rootIDs []uuid.UUID) ([]FileRecursiveRow, error) {
	query := `
		WITH RECURSIVE tree AS (
			SELECT id, name, parent_folder_id, id AS root_id, name::text AS rel_path, 0 AS depth
			FROM folders
			WHERE id = ANY($1) AND user_id = $2 AND is_deleted = FALSE
			UNION ALL
			SELECT f.id, f.name, f.parent_folder_id, t.root_id, t.rel_path || '/' || f.name, t.depth + 1
			FROM folders f
			JOIN tree t ON f.parent_folder_id = t.id
			WHERE f.user_id = $2 AND f.is_deleted = FALSE AND t.depth < 64
		)
		SELECT t.root_id, t.rel_path, f.id, f.user_id, f.name, f.object_key, f.size, f.mime_type,
		       f.sha256_hash, f.parent_folder_id, f.is_deleted, f.deleted_at, f.version,
		       f.created_at, f.updated_at
		FROM tree t
		JOIN files f ON f.parent_folder_id = t.id
		WHERE f.user_id = $2 AND f.is_deleted = FALSE
		ORDER BY t.rel_path, f.name`
	rows, err := r.pool.Query(ctx, query, rootIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []FileRecursiveRow
	for rows.Next() {
		var row FileRecursiveRow
		file := &model.File{}
		if err := rows.Scan(&row.RootID, &row.FolderPath,
			&file.ID, &file.UserID, &file.Name, &file.ObjectKey, &file.Size, &file.MimeType,
			&file.SHA256Hash, &file.ParentFolderID, &file.IsDeleted, &file.DeletedAt,
			&file.Version, &file.CreatedAt, &file.UpdatedAt); err != nil {
			return nil, err
		}
		row.File = file
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *FileRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM files WHERE is_deleted = false").Scan(&count)
	return count, err
}

func (r *FileRepository) TotalSize(ctx context.Context) (int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, "SELECT COALESCE(SUM(size), 0) FROM files WHERE is_deleted = false").Scan(&total)
	return total, err
}

func (r *FileRepository) CountDeleted(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM files WHERE is_deleted = true").Scan(&count)
	return count, err
}

func (r *FileRepository) ListMedia(ctx context.Context, userID uuid.UUID, mediaType string, offset, limit int) ([]*model.File, int, error) {
	condition := "mime_type LIKE 'image/%' OR mime_type LIKE 'video/%' OR mime_type LIKE 'audio/%'"
	args := []any{userID}
	switch mediaType {
	case "":
	case "image":
		condition = "mime_type LIKE 'image/%'"
	case "video":
		condition = "mime_type LIKE 'video/%'"
	case "audio":
		condition = "mime_type LIKE 'audio/%'"
	default:
		return nil, 0, model.ErrInvalidInput
	}

	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM files
		WHERE user_id = $1 AND is_deleted = FALSE AND (`+condition+`)`, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+fileColumns+`
		FROM files
		WHERE user_id = $1 AND is_deleted = FALSE AND (`+condition+`)
		ORDER BY updated_at DESC, id DESC
		OFFSET $2 LIMIT $3`, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	files := make([]*model.File, 0)
	for rows.Next() {
		file, err := scanFile(rows)
		if err != nil {
			return nil, 0, err
		}
		files = append(files, file)
	}
	return files, total, rows.Err()
}

func (r *FileRepository) ListTeamMedia(ctx context.Context, ownerID uuid.UUID, folderIDs []uuid.UUID, mediaType string, offset, limit int) ([]*model.File, int, error) {
	if len(folderIDs) == 0 {
		return []*model.File{}, 0, nil
	}
	condition := "mime_type LIKE 'image/%' OR mime_type LIKE 'video/%' OR mime_type LIKE 'audio/%'"
	switch mediaType {
	case "":
	case "image":
		condition = "mime_type LIKE 'image/%'"
	case "video":
		condition = "mime_type LIKE 'video/%'"
	case "audio":
		condition = "mime_type LIKE 'audio/%'"
	default:
		return nil, 0, model.ErrInvalidInput
	}

	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM files
		WHERE user_id = $1 AND parent_folder_id = ANY($2) AND NOT is_deleted AND (`+condition+`)`,
		ownerID, folderIDs).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+fileColumns+`
		FROM files
		WHERE user_id = $1 AND parent_folder_id = ANY($2) AND NOT is_deleted AND (`+condition+`)
		ORDER BY updated_at DESC, id DESC
		OFFSET $3 LIMIT $4`, ownerID, folderIDs, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	files := make([]*model.File, 0)
	for rows.Next() {
		file, err := scanFile(rows)
		if err != nil {
			return nil, 0, err
		}
		files = append(files, file)
	}
	return files, total, rows.Err()
}
