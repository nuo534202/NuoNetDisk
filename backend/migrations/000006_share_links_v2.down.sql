ALTER TABLE share_links
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS max_downloads,
    DROP COLUMN IF EXISTS download_count;
