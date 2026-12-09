DROP INDEX idx_refresh_sessions_active;
DROP INDEX idx_refresh_sessions_session;
UPDATE refresh_tokens SET is_revoked = TRUE WHERE NOT is_revoked;
ALTER TABLE refresh_tokens DROP COLUMN last_refreshed_at, DROP COLUMN device, DROP COLUMN session_id;
