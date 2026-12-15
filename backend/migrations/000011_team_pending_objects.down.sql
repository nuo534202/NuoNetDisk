-- Pending objects remain user-owned after downgrade; only their optional team
-- association is removed. No object bytes or cleanup state are discarded.
ALTER TABLE pending_objects DROP COLUMN space_id;
