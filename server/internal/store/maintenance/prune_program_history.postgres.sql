-- Run once as the app role after upgrading all writers. No server startup task.
-- Count:  psql -X -d orbipin -f prune_program_history.postgres.sql
-- Delete: psql -X -d orbipin -v apply=on -f prune_program_history.postgres.sql
-- Superseded grants cascade. The current script ID and its grants stay intact.
\set ON_ERROR_STOP on
\if :{?apply}
\else
    \set apply off
\endif
\if :apply
    BEGIN READ WRITE;
\else
    BEGIN READ ONLY;
\endif
SET LOCAL search_path = pg_catalog, public;
SET LOCAL lock_timeout = '5s';
DO $cleanup$
DECLARE
    applying boolean := NOT current_setting('transaction_read_only')::boolean;
    scope text;
    obsolete text[];
    total bigint := 0;
    deleted bigint := 0;
    n bigint;
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = current_user AND (rolsuper OR rolbypassrls)) THEN
        RAISE EXCEPTION 'Run as the application role with row security enforced';
    END IF;

    FOR scope IN SELECT workspace_id FROM accounts ORDER BY workspace_id LOOP
        PERFORM set_config('orbipin.workspace', scope, true);
        SELECT array_agg(prior.id) INTO obsolete
        FROM program_versions prior
        WHERE prior.workspace_id = scope AND EXISTS (
            SELECT FROM program_versions newer
            WHERE newer.workspace_id = prior.workspace_id
              AND newer.program_id = prior.program_id
              AND newer.version > prior.version
        );
        IF obsolete IS NULL THEN
            CONTINUE;
        END IF;
        total := total + cardinality(obsolete);
        IF applying THEN
            -- Take the same lock as a workspace write. New script IDs are never reused.
            PERFORM FROM accounts WHERE workspace_id = scope FOR NO KEY UPDATE;
            DELETE FROM program_versions WHERE workspace_id = scope AND id = ANY(obsolete);
            GET DIAGNOSTICS n = ROW_COUNT;
            deleted := deleted + n;
        END IF;
    END LOOP;
    RAISE NOTICE 'Superseded scripts: % found, % deleted', total, deleted;
END
$cleanup$;
COMMIT;
