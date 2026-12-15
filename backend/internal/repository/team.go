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

type TeamRepository struct {
	pool *pgxpool.Pool
}

func NewTeamRepository(pool *pgxpool.Pool) *TeamRepository {
	return &TeamRepository{pool: pool}
}

const teamSpaceColumns = `
	s.id, s.owner_user_id, s.name, s.description, s.root_folder_id,
	s.is_deleted, s.created_at, s.updated_at`

func scanTeamSpace(row pgx.Row, role *model.TeamRole) (*model.TeamSpace, error) {
	space := &model.TeamSpace{}
	dest := []any{
		&space.ID, &space.OwnerUserID, &space.Name, &space.Description, &space.RootFolderID,
		&space.IsDeleted, &space.CreatedAt, &space.UpdatedAt,
	}
	if role != nil {
		dest = append(dest, role)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return space, nil
}

func (r *TeamRepository) CreateSpace(ctx context.Context, owner uuid.UUID, name, description string) (*model.TeamSpace, error) {
	space := &model.TeamSpace{}
	err := withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO team_spaces (owner_user_id, name, description)
			VALUES ($1, $2, $3)
			RETURNING id, owner_user_id, name, description, root_folder_id,
			          is_deleted, created_at, updated_at`, owner, name, description).
			Scan(&space.ID, &space.OwnerUserID, &space.Name, &space.Description, &space.RootFolderID,
				&space.IsDeleted, &space.CreatedAt, &space.UpdatedAt); err != nil {
			return writeConflict(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO team_members (space_id, user_id, role)
			VALUES ($1, $2, 'owner')`, space.ID, owner); err != nil {
			return writeConflict(err)
		}

		rootName := "Team: " + name
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM folders
				WHERE user_id = $1 AND parent_folder_id IS NULL AND name = $2 AND NOT is_deleted
			)`, owner, rootName).Scan(&exists); err != nil {
			return err
		}
		if exists {
			rootName = fmt.Sprintf("%s (%s)", rootName, space.ID.String()[:8])
		}

		var rootID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO folders (user_id, name, parent_folder_id, space_id, is_team_root, inherit_permissions)
			VALUES ($1, $2, NULL, $3, TRUE, TRUE)
			RETURNING id`, owner, rootName, space.ID).Scan(&rootID); err != nil {
			return writeConflict(err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE team_spaces SET root_folder_id = $2, updated_at = NOW()
			WHERE id = $1`, space.ID, rootID); err != nil {
			return err
		}
		space.RootFolderID = &rootID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return space, nil
}

func (r *TeamRepository) ListSpaces(ctx context.Context, userID uuid.UUID, offset, limit int) ([]model.TeamSpace, []model.TeamRole, int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM team_spaces s
		JOIN team_members m ON m.space_id = s.id AND m.user_id = $1
		WHERE NOT s.is_deleted`, userID).Scan(&total)
	if err != nil {
		return nil, nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+teamSpaceColumns+`, m.role
		FROM team_spaces s
		JOIN team_members m ON m.space_id = s.id
		WHERE m.user_id = $1 AND NOT s.is_deleted
		ORDER BY s.created_at DESC, s.id DESC
		OFFSET $2 LIMIT $3`, userID, offset, limit)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()

	spaces := make([]model.TeamSpace, 0)
	roles := make([]model.TeamRole, 0)
	for rows.Next() {
		role := model.TeamRole("")
		space, err := scanTeamSpace(rows, &role)
		if err != nil {
			return nil, nil, 0, err
		}
		spaces = append(spaces, *space)
		roles = append(roles, role)
	}
	return spaces, roles, total, rows.Err()
}

func (r *TeamRepository) GetSpaceForUser(ctx context.Context, spaceID, userID uuid.UUID) (*model.TeamSpace, model.TeamRole, error) {
	space := &model.TeamSpace{}
	role := model.TeamRole("")
	err := r.pool.QueryRow(ctx, `
		SELECT `+teamSpaceColumns+`, m.role
		FROM team_spaces s
		JOIN team_members m ON m.space_id = s.id
		WHERE s.id = $1 AND m.user_id = $2 AND NOT s.is_deleted`, spaceID, userID).
		Scan(&space.ID, &space.OwnerUserID, &space.Name, &space.Description, &space.RootFolderID,
			&space.IsDeleted, &space.CreatedAt, &space.UpdatedAt, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", model.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return space, role, nil
}

func (r *TeamRepository) UpdateSpace(ctx context.Context, spaceID, owner uuid.UUID, name, description *string) (*model.TeamSpace, error) {
	var space *model.TeamSpace
	err := withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE team_spaces
			SET name = COALESCE($2, name), description = COALESCE($3, description), updated_at = NOW()
			WHERE id = $1 AND owner_user_id = $4 AND NOT is_deleted`, spaceID, name, description, owner)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return model.ErrNotFound
		}
		row := tx.QueryRow(ctx, `SELECT `+teamSpaceColumns+` FROM team_spaces s WHERE id = $1`, spaceID)
		space, err = scanTeamSpace(row, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return space, nil
}

func (r *TeamRepository) SoftDeleteSpace(ctx context.Context, spaceID, owner uuid.UUID) error {
	return withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		var rootID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT root_folder_id FROM team_spaces
			WHERE id = $1 AND owner_user_id = $2 AND NOT is_deleted`, spaceID, owner).Scan(&rootID)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			WITH RECURSIVE tree AS (
				SELECT $1::uuid AS id
				UNION
				SELECT f.id FROM folders f JOIN tree t ON f.parent_folder_id = t.id
				WHERE f.user_id = $2 AND NOT f.is_deleted
			), removed AS (
				UPDATE folders SET is_deleted = TRUE, deleted_at = NOW(), updated_at = NOW()
				WHERE id IN (SELECT id FROM tree) RETURNING id
			)
			UPDATE files SET is_deleted = TRUE, deleted_at = NOW(), updated_at = NOW()
			WHERE user_id = $2 AND NOT is_deleted AND parent_folder_id IN (SELECT id FROM removed)`, rootID, owner); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE team_spaces SET is_deleted = TRUE, updated_at = NOW()
			WHERE id = $1 AND owner_user_id = $2 AND NOT is_deleted`, spaceID, owner)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return model.ErrNotFound
		}
		return nil
	})
}

func (r *TeamRepository) ListMembers(ctx context.Context, spaceID uuid.UUID, offset, limit int) ([]model.TeamMember, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM team_members WHERE space_id = $1`, spaceID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT m.user_id, u.email, u.display_name, m.role,
		       (m.user_id = s.owner_user_id), m.created_at, m.updated_at
		FROM team_members m
		JOIN team_spaces s ON s.id = m.space_id
		JOIN users u ON u.id = m.user_id
		WHERE m.space_id = $1
		ORDER BY m.role = 'owner' DESC, u.email
		OFFSET $2 LIMIT $3`, spaceID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	members := make([]model.TeamMember, 0)
	for rows.Next() {
		var member model.TeamMember
		if err := rows.Scan(&member.UserID, &member.Email, &member.DisplayName, &member.Role,
			&member.IsOwner, &member.CreatedAt, &member.UpdatedAt); err != nil {
			return nil, 0, err
		}
		members = append(members, member)
	}
	return members, total, rows.Err()
}

func (r *TeamRepository) AddMember(ctx context.Context, spaceID, owner, userID uuid.UUID, role model.TeamRole) (model.TeamMember, error) {
	member := model.TeamMember{}
	err := withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		var spaceOwner uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT owner_user_id FROM team_spaces
			WHERE id = $1 AND owner_user_id = $2 AND NOT is_deleted`, spaceID, owner).Scan(&spaceOwner)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO team_members (space_id, user_id, role)
			VALUES ($1, $2, $3)
			RETURNING user_id, (SELECT email FROM users WHERE id = $2),
			          (SELECT display_name FROM users WHERE id = $2), role, FALSE, created_at, updated_at`,
			spaceID, userID, role).
			Scan(&member.UserID, &member.Email, &member.DisplayName, &member.Role,
				&member.IsOwner, &member.CreatedAt, &member.UpdatedAt)
		if err != nil {
			return writeConflict(err)
		}
		return nil
	})
	return member, err
}

func (r *TeamRepository) UpdateMember(ctx context.Context, spaceID, owner, userID uuid.UUID, role model.TeamRole) (model.TeamMember, error) {
	member := model.TeamMember{}
	err := withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE team_members SET role = $3, updated_at = NOW()
			WHERE space_id = $1 AND user_id = $2
			  AND user_id <> (SELECT owner_user_id FROM team_spaces WHERE id = $1)
			RETURNING user_id, (SELECT email FROM users WHERE id = $2),
			          (SELECT display_name FROM users WHERE id = $2), role, FALSE, created_at, updated_at`,
			spaceID, userID, role).
			Scan(&member.UserID, &member.Email, &member.DisplayName, &member.Role,
				&member.IsOwner, &member.CreatedAt, &member.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		return err
	})
	return member, err
}

func (r *TeamRepository) RemoveMember(ctx context.Context, spaceID, requester, userID uuid.UUID) error {
	return withUserWrite(ctx, r.pool, requester, func(tx pgx.Tx) error {
		query := `
			DELETE FROM team_members
			WHERE space_id = $1 AND user_id = $2
			  AND user_id <> (SELECT owner_user_id FROM team_spaces WHERE id = $1)`
		args := []any{spaceID, userID}
		if requester != userID {
			query += ` AND $3 = (SELECT owner_user_id FROM team_spaces WHERE id = $1)`
			args = append(args, requester)
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return model.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM team_folder_permissions p
			USING folders f
			WHERE p.folder_id = f.id AND f.space_id = $1 AND p.user_id = $2`,
			spaceID, userID); err != nil {
			return err
		}
		return nil
	})
}

const teamFolderColumns = `
	id, user_id, name, parent_folder_id, space_id, is_team_root, inherit_permissions,
	is_deleted, deleted_at, version, created_at, updated_at`

func scanTeamFolder(row pgx.Row) (*model.Folder, error) {
	folder := &model.Folder{}
	err := row.Scan(&folder.ID, &folder.UserID, &folder.Name, &folder.ParentFolderID, &folder.SpaceID,
		&folder.IsTeamRoot, &folder.InheritPermissions, &folder.IsDeleted, &folder.DeletedAt,
		&folder.Version, &folder.CreatedAt, &folder.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return folder, nil
}

func (r *TeamRepository) GetFolder(ctx context.Context, spaceID, folderID uuid.UUID) (*model.Folder, error) {
	return scanTeamFolder(r.pool.QueryRow(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders
		WHERE id = $1 AND space_id = $2 AND NOT is_deleted`, folderID, spaceID))
}

func (r *TeamRepository) ListFolders(ctx context.Context, spaceID uuid.UUID, parentID *uuid.UUID) ([]*model.Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders
		WHERE space_id = $1 AND parent_folder_id IS NOT DISTINCT FROM $2 AND NOT is_deleted
		ORDER BY name`, spaceID, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	folders := make([]*model.Folder, 0)
	for rows.Next() {
		folder, err := scanTeamFolder(rows)
		if err != nil {
			return nil, err
		}
		folders = append(folders, folder)
	}
	return folders, rows.Err()
}

func (r *TeamRepository) FolderChain(ctx context.Context, spaceID, folderID uuid.UUID) ([]model.TeamFolderNode, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE chain AS (
			SELECT id, name, parent_folder_id, inherit_permissions, 0 AS depth
			FROM folders
			WHERE id = $2 AND space_id = $1 AND NOT is_deleted
			UNION ALL
			SELECT f.id, f.name, f.parent_folder_id, f.inherit_permissions, c.depth + 1
			FROM folders f
			JOIN chain c ON f.id = c.parent_folder_id
			WHERE f.space_id = $1 AND NOT f.is_deleted
		)
		SELECT id, name, parent_folder_id, inherit_permissions
		FROM chain ORDER BY depth`, spaceID, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	nodes := make([]model.TeamFolderNode, 0)
	for rows.Next() {
		node := model.TeamFolderNode{}
		if err := rows.Scan(&node.ID, &node.Name, &node.ParentFolderID, &node.InheritPermissions); err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	if len(nodes) == 0 {
		return nil, model.ErrNotFound
	}
	return nodes, rows.Err()
}

func (r *TeamRepository) FolderPermission(ctx context.Context, folderID, userID uuid.UUID) (model.TeamFolderPermission, error) {
	permission := model.TeamFolderPermission{}
	err := r.pool.QueryRow(ctx, `
		SELECT folder_id, user_id, role, created_at, updated_at
		FROM team_folder_permissions
		WHERE folder_id = $1 AND user_id = $2`, folderID, userID).
		Scan(&permission.FolderID, &permission.UserID, &permission.Role, &permission.CreatedAt, &permission.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return permission, model.ErrNotFound
	}
	return permission, err
}

func (r *TeamRepository) ListFolderPermissions(ctx context.Context, folderID uuid.UUID) ([]model.TeamFolderPermission, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT folder_id, user_id, role, created_at, updated_at
		FROM team_folder_permissions
		WHERE folder_id = $1
		ORDER BY created_at, user_id`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	permissions := make([]model.TeamFolderPermission, 0)
	for rows.Next() {
		permission := model.TeamFolderPermission{}
		if err := rows.Scan(&permission.FolderID, &permission.UserID, &permission.Role,
			&permission.CreatedAt, &permission.UpdatedAt); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	return permissions, rows.Err()
}

func (r *TeamRepository) SetFolderPermissions(ctx context.Context, owner uuid.UUID, folderID uuid.UUID, inherit bool, members []model.TeamFolderPermission) error {
	return withUserWrite(ctx, r.pool, owner, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE folders SET inherit_permissions = $2, version = version + 1, updated_at = NOW()
			WHERE id = $1 AND user_id = $3 AND NOT is_deleted`, folderID, inherit, owner)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return model.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM team_folder_permissions WHERE folder_id = $1`, folderID); err != nil {
			return err
		}
		for _, member := range members {
			if _, err := tx.Exec(ctx, `
				INSERT INTO team_folder_permissions (folder_id, user_id, role)
				VALUES ($1, $2, $3)`, folderID, member.UserID, member.Role); err != nil {
				return writeConflict(err)
			}
		}
		return nil
	})
}

func (r *TeamRepository) ListAllFolders(ctx context.Context, spaceID uuid.UUID) ([]*model.Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders
		WHERE space_id = $1 AND NOT is_deleted
		ORDER BY name`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	folders := make([]*model.Folder, 0)
	for rows.Next() {
		folder, err := scanTeamFolder(rows)
		if err != nil {
			return nil, err
		}
		folders = append(folders, folder)
	}
	return folders, rows.Err()
}

func (r *TeamRepository) ListFolderPermissionsForUser(ctx context.Context, spaceID, userID uuid.UUID) ([]model.TeamFolderPermission, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.folder_id, p.user_id, p.role, p.created_at, p.updated_at
		FROM team_folder_permissions p
		JOIN folders f ON f.id = p.folder_id
		WHERE f.space_id = $1 AND p.user_id = $2
		ORDER BY p.created_at, p.folder_id`, spaceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	permissions := make([]model.TeamFolderPermission, 0)
	for rows.Next() {
		permission := model.TeamFolderPermission{}
		if err := rows.Scan(&permission.FolderID, &permission.UserID, &permission.Role,
			&permission.CreatedAt, &permission.UpdatedAt); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	return permissions, rows.Err()
}

func (r *TeamRepository) Usage(ctx context.Context, spaceID uuid.UUID) (model.StorageUsage, error) {
	usage := model.StorageUsage{}
	err := r.pool.QueryRow(ctx, `
		SELECT
		    COALESCE((SELECT SUM(f.size)
		      FROM files f JOIN folders fo ON fo.id = f.parent_folder_id
		      WHERE fo.space_id = s.id AND f.user_id = s.owner_user_id AND NOT f.is_deleted), 0)::bigint,
		    COALESCE((SELECT SUM(v.size)
		      FROM file_versions v
		      JOIN files f ON f.id = v.file_id
		      JOIN folders fo ON fo.id = f.parent_folder_id
		      WHERE fo.space_id = s.id AND f.user_id = s.owner_user_id AND NOT f.is_deleted), 0)::bigint,
		    COALESCE((SELECT SUM(f.size)
		      FROM files f JOIN folders fo ON fo.id = f.parent_folder_id
		      WHERE fo.space_id = s.id AND f.user_id = s.owner_user_id AND f.is_deleted), 0)::bigint +
		    COALESCE((SELECT SUM(v.size)
		      FROM file_versions v
		      JOIN files f ON f.id = v.file_id
		      JOIN folders fo ON fo.id = f.parent_folder_id
		      WHERE fo.space_id = s.id AND f.user_id = s.owner_user_id AND f.is_deleted), 0)::bigint,
		    COALESCE((SELECT SUM(size) FROM pending_objects WHERE space_id = s.id), 0)::bigint
		FROM team_spaces s WHERE s.id = $1`, spaceID).
		Scan(&usage.ActiveBytes, &usage.HistoryBytes, &usage.TrashBytes, &usage.PendingBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return usage, model.ErrNotFound
	}
	if err != nil {
		return usage, err
	}
	usage.QuotaBytes = nil
	usage.UsedBytes = usage.ActiveBytes + usage.HistoryBytes + usage.TrashBytes + usage.PendingBytes
	return usage, nil
}

func (r *TeamRepository) ListDeletedFolders(ctx context.Context, spaceID uuid.UUID, offset, limit int) ([]*model.Folder, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM folders WHERE space_id = $1 AND is_deleted`, spaceID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders
		WHERE space_id = $1 AND is_deleted
		ORDER BY deleted_at DESC, id DESC
		OFFSET $2 LIMIT $3`, spaceID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	folders := make([]*model.Folder, 0)
	for rows.Next() {
		folder, err := scanTeamFolder(rows)
		if err != nil {
			return nil, 0, err
		}
		folders = append(folders, folder)
	}
	return folders, total, rows.Err()
}

func (r *TeamRepository) GetDeletedFolder(ctx context.Context, spaceID, folderID uuid.UUID) (*model.Folder, error) {
	return scanTeamFolder(r.pool.QueryRow(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders WHERE id = $1 AND space_id = $2 AND is_deleted`, folderID, spaceID))
}

func (r *TeamRepository) ListDeletedFiles(ctx context.Context, spaceID uuid.UUID, offset, limit int) ([]*model.File, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM files f JOIN folders fo ON fo.id = f.parent_folder_id
		WHERE fo.space_id = $1 AND f.user_id = (SELECT owner_user_id FROM team_spaces WHERE id = $1)
		  AND f.is_deleted`, spaceID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT f.id, f.user_id, f.name, f.object_key, f.size, f.mime_type, f.sha256_hash,
		       f.parent_folder_id, f.is_deleted, f.deleted_at, f.version, f.created_at, f.updated_at
		FROM files f JOIN folders fo ON fo.id = f.parent_folder_id
		WHERE fo.space_id = $1 AND f.user_id = (SELECT owner_user_id FROM team_spaces WHERE id = $1)
		  AND f.is_deleted
		ORDER BY f.deleted_at DESC, f.id DESC
		OFFSET $2 LIMIT $3`, spaceID, offset, limit)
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

func (r *TeamRepository) GetDeletedFile(ctx context.Context, spaceID, fileID uuid.UUID) (*model.File, error) {
	return scanFile(r.pool.QueryRow(ctx, `
		SELECT f.id, f.user_id, f.name, f.object_key, f.size, f.mime_type, f.sha256_hash,
		       f.parent_folder_id, f.is_deleted, f.deleted_at, f.version, f.created_at, f.updated_at
		FROM files f JOIN folders fo ON fo.id = f.parent_folder_id
		WHERE f.id = $1 AND fo.space_id = $2
		  AND f.user_id = (SELECT owner_user_id FROM team_spaces WHERE id = $2)
		  AND f.is_deleted`, fileID, spaceID))
}

func (r *TeamRepository) ListAllFoldersIncludingDeleted(ctx context.Context, spaceID uuid.UUID) ([]*model.Folder, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+teamFolderColumns+`
		FROM folders
		WHERE space_id = $1
		ORDER BY name`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	folders := make([]*model.Folder, 0)
	for rows.Next() {
		folder, err := scanTeamFolder(rows)
		if err != nil {
			return nil, err
		}
		folders = append(folders, folder)
	}
	return folders, rows.Err()
}
