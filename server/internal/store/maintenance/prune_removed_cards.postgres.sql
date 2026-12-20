-- Run as the app role after upgrading all writers and dispatchers.
-- Count: psql -X -d orbipin -f prune_removed_cards.postgres.sql
-- Apply: pass -v apply=on -v expected_cards=N -v expected_owned=M from that count.
-- Only removed=1 is eligible. A running program can publish fresh outputs later.
\set ON_ERROR_STOP on
\if :{?apply}
\else
    \set apply off
\endif
\if :apply
    BEGIN READ WRITE;
    SET LOCAL orbipin.expected_cards = :'expected_cards';
    SET LOCAL orbipin.expected_owned = :'expected_owned';
\else
    BEGIN READ ONLY;
\endif
SET LOCAL search_path = pg_catalog, public;
SET LOCAL lock_timeout = '5s';
DO $cleanup$
DECLARE
    applying boolean := NOT current_setting('transaction_read_only')::boolean;
    scope text;
    targets text[] := '{}';
    outputs text[];
    cards bigint := 0;
    owned bigint := 0;
    surface_count bigint := 0;
    active_program_outputs bigint := 0;
    stamp bigint := floor(extract(epoch FROM now()) * 1000);
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = current_user AND (rolsuper OR rolbypassrls)) THEN
        RAISE EXCEPTION 'Run as the application role with row security enforced';
    END IF;

    FOR scope IN SELECT workspace_id FROM accounts ORDER BY workspace_id LOOP
        PERFORM set_config('orbipin.workspace', scope, true);
        IF NOT EXISTS (SELECT FROM card_preferences WHERE workspace_id = scope AND removed = 1) THEN
            CONTINUE;
        END IF;
        IF applying THEN
            -- Hold the app's workspace write lock from the count through the cleanup.
            PERFORM FROM accounts WHERE workspace_id = scope FOR NO KEY UPDATE;
            targets := array_append(targets, scope);
        END IF;
        SELECT cards + count(DISTINCT c.card_id),
               owned + count(DISTINCT c.card_id) FILTER (WHERE s.program_id IS NOT NULL),
               surface_count + count(s.id),
               active_program_outputs + count(s.id) FILTER (WHERE p.enabled = 1)
          INTO cards, owned, surface_count, active_program_outputs
          FROM card_preferences c
          LEFT JOIN surfaces s USING (workspace_id, card_id)
          LEFT JOIN programs p ON p.workspace_id = s.workspace_id AND p.id = s.program_id
         WHERE c.workspace_id = scope AND c.removed = 1;
    END LOOP;
    RAISE NOTICE 'Removed cards: %, program-owned cards: %, surfaces: %, surfaces of enabled programs: %',
        cards, owned, surface_count, active_program_outputs;
    IF NOT applying THEN
        RETURN;
    END IF;
    IF cards <> current_setting('orbipin.expected_cards')::bigint
       OR owned <> current_setting('orbipin.expected_owned')::bigint THEN
        RAISE EXCEPTION 'Scope changed. Check the counts before applying.';
    END IF;

    FOREACH scope IN ARRAY targets LOOP
        PERFORM set_config('orbipin.workspace', scope, true);
        SELECT array_agg(s.id) INTO outputs
          FROM surfaces s JOIN card_preferences c USING (workspace_id, card_id)
         WHERE s.workspace_id = scope AND c.removed = 1 AND s.status <> 'retiring';
        DELETE FROM card_preferences WHERE workspace_id = scope AND removed = 1;
        IF outputs IS NULL THEN
            CONTINUE;
        END IF;

        -- Mirror eraseOutputs and QueueDelivery. Replace old deliveries so stale
        -- acknowledgments cannot swallow the final widget reload or activity end.
        DELETE FROM delivery_queue WHERE workspace_id = scope AND surface_id = ANY(outputs);
        INSERT INTO delivery_queue (workspace_id, surface_id, device_id, channel)
        SELECT scope, s.id, d.id, 'widget'
          FROM surfaces s JOIN devices d USING (workspace_id)
         WHERE s.workspace_id = scope AND s.id = ANY(outputs) AND d.revoked_at IS NULL
           AND d.widget_push_token <> '' AND (
               (s.status = 'active' AND s.presentations::jsonb ? 'widget') OR EXISTS (
                   SELECT FROM delivery_logs l WHERE l.workspace_id = scope
                     AND l.device_id = d.id AND l.surface_id = s.id
                     AND l.kind = 'widget_push' AND l.status = 'sent'
               )
           );
        INSERT INTO delivery_queue (workspace_id, surface_id, device_id, channel)
        SELECT scope, s.id, d.id, 'live'
          FROM surfaces s JOIN devices d USING (workspace_id)
         WHERE s.workspace_id = scope AND s.id = ANY(outputs) AND d.revoked_at IS NULL AND (
               (s.status = 'active' AND s.presentations::jsonb ? 'live_activity'
                   AND d.live_activity_start_token <> '') OR EXISTS (
                   SELECT FROM live_activities a WHERE a.workspace_id = scope
                     AND a.device_id = d.id AND a.surface_id = s.id AND a.ended_at IS NULL
               )
           );
        DELETE FROM events WHERE workspace_id = scope AND surface_id = ANY(outputs);
        DELETE FROM delivery_logs WHERE workspace_id = scope AND surface_id = ANY(outputs);
        DELETE FROM live_activities WHERE workspace_id = scope AND surface_id = ANY(outputs)
                                          AND ended_at IS NOT NULL;
        UPDATE surfaces SET program_id = NULL, key = NULL, card_id = '', card_key = '',
               card_title = '', card_symbol = '', title = '', presentations = '[]',
               view = '{"version":2,"root":{"type":"spacer"}}', status = 'retiring',
               version = version + 1, ended_at = stamp, updated_at = stamp, expires_at = NULL
         WHERE workspace_id = scope AND id = ANY(outputs);
        DELETE FROM surfaces s
         WHERE s.workspace_id = scope AND s.id = ANY(outputs) AND s.status = 'retiring'
           AND NOT EXISTS (SELECT FROM delivery_queue q WHERE q.workspace_id = scope AND q.surface_id = s.id);
    END LOOP;
    RAISE NOTICE 'Erased % removed cards, queued any final invalidations', cards;
END
$cleanup$;
COMMIT;
