DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM team_spaces) THEN
        RAISE EXCEPTION 'Team spaces and folder permission metadata must be empty before downgrading';
    END IF;
END;
$$;

DROP TABLE team_folder_permissions;
DROP TABLE team_members;
ALTER TABLE folders
    DROP COLUMN inherit_permissions,
    DROP COLUMN space_id,
    DROP COLUMN is_team_root;
DROP TABLE team_spaces;
