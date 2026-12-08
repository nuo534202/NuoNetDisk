ALTER TABLE share_links
    ADD COLUMN password_hash VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN max_downloads INTEGER CHECK (max_downloads IS NULL OR max_downloads > 0),
    ADD COLUMN download_count INTEGER NOT NULL DEFAULT 0 CHECK (download_count >= 0);
