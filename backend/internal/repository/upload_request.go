package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type UploadRequestRepository struct {
	pool *pgxpool.Pool
}

func NewUploadRequestRepository(pool *pgxpool.Pool) *UploadRequestRepository {
	return &UploadRequestRepository{pool: pool}
}

const uploadRequestColumns = `
	id, user_id, destination_folder_id, title, description, token, password_hash,
	expires_at, max_uses, use_count, max_file_size, is_revoked, created_at, updated_at`

func scanUploadRequest(row pgx.Row) (*model.UploadRequest, error) {
	request := &model.UploadRequest{}
	err := row.Scan(
		&request.ID, &request.UserID, &request.DestinationFolderID, &request.Title, &request.Description,
		&request.Token, &request.PasswordHash, &request.ExpiresAt, &request.MaxUses, &request.UseCount,
		&request.MaxFileSize, &request.IsRevoked, &request.CreatedAt, &request.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return request, nil
}

func (r *UploadRequestRepository) Create(ctx context.Context, request *model.UploadRequest) error {
	query := `
		INSERT INTO upload_requests (
			user_id, destination_folder_id, title, description, token, password_hash,
			expires_at, max_uses, max_file_size
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING ` + uploadRequestColumns
	created, err := scanUploadRequest(r.pool.QueryRow(ctx, query,
		request.UserID, request.DestinationFolderID, request.Title, request.Description, request.Token,
		request.PasswordHash, request.ExpiresAt, request.MaxUses, request.MaxFileSize,
	))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return err
		}
		return writeConflict(err)
	}
	*request = *created
	return nil
}

func (r *UploadRequestRepository) List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]*model.UploadRequest, int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM upload_requests WHERE user_id = $1`, userID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+uploadRequestColumns+`
		FROM upload_requests
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		OFFSET $2 LIMIT $3`, userID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	requests := make([]*model.UploadRequest, 0)
	for rows.Next() {
		request, err := scanUploadRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		requests = append(requests, request)
	}
	return requests, total, rows.Err()
}

func (r *UploadRequestRepository) Revoke(ctx context.Context, id, userID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE upload_requests SET is_revoked = TRUE, updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND NOT is_revoked`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

// ReserveUse atomically claims one use before an unauthenticated upload reads
// its body. Failed uploads release the claim.
func (r *UploadRequestRepository) ReserveUse(ctx context.Context, token string) (*model.UploadRequest, error) {
	return scanUploadRequest(r.pool.QueryRow(ctx, `
		UPDATE upload_requests
		SET use_count = use_count + 1, updated_at = NOW()
		WHERE token = $1 AND NOT is_revoked
		  AND (expires_at IS NULL OR expires_at > NOW())
		  AND (max_uses IS NULL OR use_count < max_uses)
		  AND (destination_folder_id IS NULL OR EXISTS (
		      SELECT 1 FROM folders f
		      WHERE f.id = upload_requests.destination_folder_id
		        AND f.user_id = upload_requests.user_id AND NOT f.is_deleted
		  ))
		RETURNING `+uploadRequestColumns, token))
}

func (r *UploadRequestRepository) ReleaseUse(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE upload_requests
		SET use_count = GREATEST(use_count - 1, 0), updated_at = NOW()
		WHERE id = $1`, id)
	return err
}

func (r *UploadRequestRepository) GetByID(ctx context.Context, id, userID uuid.UUID) (*model.UploadRequest, error) {
	return scanUploadRequest(r.pool.QueryRow(ctx, `
		SELECT `+uploadRequestColumns+`
		FROM upload_requests WHERE id = $1 AND user_id = $2`, id, userID))
}

func (r *UploadRequestRepository) GetActiveByToken(ctx context.Context, token string) (*model.UploadRequest, error) {
	return scanUploadRequest(r.pool.QueryRow(ctx, `
		SELECT `+uploadRequestColumns+`
		FROM upload_requests
		WHERE token = $1 AND NOT is_revoked
		  AND (expires_at IS NULL OR expires_at > NOW())
		  AND (max_uses IS NULL OR use_count < max_uses)
		  AND (destination_folder_id IS NULL OR EXISTS (
		      SELECT 1 FROM folders f
		      WHERE f.id = upload_requests.destination_folder_id
		        AND f.user_id = upload_requests.user_id AND NOT f.is_deleted
		  ))`, token))
}
