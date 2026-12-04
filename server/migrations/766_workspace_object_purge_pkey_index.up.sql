-- The migrator skips this statement when workspace_object_purge already has a
-- primary key. That is the inline key from the first published 763: the
-- filename is already recorded, so the edited 763 does not run again, and a
-- second unique index is not needed. CREATE INDEX CONCURRENTLY cannot sit
-- behind that check inside this file.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS workspace_object_purge_pkey_idx ON workspace_object_purge (workspace_id);
