ALTER TABLE users ADD COLUMN storage_quota_bytes BIGINT
    CHECK (storage_quota_bytes BETWEEN 0 AND 9007199254740991);

ALTER TABLE files
    ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1 CHECK (content_version > 0),
    ADD COLUMN content_created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
UPDATE files SET content_created_at = created_at;

CREATE TABLE file_versions (
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    number INTEGER NOT NULL CHECK (number > 0),
    object_key VARCHAR(255) NOT NULL UNIQUE,
    size BIGINT NOT NULL CHECK (size >= 0),
    mime_type VARCHAR(255) NOT NULL,
    sha256_hash VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (file_id, number)
);

-- A row accounts for reserved bytes until an upload commits, or for bytes
-- queued for deletion until object storage confirms removal.
CREATE TABLE pending_objects (
    object_key VARCHAR(255) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    size BIGINT NOT NULL CHECK (size >= 0),
    cleanup_after TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_pending_objects_user ON pending_objects(user_id);
CREATE INDEX idx_pending_objects_cleanup ON pending_objects(cleanup_after, object_key);

CREATE TABLE favorites (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_id UUID REFERENCES files(id) ON DELETE CASCADE,
    folder_id UUID REFERENCES folders(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((file_id IS NULL) <> (folder_id IS NULL)),
    UNIQUE (user_id, file_id),
    UNIQUE (user_id, folder_id)
);
CREATE INDEX idx_favorites_file ON favorites(file_id) WHERE file_id IS NOT NULL;
CREATE INDEX idx_favorites_folder ON favorites(folder_id) WHERE folder_id IS NOT NULL;

CREATE TABLE drive_activity (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id UUID,
    resource_name TEXT,
    via_share BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX idx_drive_activity_user ON drive_activity(user_id, id DESC);
CREATE INDEX idx_drive_activity_recent ON drive_activity(user_id, resource_id, recorded_at DESC)
    WHERE resource_type = 'file' AND NOT via_share
          AND action IN ('upload', 'download', 'preview', 'version_upload', 'version_download', 'version_restore');

INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name, recorded_at)
SELECT user_id, 'upload', 'file', id, name, created_at FROM files ORDER BY created_at, id;

CREATE FUNCTION log_drive_item_change() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    item_type TEXT := CASE WHEN TG_TABLE_NAME = 'files' THEN 'file' ELSE 'folder' END;
    event_name TEXT;
BEGIN
    IF TG_OP = 'INSERT' THEN
        event_name := CASE WHEN item_type = 'file' THEN 'upload' ELSE 'create' END;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name)
        SELECT id, 'purge', item_type, OLD.id, OLD.name FROM users WHERE id = OLD.user_id;
        RETURN OLD;
    ELSIF NEW.is_deleted <> OLD.is_deleted THEN
        event_name := CASE WHEN NEW.is_deleted THEN 'delete' ELSE 'restore' END;
    END IF;

    IF event_name IS NOT NULL THEN
        INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name)
        VALUES (NEW.user_id, event_name, item_type, NEW.id, NEW.name);
    ELSIF TG_OP = 'UPDATE' THEN
        IF NEW.name <> OLD.name THEN
            INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name)
            VALUES (NEW.user_id, 'rename', item_type, NEW.id, NEW.name);
        END IF;
        IF NEW.parent_folder_id IS DISTINCT FROM OLD.parent_folder_id THEN
            INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name)
            VALUES (NEW.user_id, 'move', item_type, NEW.id, NEW.name);
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER file_activity AFTER INSERT OR UPDATE OR DELETE ON files
    FOR EACH ROW EXECUTE FUNCTION log_drive_item_change();
CREATE TRIGGER folder_activity AFTER INSERT OR UPDATE OR DELETE ON folders
    FOR EACH ROW EXECUTE FUNCTION log_drive_item_change();

CREATE FUNCTION log_drive_share_change() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    item_name TEXT;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF OLD.is_revoked OR NOT NEW.is_revoked THEN
            RETURN NEW;
        END IF;
    END IF;

    IF NEW.resource_type = 'file' THEN
        SELECT name INTO item_name FROM files WHERE id = NEW.resource_id AND user_id = NEW.user_id;
    ELSE
        SELECT name INTO item_name FROM folders WHERE id = NEW.resource_id AND user_id = NEW.user_id;
    END IF;
    INSERT INTO drive_activity (user_id, action, resource_type, resource_id, resource_name)
    VALUES (NEW.user_id, CASE WHEN TG_OP = 'INSERT' THEN 'share' ELSE 'revoke' END,
            NEW.resource_type, NEW.resource_id, item_name);
    RETURN NEW;
END;
$$;

CREATE TRIGGER share_activity AFTER INSERT OR UPDATE OF is_revoked ON share_links
    FOR EACH ROW EXECUTE FUNCTION log_drive_share_change();
