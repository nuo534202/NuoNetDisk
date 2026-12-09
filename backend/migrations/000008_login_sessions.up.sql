ALTER TABLE refresh_tokens
    ADD COLUMN session_id UUID NOT NULL DEFAULT uuid_generate_v4(),
    ADD COLUMN device VARCHAR(200) NOT NULL DEFAULT '',
    ADD COLUMN last_refreshed_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

-- Credentials issued before this migration have no stable session identifier.
UPDATE refresh_tokens SET is_revoked = TRUE WHERE NOT is_revoked;
CREATE INDEX idx_refresh_sessions_active ON refresh_tokens(user_id, last_refreshed_at DESC)
    WHERE NOT is_revoked;
CREATE INDEX idx_refresh_sessions_session ON refresh_tokens(session_id);
