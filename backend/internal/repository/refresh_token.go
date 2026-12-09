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

type RefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) *RefreshTokenRepository {
	return &RefreshTokenRepository{pool: pool}
}

func (r *RefreshTokenRepository) Insert(ctx context.Context, token *model.RefreshToken, passwordHash string) error {
	// Lock the account so new sessions serialize with password changes and
	// account-wide revocation. A concurrent password change invalidates login.
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, session_id, device)
		SELECT $1, id, $3, $4, $5, $6 FROM users
		WHERE id = $2 AND password_hash = $7 FOR NO KEY UPDATE`,
		token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.SessionID, token.Device, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrUnauthenticated
	}
	return nil
}

func (r *RefreshTokenRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.RefreshToken, error) {
	token := &model.RefreshToken{}
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, is_revoked, session_id
		FROM refresh_tokens WHERE id = $1`, id).
		Scan(&token.ID, &token.UserID, &token.TokenHash, &token.ExpiresAt, &token.IsRevoked, &token.SessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrTokenRevoked
	}
	return token, err
}

func (r *RefreshTokenRepository) Rotate(ctx context.Context, oldID uuid.UUID, next *model.RefreshToken) error {
	return withUserWrite(ctx, r.pool, next.UserID, func(tx pgx.Tx) error {
		var sessionID uuid.UUID
		var device string
		var createdAt time.Time
		err := tx.QueryRow(ctx, `
			UPDATE refresh_tokens SET is_revoked = TRUE
			WHERE id = $1 AND user_id = $2 AND NOT is_revoked AND expires_at > NOW()
			RETURNING session_id, device, created_at`, oldID, next.UserID).
			Scan(&sessionID, &device, &createdAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrTokenRevoked
		}
		if err != nil {
			return err
		}

		next.SessionID = sessionID
		next.Device = device
		_, err = tx.Exec(ctx, `
			INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, session_id, device, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			next.ID, next.UserID, next.TokenHash, next.ExpiresAt, sessionID, device, createdAt)
		return err
	})
}

func (r *RefreshTokenRepository) ListSessions(ctx context.Context, userID, currentID uuid.UUID) ([]model.LoginSession, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (session_id)
		       session_id, device, created_at, last_refreshed_at, expires_at, session_id = $2
		FROM refresh_tokens
		WHERE user_id = $1 AND NOT is_revoked AND expires_at > NOW()
		ORDER BY session_id, last_refreshed_at DESC, id DESC`, userID, currentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]model.LoginSession, 0)
	for rows.Next() {
		var session model.LoginSession
		if err := rows.Scan(&session.ID, &session.Device, &session.CreatedAt, &session.LastRefreshedAt, &session.ExpiresAt, &session.IsCurrent); err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (r *RefreshTokenRepository) SessionAccount(ctx context.Context, userID, sessionID uuid.UUID) (string, bool, error) {
	var email string
	var admin bool
	err := r.pool.QueryRow(ctx, `
		SELECT u.email, u.is_admin FROM refresh_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.user_id = $1 AND t.session_id = $2 AND NOT t.is_revoked AND t.expires_at > NOW()`,
		userID, sessionID).Scan(&email, &admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, model.ErrTokenRevoked
	}
	return email, admin, err
}

func (r *RefreshTokenRepository) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens SET is_revoked = TRUE
		WHERE user_id = $1 AND session_id = $2 AND NOT is_revoked AND expires_at > NOW()`, userID, sessionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	if err := revokeSessions(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *RefreshTokenRepository) ChangePassword(ctx context.Context, userID uuid.UUID, oldHash, newHash string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $3, updated_at = NOW() WHERE id = $1 AND password_hash = $2`,
		userID, oldHash, newHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrConflict
	}
	if err := revokeSessions(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func revokeSessions(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE refresh_tokens SET is_revoked = TRUE WHERE user_id = $1 AND NOT is_revoked`, userID)
	return err
}
