package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SearchParams struct {
	UserID        uuid.UUID
	FolderIDs     []uuid.UUID
	TagID         *uuid.UUID
	Query         string
	ItemType      string
	Category      string
	SizeMin       *int64
	SizeMax       *int64
	UpdatedAfter  *time.Time
	UpdatedBefore *time.Time
	Sort          string
	Order         string
	Offset        int
	Limit         int
}

type SearchRow struct {
	ItemType       string
	ID             uuid.UUID
	Name           string
	Size           *int64
	MimeType       *string
	ParentFolderID *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type SearchRepository struct {
	pool *pgxpool.Pool
}

func NewSearchRepository(pool *pgxpool.Pool) *SearchRepository {
	return &SearchRepository{pool: pool}
}

// EscapeLikePattern escapes LIKE wildcards so user input is matched literally.
func EscapeLikePattern(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	value = strings.ReplaceAll(value, "_", `\_`)
	return value
}

const categorySQL = `CASE
	WHEN mime_type LIKE 'image/%' THEN 'image'
	WHEN mime_type LIKE 'video/%' THEN 'video'
	WHEN mime_type LIKE 'audio/%' THEN 'audio'
	WHEN mime_type = 'application/pdf'
		OR mime_type LIKE 'text/%'
		OR mime_type LIKE 'application/msword%'
		OR mime_type LIKE 'application/vnd.ms-%'
		OR mime_type LIKE 'application/vnd.openxmlformats%' THEN 'document'
	WHEN mime_type IN ('application/zip', 'application/gzip', 'application/x-tar',
		'application/x-7z-compressed', 'application/x-rar-compressed') THEN 'archive'
	ELSE 'other'
END`

const fileSearchWhere = `user_id = $1 AND is_deleted = FALSE
	AND ($2 = '' OR name ILIKE $3 ESCAPE '\')
	AND ($4 = 'all' OR $4 = 'file')
	AND ($5 = '' OR ` + categorySQL + ` = $5)
	AND ($6::bigint IS NULL OR size >= $6)
	AND ($7::bigint IS NULL OR size <= $7)
	AND ($8::timestamptz IS NULL OR updated_at >= $8)
	AND ($9::timestamptz IS NULL OR updated_at <= $9)`

// Folders have no size or MIME type, so size and category filters exclude them.
const folderSearchWhere = `user_id = $1 AND is_deleted = FALSE
	AND ($2 = '' OR name ILIKE $3 ESCAPE '\')
	AND ($4 = 'all' OR $4 = 'folder')
	AND $5 = ''
	AND $6::bigint IS NULL
	AND $7::bigint IS NULL
	AND ($8::timestamptz IS NULL OR updated_at >= $8)
	AND ($9::timestamptz IS NULL OR updated_at <= $9)`

func (r *SearchRepository) Search(ctx context.Context, params SearchParams) ([]SearchRow, int, error) {
	pattern := "%" + EscapeLikePattern(params.Query) + "%"
	fileWhere := fileSearchWhere + ` AND ($10::uuid IS NULL OR EXISTS (
		SELECT 1 FROM file_tags ft WHERE ft.file_id = files.id AND ft.tag_id = $10
	))`
	folderWhere := folderSearchWhere + ` AND ($10::uuid IS NULL OR EXISTS (
		SELECT 1 FROM folder_tags ft WHERE ft.folder_id = folders.id AND ft.tag_id = $10
	))`

	countQuery := fmt.Sprintf(`
		SELECT COUNT(*) FROM (
			SELECT id FROM files WHERE %s
			UNION ALL
			SELECT id FROM folders WHERE %s
		) items`, fileWhere, folderWhere)
	var total int
	if err := r.pool.QueryRow(ctx, countQuery,
		params.UserID, params.Query, pattern, params.ItemType, params.Category,
		params.SizeMin, params.SizeMax, params.UpdatedAfter, params.UpdatedBefore, params.TagID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	sortExprs := map[string]string{
		"name":       "lower(name)",
		"size":       "size",
		"created_at": "created_at",
		"updated_at": "updated_at",
	}
	sortExpr, ok := sortExprs[params.Sort]
	if !ok {
		sortExpr = sortExprs["name"]
	}
	order := "ASC"
	if strings.EqualFold(params.Order, "desc") {
		order = "DESC"
	}

	orderBy := fmt.Sprintf("%s %s", sortExpr, order)
	if params.Sort == "size" {
		orderBy = fmt.Sprintf("size %s NULLS LAST", order)
	}

	query := fmt.Sprintf(`
		SELECT item_type, id, name, size, mime_type, parent_folder_id, created_at, updated_at
		FROM (
			SELECT 'file' AS item_type, id, name, size, mime_type, parent_folder_id, created_at, updated_at
			FROM files WHERE %s
			UNION ALL
			SELECT 'folder' AS item_type, id, name, NULL::bigint AS size, NULL::varchar AS mime_type,
			       parent_folder_id, created_at, updated_at
			FROM folders WHERE %s
		) items
		ORDER BY %s, id ASC
		OFFSET $11 LIMIT $12`, fileWhere, folderWhere, orderBy)

	rows, err := r.pool.Query(ctx, query,
		params.UserID, params.Query, pattern, params.ItemType, params.Category,
		params.SizeMin, params.SizeMax, params.UpdatedAfter, params.UpdatedBefore, params.TagID,
		params.Offset, params.Limit,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []SearchRow
	for rows.Next() {
		var row SearchRow
		if err := rows.Scan(&row.ItemType, &row.ID, &row.Name, &row.Size, &row.MimeType,
			&row.ParentFolderID, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, 0, err
		}
		result = append(result, row)
	}
	return result, total, rows.Err()
}

func (r *SearchRepository) SearchTeam(ctx context.Context, params SearchParams) ([]SearchRow, int, error) {
	if len(params.FolderIDs) == 0 {
		return []SearchRow{}, 0, nil
	}
	pattern := "%" + EscapeLikePattern(params.Query) + "%"
	fileWhere := fileSearchWhere + ` AND parent_folder_id = ANY($10::uuid[])
		AND ($11::uuid IS NULL OR EXISTS (
			SELECT 1 FROM file_tags ft WHERE ft.file_id = files.id AND ft.tag_id = $11
		))`
	folderWhere := folderSearchWhere + ` AND id = ANY($10::uuid[])
		AND ($11::uuid IS NULL OR EXISTS (
			SELECT 1 FROM folder_tags ft WHERE ft.folder_id = folders.id AND ft.tag_id = $11
		))`

	countQuery := fmt.Sprintf(`
		SELECT COUNT(*) FROM (
			SELECT id FROM files WHERE %s
			UNION ALL
			SELECT id FROM folders WHERE %s
		) items`, fileWhere, folderWhere)
	var total int
	if err := r.pool.QueryRow(ctx, countQuery,
		params.UserID, params.Query, pattern, params.ItemType, params.Category,
		params.SizeMin, params.SizeMax, params.UpdatedAfter, params.UpdatedBefore, params.FolderIDs, params.TagID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	sortExprs := map[string]string{
		"name":       "lower(name)",
		"size":       "size",
		"created_at": "created_at",
		"updated_at": "updated_at",
	}
	sortExpr, ok := sortExprs[params.Sort]
	if !ok {
		sortExpr = sortExprs["name"]
	}
	order := "ASC"
	if strings.EqualFold(params.Order, "desc") {
		order = "DESC"
	}
	orderBy := fmt.Sprintf("%s %s", sortExpr, order)
	if params.Sort == "size" {
		orderBy = fmt.Sprintf("size %s NULLS LAST", order)
	}

	query := fmt.Sprintf(`
		SELECT item_type, id, name, size, mime_type, parent_folder_id, created_at, updated_at
		FROM (
			SELECT 'file' AS item_type, id, name, size, mime_type, parent_folder_id, created_at, updated_at
			FROM files WHERE %s
			UNION ALL
			SELECT 'folder' AS item_type, id, name, NULL::bigint AS size, NULL::varchar AS mime_type,
			       parent_folder_id, created_at, updated_at
			FROM folders WHERE %s
		) items
		ORDER BY %s, id ASC
		OFFSET $12 LIMIT $13`, fileWhere, folderWhere, orderBy)

	rows, err := r.pool.Query(ctx, query,
		params.UserID, params.Query, pattern, params.ItemType, params.Category,
		params.SizeMin, params.SizeMax, params.UpdatedAfter, params.UpdatedBefore, params.FolderIDs, params.TagID,
		params.Offset, params.Limit,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	result := make([]SearchRow, 0)
	for rows.Next() {
		var row SearchRow
		if err := rows.Scan(&row.ItemType, &row.ID, &row.Name, &row.Size, &row.MimeType,
			&row.ParentFolderID, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, 0, err
		}
		result = append(result, row)
	}
	return result, total, rows.Err()
}
