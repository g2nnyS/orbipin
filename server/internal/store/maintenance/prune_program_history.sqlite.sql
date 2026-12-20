-- Offline only, after upgrading. Use a fresh sqlite3 CLI session.
-- Count:  sqlite3 orbipin.db < prune_program_history.sqlite.sql
-- Delete: sqlite3 -cmd '.parameter set @apply 1' orbipin.db < prune_program_history.sqlite.sql
-- Superseded grants cascade. The current script ID and its grants stay intact.
.bail on
PRAGMA foreign_keys = ON;
BEGIN;
CREATE TEMP VIEW superseded_scripts AS
    SELECT prior.id FROM program_versions prior
    WHERE EXISTS (
        SELECT 1 FROM program_versions newer
        WHERE newer.program_id = prior.program_id AND newer.version > prior.version
    );
SELECT count(*) || ' superseded scripts found' FROM superseded_scripts;
DELETE FROM program_versions WHERE @apply = 1 AND id IN (SELECT id FROM superseded_scripts);
SELECT changes() || ' scripts deleted';
DROP VIEW superseded_scripts;
COMMIT;
