package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
)

func (r *StorageRepository) Insights(ctx context.Context, userID uuid.UUID) (*model.StorageInsights, error) {
	usage, err := r.Usage(ctx, userID)
	if err != nil {
		return nil, err
	}
	insights := &model.StorageInsights{
		Usage:           usage,
		Categories:      make([]model.StorageCategoryInsight, 0),
		TopFiles:        make([]model.File, 0),
		TopFolders:      make([]model.FolderStorageInsight, 0),
		DuplicateGroups: make([]model.DuplicateGroupInsight, 0),
	}

	categoryRows, err := r.pool.Query(ctx, `
		SELECT `+categorySQL+` AS category, COUNT(*), COALESCE(SUM(size), 0)::bigint
		FROM files
		WHERE user_id = $1 AND NOT is_deleted
		GROUP BY 1
		ORDER BY 3 DESC, 1`, userID)
	if err != nil {
		return nil, err
	}
	for categoryRows.Next() {
		var item model.StorageCategoryInsight
		if err := categoryRows.Scan(&item.Category, &item.Count, &item.Bytes); err != nil {
			categoryRows.Close()
			return nil, err
		}
		insights.Categories = append(insights.Categories, item)
	}
	if err := categoryRows.Err(); err != nil {
		categoryRows.Close()
		return nil, err
	}
	categoryRows.Close()

	topFileRows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, object_key, size, mime_type, sha256_hash,
		       parent_folder_id, is_deleted, deleted_at, version, created_at, updated_at
		FROM files
		WHERE user_id = $1 AND NOT is_deleted
		ORDER BY size DESC, name, id
		LIMIT 10`, userID)
	if err != nil {
		return nil, err
	}
	for topFileRows.Next() {
		file, err := scanFile(topFileRows)
		if err != nil {
			topFileRows.Close()
			return nil, err
		}
		insights.TopFiles = append(insights.TopFiles, *file)
	}
	if err := topFileRows.Err(); err != nil {
		topFileRows.Close()
		return nil, err
	}
	topFileRows.Close()

	topFolderRows, err := r.pool.Query(ctx, `
		WITH RECURSIVE descendants(ancestor_id, folder_id, depth) AS (
			SELECT id, id, 0 FROM folders WHERE user_id = $1 AND NOT is_deleted
			UNION ALL
			SELECT d.ancestor_id, f.id, d.depth + 1
			FROM folders f JOIN descendants d ON f.parent_folder_id = d.folder_id
			WHERE f.user_id = $1 AND NOT f.is_deleted AND d.depth < 64
		)
		SELECT d.ancestor_id, f.name, COALESCE(SUM(files.size), 0)::bigint AS bytes
		FROM descendants d
		JOIN folders f ON f.id = d.ancestor_id
		LEFT JOIN files ON files.parent_folder_id = d.folder_id
			AND files.user_id = $1 AND NOT files.is_deleted
		GROUP BY d.ancestor_id, f.name
		HAVING COALESCE(SUM(files.size), 0) > 0
		ORDER BY bytes DESC, f.name
		LIMIT 10`, userID)
	if err != nil {
		return nil, err
	}
	folderIDs := make([]uuid.UUID, 0)
	for topFolderRows.Next() {
		var id uuid.UUID
		var name string
		var bytes int64
		if err := topFolderRows.Scan(&id, &name, &bytes); err != nil {
			topFolderRows.Close()
			return nil, err
		}
		folderIDs = append(folderIDs, id)
		insights.TopFolders = append(insights.TopFolders, model.FolderStorageInsight{
			ID: id.String(), Name: name, Bytes: bytes,
		})
	}
	if err := topFolderRows.Err(); err != nil {
		topFolderRows.Close()
		return nil, err
	}
	topFolderRows.Close()

	paths, err := r.folderPaths(ctx, userID, folderIDs)
	if err != nil {
		return nil, err
	}
	for i := range insights.TopFolders {
		id := uuid.MustParse(insights.TopFolders[i].ID)
		if path := paths[id]; path != "" {
			insights.TopFolders[i].Path = path
		} else {
			insights.TopFolders[i].Path = insights.TopFolders[i].Name
		}
	}

	groupRows, err := r.pool.Query(ctx, `
		SELECT sha256_hash, COUNT(*)::int, MIN(size)::bigint,
		       (COUNT(*) - 1) * MIN(size)::bigint AS reclaimable
		FROM files
		WHERE user_id = $1 AND NOT is_deleted
		GROUP BY sha256_hash
		HAVING COUNT(*) > 1
		ORDER BY reclaimable DESC, sha256_hash
		LIMIT 20`, userID)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, 0)
	groups := make([]model.DuplicateGroupInsight, 0)
	for groupRows.Next() {
		group := model.DuplicateGroupInsight{Files: make([]model.DuplicateFileInsight, 0)}
		if err := groupRows.Scan(&group.SHA256Hash, &group.FileCount, &group.BytesPerFile, &group.ReclaimableBytes); err != nil {
			groupRows.Close()
			return nil, err
		}
		hashes = append(hashes, group.SHA256Hash)
		groups = append(groups, group)
	}
	if err := groupRows.Err(); err != nil {
		groupRows.Close()
		return nil, err
	}
	groupRows.Close()

	if len(hashes) > 0 {
		duplicateRows, err := r.pool.Query(ctx, `
			SELECT id, name, size, parent_folder_id, updated_at, sha256_hash
			FROM files
			WHERE user_id = $1 AND NOT is_deleted AND sha256_hash = ANY($2::text[])
			ORDER BY sha256_hash, name, id`, userID, hashes)
		if err != nil {
			return nil, err
		}
		duplicateParentIDs := make([]uuid.UUID, 0)
		seenParents := make(map[uuid.UUID]bool)
		type duplicateRow struct {
			id         uuid.UUID
			name       string
			size       int64
			parentID   *uuid.UUID
			updatedAt  time.Time
			sha256Hash string
		}
		duplicateFiles := make([]duplicateRow, 0)
		for duplicateRows.Next() {
			row := duplicateRow{}
			if err := duplicateRows.Scan(&row.id, &row.name, &row.size, &row.parentID, &row.updatedAt, &row.sha256Hash); err != nil {
				duplicateRows.Close()
				return nil, err
			}
			duplicateFiles = append(duplicateFiles, row)
			if row.parentID != nil && !seenParents[*row.parentID] {
				seenParents[*row.parentID] = true
				duplicateParentIDs = append(duplicateParentIDs, *row.parentID)
			}
		}
		if err := duplicateRows.Err(); err != nil {
			duplicateRows.Close()
			return nil, err
		}
		duplicateRows.Close()

		duplicatePaths, err := r.folderPaths(ctx, userID, duplicateParentIDs)
		if err != nil {
			return nil, err
		}
		groupIndex := make(map[string]int, len(groups))
		for i, group := range groups {
			groupIndex[group.SHA256Hash] = i
		}
		for _, row := range duplicateFiles {
			path := "Root"
			if row.parentID != nil && duplicatePaths[*row.parentID] != "" {
				path = duplicatePaths[*row.parentID]
			}
			index := groupIndex[row.sha256Hash]
			groups[index].Files = append(groups[index].Files, model.DuplicateFileInsight{
				ID: row.id.String(), Name: row.name, Path: path, Size: row.size, UpdatedAt: row.updatedAt.Format(time.RFC3339),
			})
		}
		insights.DuplicateGroups = groups
	}

	return insights, nil
}

func (r *StorageRepository) folderPaths(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string)
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE chains AS (
			SELECT id AS origin, name::text AS path, parent_folder_id, 0 AS depth
			FROM folders WHERE id = ANY($2) AND user_id = $1 AND NOT is_deleted
			UNION ALL
			SELECT c.origin, f.name || '/' || c.path, f.parent_folder_id, c.depth + 1
			FROM folders f JOIN chains c ON f.id = c.parent_folder_id
			WHERE f.user_id = $1 AND NOT f.is_deleted AND c.depth < 256
		)
		SELECT origin, path FROM chains WHERE parent_folder_id IS NULL`, userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		result[id] = path
	}
	return result, rows.Err()
}
