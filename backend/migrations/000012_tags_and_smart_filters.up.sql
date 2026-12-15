CREATE TABLE tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(60) NOT NULL,
    color VARCHAR(20) NOT NULL DEFAULT 'blue',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_tags_user_name ON tags(user_id, lower(name));

CREATE TABLE file_tags (
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (file_id, tag_id)
);
CREATE INDEX idx_file_tags_tag ON file_tags(tag_id);

CREATE TABLE folder_tags (
    folder_id UUID NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (folder_id, tag_id)
);
CREATE INDEX idx_folder_tags_tag ON folder_tags(tag_id);

CREATE TABLE smart_filters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    q VARCHAR(200) NOT NULL DEFAULT '',
    item_type VARCHAR(10) NOT NULL DEFAULT 'all' CHECK (item_type IN ('all', 'file', 'folder')),
    category VARCHAR(20) NOT NULL DEFAULT '',
    size_min BIGINT CHECK (size_min IS NULL OR size_min >= 0),
    size_max BIGINT CHECK (size_max IS NULL OR size_max >= 0),
    updated_within_days INTEGER CHECK (updated_within_days IS NULL OR updated_within_days BETWEEN 1 AND 3650),
    sort VARCHAR(20) NOT NULL DEFAULT 'name' CHECK (sort IN ('name', 'size', 'created_at', 'updated_at')),
    order_direction VARCHAR(4) NOT NULL DEFAULT 'asc' CHECK (order_direction IN ('asc', 'desc')),
    tag_id UUID REFERENCES tags(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_smart_filters_user ON smart_filters(user_id, created_at);
