ALTER TABLE pending_objects
    ADD COLUMN space_id UUID REFERENCES team_spaces(id) ON DELETE CASCADE;

CREATE INDEX idx_pending_objects_space
    ON pending_objects(space_id, cleanup_after, object_key)
    WHERE space_id IS NOT NULL;
