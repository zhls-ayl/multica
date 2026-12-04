-- Attach the concurrent unique index as the primary key. ADD CONSTRAINT
-- USING INDEX renames workspace_object_purge_pkey_idx to the constraint name.
--
-- A database that already applied the inline primary key in 763 keeps that
-- key. This file still runs, because its own filename is new. Attaching a
-- second primary key would fail the upgrade. Drop the extra unique index
-- when 766 built one anyway, and leave the existing key in place.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conrelid = to_regclass('workspace_object_purge')
      AND contype = 'p'
  ) THEN
    EXECUTE 'DROP INDEX IF EXISTS workspace_object_purge_pkey_idx';
    RAISE NOTICE 'migration report: workspace_object_purge primary key already exists';
    RETURN;
  END IF;

  EXECUTE 'ALTER TABLE workspace_object_purge ADD CONSTRAINT workspace_object_purge_pkey PRIMARY KEY USING INDEX workspace_object_purge_pkey_idx';
  EXECUTE $comment$COMMENT ON CONSTRAINT workspace_object_purge_pkey ON workspace_object_purge IS 'promoted from workspace_object_purge_pkey_idx'$comment$;
END $$;
