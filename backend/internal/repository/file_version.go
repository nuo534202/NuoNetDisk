package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

func (r *FileRepository) InsertUploaded(ctx context.Context, file *model.File) error {
	return withUserWrite(ctx, r.pool, file.UserID, func(tx pgx.Tx) error {
		if err := requireLiveFolder(ctx, tx, file.UserID, file.ParentFolderID); err != nil {
			return err
		}
		if err := consumeReservation(ctx, tx, file.UserID, file.ObjectKey, file.Size); err != nil {
			return err
		}
		return writeConflict(tx.QueryRow(ctx, `
			INSERT INTO files (user_id, name, object_key, size, mime_type, sha256_hash, parent_folder_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, version, created_at, updated_at`, file.UserID, file.Name, file.ObjectKey,
			file.Size, file.MimeType, file.SHA256Hash, file.ParentFolderID).
			Scan(&file.ID, &file.Version, &file.CreatedAt, &file.UpdatedAt))
	})
}

func requireLiveFolder(ctx context.Context, db rowQuerier, userID uuid.UUID, folderID *uuid.UUID) error {
	if folderID == nil {
		return nil
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM folders WHERE id = $1 AND user_id = $2 AND NOT is_deleted`,
		*folderID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}

func writeConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return model.ErrConflict
	}
	return err
}

const versionRows = `
	WITH current_file AS (
	    SELECT id, name, content_version, object_key, size, mime_type, sha256_hash, content_created_at
	    FROM files WHERE id = $1 AND user_id = $2 AND NOT is_deleted
	), versions AS (
	    SELECT name, content_version AS number, object_key, size, mime_type, sha256_hash,
	           content_created_at AS created_at, TRUE AS is_current
	    FROM current_file
	    UNION ALL
	    SELECT f.name, v.number, v.object_key, v.size, v.mime_type, v.sha256_hash, v.created_at, FALSE
	    FROM file_versions v JOIN current_file f ON f.id = v.file_id
	)
	SELECT name, number, object_key, size, mime_type, sha256_hash, created_at, is_current FROM versions`

func scanVersion(row pgx.Row, name *string, v *model.FileVersion) error {
	return row.Scan(name, &v.Number, &v.ObjectKey, &v.Size, &v.MimeType, &v.SHA256Hash, &v.CreatedAt, &v.IsCurrent)
}

func (r *FileRepository) ListVersions(ctx context.Context, userID, fileID uuid.UUID, offset, limit int) ([]model.FileVersion, error) {
	file, err := r.GetByID(ctx, fileID, userID)
	if err != nil {
		return nil, err
	}
	if file.IsDeleted {
		return nil, model.ErrNotFound
	}
	rows, err := r.pool.Query(ctx, versionRows+` ORDER BY is_current DESC, number DESC OFFSET $3 LIMIT $4`,
		fileID, userID, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	versions := make([]model.FileVersion, 0)
	for rows.Next() {
		var name string
		var version model.FileVersion
		if err := scanVersion(rows, &name, &version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

func (r *FileRepository) Version(ctx context.Context, userID, fileID uuid.UUID, number int) (model.FileVersion, string, error) {
	var version model.FileVersion
	var name string
	err := scanVersion(r.pool.QueryRow(ctx, versionRows+` WHERE number = $3`, fileID, userID, number), &name, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = model.ErrNotFound
	}
	return version, name, err
}

func currentVersion(ctx context.Context, tx pgx.Tx, userID, fileID uuid.UUID) (model.FileVersion, string, error) {
	var version model.FileVersion
	var name string
	err := scanVersion(tx.QueryRow(ctx, `
		SELECT name, content_version, object_key, size, mime_type, sha256_hash, content_created_at, TRUE
		FROM files WHERE id = $1 AND user_id = $2 AND NOT is_deleted FOR UPDATE`, fileID, userID), &name, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = model.ErrNotFound
	}
	return version, name, err
}

func swapCurrentVersion(ctx context.Context, tx pgx.Tx, fileID uuid.UUID, previous, next model.FileVersion) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO file_versions (file_id, number, object_key, size, mime_type, sha256_hash, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, fileID, previous.Number, previous.ObjectKey,
		previous.Size, previous.MimeType, previous.SHA256Hash, previous.CreatedAt); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE files SET content_version = $2, object_key = $3, size = $4, mime_type = $5, sha256_hash = $6,
		                 content_created_at = $7, version = version + 1, updated_at = NOW()
		WHERE id = $1`, fileID, next.Number, next.ObjectKey, next.Size, next.MimeType, next.SHA256Hash, next.CreatedAt)
	return err
}

func (r *FileRepository) InsertVersion(ctx context.Context, userID, fileID uuid.UUID, next *model.FileVersion) error {
	return withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		previous, name, err := currentVersion(ctx, tx, userID, fileID)
		if err != nil {
			return err
		}
		if err := consumeReservation(ctx, tx, userID, next.ObjectKey, next.Size); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			SELECT GREATEST($2, COALESCE(MAX(number), 0)) + 1, clock_timestamp()
			FROM file_versions WHERE file_id = $1`, fileID, previous.Number).Scan(&next.Number, &next.CreatedAt)
		if err != nil {
			return err
		}
		next.IsCurrent = true
		if err := swapCurrentVersion(ctx, tx, fileID, previous, *next); err != nil {
			return err
		}
		return recordActivity(ctx, tx, model.DriveActivity{
			UserID: userID, Action: "version_upload", ResourceType: "file", ResourceID: &fileID, ResourceName: name,
		})
	})
}

func (r *FileRepository) RestoreVersion(ctx context.Context, userID, fileID uuid.UUID, number int) (model.FileVersion, error) {
	var next model.FileVersion
	err := withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		previous, name, err := currentVersion(ctx, tx, userID, fileID)
		if err != nil {
			return err
		}
		if previous.Number == number {
			next = previous
			return nil
		}
		err = tx.QueryRow(ctx, `
			DELETE FROM file_versions WHERE file_id = $1 AND number = $2
			RETURNING number, object_key, size, mime_type, sha256_hash, created_at`, fileID, number).
			Scan(&next.Number, &next.ObjectKey, &next.Size, &next.MimeType, &next.SHA256Hash, &next.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		next.IsCurrent = true
		if err := swapCurrentVersion(ctx, tx, fileID, previous, next); err != nil {
			return err
		}
		return recordActivity(ctx, tx, model.DriveActivity{
			UserID: userID, Action: "version_restore", ResourceType: "file", ResourceID: &fileID, ResourceName: name,
		})
	})
	return next, err
}
