-- A downgrade cannot recover historical object metadata. Refuse to discard it
-- or the retry queue while either still references stored bytes.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM file_versions) OR EXISTS (SELECT 1 FROM pending_objects) THEN
        RAISE EXCEPTION 'File history and pending objects must be empty before downgrading';
    END IF;
END;
$$;

DROP TRIGGER share_activity ON share_links;
DROP TRIGGER folder_activity ON folders;
DROP TRIGGER file_activity ON files;
DROP FUNCTION log_drive_share_change();
DROP FUNCTION log_drive_item_change();
DROP TABLE drive_activity;
DROP TABLE favorites;
DROP TABLE pending_objects;
DROP TABLE file_versions;
ALTER TABLE files DROP COLUMN content_created_at, DROP COLUMN content_version;
ALTER TABLE users DROP COLUMN storage_quota_bytes;
