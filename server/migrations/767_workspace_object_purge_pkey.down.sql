-- Drop only the primary key this file attached. The inline key from the
-- first published 763 has the same constraint name and no promotion comment,
-- so a rollback must leave it in place.
DO $$
DECLARE
  note text;
BEGIN
  SELECT pg_catalog.obj_description(c.oid, 'pg_constraint')
    INTO note
  FROM pg_constraint c
  WHERE c.conrelid = to_regclass('workspace_object_purge')
    AND c.conname = 'workspace_object_purge_pkey';
  IF note IS DISTINCT FROM 'promoted from workspace_object_purge_pkey_idx' THEN
    RAISE NOTICE 'migration report: leaving the existing workspace_object_purge primary key in place';
    RETURN;
  END IF;
  EXECUTE 'ALTER TABLE workspace_object_purge DROP CONSTRAINT workspace_object_purge_pkey';
END $$;
