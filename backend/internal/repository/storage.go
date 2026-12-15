package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type StorageRepository struct {
	pool *pgxpool.Pool
}

func NewStorageRepository(pool *pgxpool.Pool) *StorageRepository {
	return &StorageRepository{pool: pool}
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func getUsage(ctx context.Context, db rowQuerier, userID uuid.UUID) (model.StorageUsage, error) {
	var usage model.StorageUsage
	err := db.QueryRow(ctx, `
		SELECT storage_quota_bytes,
		       COALESCE((SELECT SUM(size) FROM files WHERE user_id = u.id AND NOT is_deleted), 0)::bigint,
		       COALESCE((SELECT SUM(v.size) FROM file_versions v JOIN files f ON f.id = v.file_id
		                 WHERE f.user_id = u.id AND NOT f.is_deleted), 0)::bigint,
		       COALESCE((SELECT SUM(size) FROM files WHERE user_id = u.id AND is_deleted), 0)::bigint +
		       COALESCE((SELECT SUM(v.size) FROM file_versions v JOIN files f ON f.id = v.file_id
		                 WHERE f.user_id = u.id AND f.is_deleted), 0)::bigint,
		       COALESCE((SELECT SUM(size) FROM pending_objects WHERE user_id = u.id), 0)::bigint
		FROM users u WHERE u.id = $1`, userID).
		Scan(&usage.QuotaBytes, &usage.ActiveBytes, &usage.HistoryBytes, &usage.TrashBytes, &usage.PendingBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return usage, model.ErrNotFound
	}
	usage.UsedBytes = usage.ActiveBytes + usage.HistoryBytes + usage.TrashBytes + usage.PendingBytes
	return usage, err
}

func (r *StorageRepository) Usage(ctx context.Context, userID uuid.UUID) (model.StorageUsage, error) {
	return getUsage(ctx, r.pool, userID)
}

func (r *StorageRepository) TotalUsage(ctx context.Context) (int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT
		    COALESCE((SELECT SUM(size) FROM files), 0) +
		    COALESCE((SELECT SUM(v.size) FROM file_versions v), 0) +
		    COALESCE((SELECT SUM(size) FROM pending_objects), 0)
	`).Scan(&total)
	return total, err
}

func (r *StorageRepository) SetQuota(ctx context.Context, userID uuid.UUID, bytes *int64) (model.StorageUsage, error) {
	var usage model.StorageUsage
	err := withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET storage_quota_bytes = $2 WHERE id = $1`, userID, bytes); err != nil {
			return err
		}
		var err error
		usage, err = getUsage(ctx, tx, userID)
		return err
	})
	return usage, err
}

func (r *StorageRepository) Reserve(ctx context.Context, userID uuid.UUID, key string, size int64, upTo bool) (int64, error) {
	return r.reserve(ctx, userID, nil, key, size, upTo)
}

func (r *StorageRepository) ReserveForSpace(ctx context.Context, userID, spaceID uuid.UUID, key string, size int64, upTo bool) (int64, error) {
	return r.reserve(ctx, userID, &spaceID, key, size, upTo)
}

func (r *StorageRepository) reserve(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID, key string, size int64, upTo bool) (int64, error) {
	err := withUserWrite(ctx, r.pool, userID, func(tx pgx.Tx) error {
		usage, err := getUsage(ctx, tx, userID)
		if err != nil {
			return err
		}
		if usage.QuotaBytes != nil {
			available := *usage.QuotaBytes - usage.UsedBytes
			if available < 0 || (!upTo && size > available) {
				return model.ErrQuotaExceeded
			}
			size = min(size, available)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO pending_objects (object_key, user_id, space_id, size, cleanup_after)
			VALUES ($1, $2, $3, $4, NOW() + INTERVAL '1 hour')`, key, userID, spaceID, size)
		return err
	})
	return size, err
}

// consumeReservation moves reserved bytes into file metadata in the same
// transaction. If a stale reservation has already been reclaimed, do not
// publish a file that might no longer have an object.
func consumeReservation(ctx context.Context, tx pgx.Tx, userID uuid.UUID, key string, size int64) error {
	tag, err := tx.Exec(ctx, `
		DELETE FROM pending_objects WHERE object_key = $1 AND user_id = $2
		AND size >= $3 AND cleanup_after > clock_timestamp()`, key, userID, size)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrConflict
	}
	return nil
}

func (r *StorageRepository) ReleaseUpload(ctx context.Context, key string, attempted bool) (bool, error) {
	var tag pgconn.CommandTag
	var err error
	if attempted {
		tag, err = r.pool.Exec(ctx, `UPDATE pending_objects SET cleanup_after = NOW() WHERE object_key = $1`, key)
	} else {
		tag, err = r.pool.Exec(ctx, `DELETE FROM pending_objects WHERE object_key = $1`, key)
	}
	return tag.RowsAffected() != 0, err
}

func (r *StorageRepository) QueueObject(ctx context.Context, key string, userID uuid.UUID, size int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO pending_objects (object_key, user_id, size, cleanup_after)
		VALUES ($1, $2, $3, NOW())`, key, userID, size)
	return err
}

func (r *StorageRepository) DueObjects(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT object_key FROM pending_objects WHERE cleanup_after <= NOW()
		ORDER BY cleanup_after, object_key LIMIT $1`, limit)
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

func (r *StorageRepository) DeleteDueObject(ctx context.Context, key string, remove func(context.Context, string) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var storedKey string
	err = tx.QueryRow(ctx, `
		SELECT object_key FROM pending_objects WHERE object_key = $1 AND cleanup_after <= NOW()
		FOR UPDATE`, key).Scan(&storedKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	removeErr := remove(ctx, storedKey)
	if removeErr != nil {
		_, err := tx.Exec(ctx, `UPDATE pending_objects SET cleanup_after = NOW() + INTERVAL '1 minute' WHERE object_key = $1`, key)
		if err != nil {
			return errors.Join(removeErr, err)
		}
		return errors.Join(removeErr, tx.Commit(ctx))
	}

	if _, err := tx.Exec(ctx, `DELETE FROM pending_objects WHERE object_key = $1`, key); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func withUserWrite(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, write func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
