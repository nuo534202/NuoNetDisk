CREATE TABLE team_spaces (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(200) NOT NULL,
    description VARCHAR(1000) NOT NULL DEFAULT '',
    root_folder_id UUID REFERENCES folders(id) ON DELETE SET NULL,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE folders
    ADD COLUMN space_id UUID REFERENCES team_spaces(id) ON DELETE CASCADE,
    ADD COLUMN is_team_root BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN inherit_permissions BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX idx_team_spaces_owner ON team_spaces(owner_user_id, created_at DESC);
CREATE INDEX idx_folders_space ON folders(space_id) WHERE space_id IS NOT NULL AND NOT is_deleted;

CREATE TABLE team_members (
    space_id UUID NOT NULL REFERENCES team_spaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (space_id, user_id)
);

CREATE INDEX idx_team_members_user ON team_members(user_id);

CREATE TABLE team_folder_permissions (
    folder_id UUID NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL CHECK (role IN ('editor', 'viewer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (folder_id, user_id)
);

CREATE INDEX idx_team_folder_permissions_folder ON team_folder_permissions(folder_id);
