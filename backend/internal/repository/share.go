package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type ShareRepository struct {
	pool *pgxpool.Pool
}

func NewShareRepository(pool *pgxpool.Pool) *ShareRepository {
	return &ShareRepository{pool: pool}
}

const shareLinkColumns = `id, user_id, resource_type, resource_id, token, permission,
	password_hash, max_downloads, download_count, expires_at, is_revoked, created_at`

func scanShareLink(row pgx.Row) (*model.ShareLink, error) {
	link := &model.ShareLink{}
	err := row.Scan(&link.ID, &link.UserID, &link.ResourceType, &link.ResourceID,
		&link.Token, &link.Permission, &link.PasswordHash, &link.MaxDownloads,
		&link.DownloadCount, &link.ExpiresAt, &link.IsRevoked, &link.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return link, nil
}

func (r *ShareRepository) Insert(ctx context.Context, link *model.ShareLink) error {
	query := `
		INSERT INTO share_links (user_id, resource_type, resource_id, token, permission,
			password_hash, max_downloads, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, download_count, created_at`
	return r.pool.QueryRow(ctx, query, link.UserID, link.ResourceType, link.ResourceID,
		link.Token, link.Permission, link.PasswordHash, link.MaxDownloads, link.ExpiresAt).
		Scan(&link.ID, &link.DownloadCount, &link.CreatedAt)
}

func (r *ShareRepository) GetByToken(ctx context.Context, token string) (*model.ShareLink, error) {
	query := `SELECT ` + shareLinkColumns + ` FROM share_links WHERE token = $1`
	return scanShareLink(r.pool.QueryRow(ctx, query, token))
}

func (r *ShareRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]*model.ShareLink, error) {
	query := `SELECT ` + shareLinkColumns + `
		FROM share_links WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 200`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var links []*model.ShareLink
	for rows.Next() {
		link, err := scanShareLink(rows)
		if err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

// IncrementDownloadCount atomically counts a download while enforcing the
// share's optional download cap. It returns model.ErrNotFound when the share
// is revoked, expired, or exhausted.
func (r *ShareRepository) IncrementDownloadCount(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE share_links
		SET download_count = download_count + 1
		WHERE id = $1
		  AND is_revoked = FALSE
		  AND (expires_at IS NULL OR expires_at > NOW())
		  AND (max_downloads IS NULL OR download_count < max_downloads)`
	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *ShareRepository) GetByID(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*model.ShareLink, error) {
	query := `SELECT ` + shareLinkColumns + ` FROM share_links WHERE id = $1 AND user_id = $2`
	return scanShareLink(r.pool.QueryRow(ctx, query, id, userID))
}

func (r *ShareRepository) CountActive(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM share_links WHERE is_revoked = false AND (expires_at IS NULL OR expires_at > NOW())").Scan(&count)
	return count, err
}

func (r *ShareRepository) Revoke(ctx context.Context, id uuid.UUID, userID uuid.UUID) error {
	query := `UPDATE share_links SET is_revoked = TRUE WHERE id = $1 AND user_id = $2 AND is_revoked = FALSE`
	tag, err := r.pool.Exec(ctx, query, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}
