package repository

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type ActivityRepository struct {
	pool *pgxpool.Pool
}

func NewActivityRepository(pool *pgxpool.Pool) *ActivityRepository {
	return &ActivityRepository{pool: pool}
}

type statementExecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func recordActivity(ctx context.Context, db statementExecutor, event model.DriveActivity) error {
	_, err := db.Exec(ctx, `
		INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name, via_share)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)`, event.UserID, event.Action,
		event.ResourceType, event.ResourceID, event.ResourceName, event.ViaShare)
	return err
}

// Record runs after a download or preview has streamed successfully. A failed
// audit write is logged without identifiers or credentials.
func (r *ActivityRepository) Record(ctx context.Context, event model.DriveActivity) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := recordActivity(ctx, r.pool, event); err != nil {
		log.Print("failed to record drive transfer activity")
	}
}

func (r *ActivityRepository) List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.DriveActivity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, action, resource_type, resource_id, COALESCE(resource_name, ''), '', via_share, recorded_at
		FROM drive_activity WHERE user_id = $1 ORDER BY id DESC OFFSET $2 LIMIT $3`, userID, offset, limit)
	return scanActivities(rows, err)
}

func (r *ActivityRepository) ListAdmin(ctx context.Context, offset, limit int) ([]model.DriveActivity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.id::text, a.action, a.resource_type, NULL::uuid, '', u.email, a.via_share, a.recorded_at
		FROM drive_activity a JOIN users u ON a.user_id = u.id
		ORDER BY a.id DESC OFFSET $1 LIMIT $2`, offset, limit)
	return scanActivities(rows, err)
}

func scanActivities(rows pgx.Rows, err error) ([]model.DriveActivity, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]model.DriveActivity, 0)
	for rows.Next() {
		var event model.DriveActivity
		if err := rows.Scan(&event.ID, &event.Action, &event.ResourceType, &event.ResourceID, &event.ResourceName,
			&event.OwnerEmail, &event.ViaShare, &event.RecordedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
