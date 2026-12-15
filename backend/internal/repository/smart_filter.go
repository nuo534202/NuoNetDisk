package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

type SmartFilterRepository struct {
	pool *pgxpool.Pool
}

func NewSmartFilterRepository(pool *pgxpool.Pool) *SmartFilterRepository {
	return &SmartFilterRepository{pool: pool}
}

const smartFilterColumns = `
	id, user_id, name, q, item_type, category, size_min, size_max,
	updated_within_days, sort, order_direction, tag_id, created_at, updated_at`

func scanSmartFilter(row pgx.Row) (*model.SmartFilter, error) {
	filter := &model.SmartFilter{}
	err := row.Scan(&filter.ID, &filter.UserID, &filter.Name, &filter.Query, &filter.Type, &filter.Category,
		&filter.SizeMin, &filter.SizeMax, &filter.UpdatedWithinDays, &filter.Sort, &filter.Order,
		&filter.TagID, &filter.CreatedAt, &filter.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return filter, err
}

func (r *SmartFilterRepository) List(ctx context.Context, userID uuid.UUID) ([]*model.SmartFilter, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+smartFilterColumns+` FROM smart_filters
		WHERE user_id = $1 ORDER BY lower(name), id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	filters := make([]*model.SmartFilter, 0)
	for rows.Next() {
		filter, err := scanSmartFilter(rows)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
	return filters, rows.Err()
}

func (r *SmartFilterRepository) Create(ctx context.Context, filter *model.SmartFilter) error {
	created, err := scanSmartFilter(r.pool.QueryRow(ctx, `
		INSERT INTO smart_filters (
			user_id, name, q, item_type, category, size_min, size_max,
			updated_within_days, sort, order_direction, tag_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+smartFilterColumns,
		filter.UserID, filter.Name, filter.Query, filter.Type, filter.Category,
		filter.SizeMin, filter.SizeMax, filter.UpdatedWithinDays, filter.Sort, filter.Order, filter.TagID))
	if err != nil {
		return err
	}
	*filter = *created
	return nil
}

func (r *SmartFilterRepository) Update(ctx context.Context, filter *model.SmartFilter) error {
	updated, err := scanSmartFilter(r.pool.QueryRow(ctx, `
		UPDATE smart_filters SET
			name = $3, q = $4, item_type = $5, category = $6, size_min = $7, size_max = $8,
			updated_within_days = $9, sort = $10, order_direction = $11, tag_id = $12, updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING `+smartFilterColumns,
		filter.ID, filter.UserID, filter.Name, filter.Query, filter.Type, filter.Category,
		filter.SizeMin, filter.SizeMax, filter.UpdatedWithinDays, filter.Sort, filter.Order, filter.TagID))
	if err != nil {
		return err
	}
	*filter = *updated
	return nil
}

func (r *SmartFilterRepository) Delete(ctx context.Context, userID, filterID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM smart_filters WHERE id = $1 AND user_id = $2`, filterID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}
