-- Initial PostgreSQL 17 schema. All keys that can be supplied, observed or
-- chosen by a tenant are workspace-local, including every foreign key. Only
-- server-generated credentials used for initial routing are globally unique.
CREATE TABLE accounts (
    workspace_id text PRIMARY KEY,
    apple_subject_hash text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE devices (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    name text NOT NULL,
    platform text NOT NULL,
    model text NOT NULL DEFAULT '',
    os_version text NOT NULL DEFAULT '',
    capabilities text NOT NULL DEFAULT '{}',
    app_push_token text NOT NULL DEFAULT '',
    widget_push_token text NOT NULL DEFAULT '',
    live_activity_start_token text NOT NULL DEFAULT '',
    push_updated_at bigint,
    created_at bigint NOT NULL,
    last_seen_at bigint,
    revoked_at bigint,
    is_admin integer NOT NULL DEFAULT 1,
    PRIMARY KEY(workspace_id,id)
);

CREATE TABLE tokens (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    token_hash text NOT NULL UNIQUE,
    device_id text,
    created_at bigint NOT NULL,
    revoked_at bigint,
    last_used_at bigint,
    PRIMARY KEY(workspace_id,id),
    FOREIGN KEY(workspace_id,device_id) REFERENCES devices ON DELETE CASCADE,
    CHECK ((kind='agent' AND device_id IS NULL) OR (kind IN ('manager','device') AND device_id IS NOT NULL))
);
CREATE INDEX tokens_device_kind_idx ON tokens(workspace_id,device_id,kind,revoked_at);

CREATE TABLE programs (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    name text NOT NULL,
    enabled integer NOT NULL DEFAULT 1,
    permissions text NOT NULL DEFAULT '{}',
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id),
    UNIQUE(workspace_id,name)
);

CREATE TABLE program_versions (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    program_id text NOT NULL,
    version integer NOT NULL,
    source text NOT NULL,
    permissions text NOT NULL,
    created_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id),
    UNIQUE(workspace_id,program_id,version),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE CASCADE
);

CREATE TABLE triggers (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    program_id text NOT NULL,
    kind text NOT NULL,
    config json NOT NULL DEFAULT '{}',
    enabled integer NOT NULL DEFAULT 1,
    webhook_key text UNIQUE,
    next_run_at bigint,
    created_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE CASCADE
);
CREATE INDEX triggers_due_idx ON triggers(next_run_at,workspace_id) WHERE enabled=1 AND next_run_at IS NOT NULL;
CREATE INDEX triggers_program_idx ON triggers(workspace_id,program_id);

CREATE TABLE jobs (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    rowid bigint GENERATED ALWAYS AS IDENTITY,
    program_id text NOT NULL,
    trigger_id text,
    kind text NOT NULL,
    payload text NOT NULL DEFAULT '{}',
    idempotency_key text NOT NULL,
    run_at bigint NOT NULL,
    expires_at bigint,
    status text NOT NULL DEFAULT 'pending',
    attempts integer NOT NULL DEFAULT 0,
    max_attempts integer NOT NULL DEFAULT 3,
    lease_until bigint,
    last_error text NOT NULL DEFAULT '',
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id),
    UNIQUE(workspace_id,idempotency_key),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE CASCADE
);
-- Claiming uses rowid to preserve dispatch order while late receipts use id.
-- Both paths must stay indexed after the history of completed jobs grows.
CREATE UNIQUE INDEX jobs_order_idx ON jobs(rowid);
CREATE INDEX jobs_lookup_idx ON jobs(id,workspace_id);
CREATE INDEX jobs_due_idx ON jobs(run_at,workspace_id) WHERE status='pending';
CREATE INDEX jobs_leases_idx ON jobs(lease_until,workspace_id) WHERE status='running';
CREATE INDEX jobs_program_status_idx ON jobs(workspace_id,program_id,status,run_at);

CREATE TABLE job_external_writes (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    job_id text NOT NULL,
    PRIMARY KEY(workspace_id,job_id),
    FOREIGN KEY(workspace_id,job_id) REFERENCES jobs ON DELETE CASCADE
);

CREATE TABLE program_state (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    program_id text NOT NULL,
    key text NOT NULL,
    value text NOT NULL,
    updated_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,program_id,key),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE CASCADE
);

CREATE TABLE surfaces (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    program_id text,
    key text,
    title text NOT NULL,
    presentations json NOT NULL DEFAULT '["widget"]',
    view text NOT NULL,
    status text NOT NULL DEFAULT 'active',
    version integer NOT NULL DEFAULT 1,
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    ended_at bigint,
    expires_at bigint,
    card_id text NOT NULL,
    card_key text NOT NULL DEFAULT '',
    card_title text NOT NULL DEFAULT '',
    card_symbol text NOT NULL DEFAULT '',
    cycle integer NOT NULL DEFAULT 1,
    PRIMARY KEY(workspace_id,id),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE SET NULL (program_id)
);
CREATE UNIQUE INDEX surfaces_scope_idx ON surfaces(workspace_id,program_id,key) NULLS NOT DISTINCT WHERE key IS NOT NULL;
CREATE INDEX surfaces_card_idx ON surfaces(workspace_id,card_id,status);
CREATE INDEX surfaces_expiry_idx ON surfaces(expires_at,workspace_id) WHERE status='active' AND expires_at IS NOT NULL;

CREATE TABLE card_preferences (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    card_id text NOT NULL,
    paused integer NOT NULL DEFAULT 0,
    removed integer NOT NULL DEFAULT 0,
    locations json NOT NULL DEFAULT '["widget","live_activity","menu_bar"]',
    PRIMARY KEY(workspace_id,card_id)
);

CREATE TABLE events (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    type text NOT NULL,
    level text NOT NULL DEFAULT 'info',
    program_id text,
    surface_id text,
    device_id text,
    message text NOT NULL DEFAULT '',
    data text NOT NULL DEFAULT '{}',
    created_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id)
);
CREATE INDEX events_created_idx ON events(workspace_id,created_at DESC,id DESC);

CREATE TABLE delivery_logs (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    device_id text,
    surface_id text,
    cycle integer NOT NULL DEFAULT 1,
    kind text NOT NULL,
    token_suffix text NOT NULL DEFAULT '',
    status text NOT NULL,
    error text NOT NULL DEFAULT '',
    payload_bytes integer NOT NULL DEFAULT 0,
    created_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,id)
);
CREATE INDEX delivery_cycle_idx ON delivery_logs(workspace_id,device_id,surface_id,cycle,kind,status);

CREATE TABLE live_activities (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    device_id text NOT NULL,
    surface_id text NOT NULL,
    activity_id text NOT NULL,
    push_token text NOT NULL DEFAULT '',
    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,
    ended_at bigint,
    cycle integer NOT NULL DEFAULT 1,
    PRIMARY KEY(workspace_id,id),
    UNIQUE(workspace_id,device_id,activity_id),
    FOREIGN KEY(workspace_id,surface_id) REFERENCES surfaces ON DELETE CASCADE,
    FOREIGN KEY(workspace_id,device_id) REFERENCES devices ON DELETE CASCADE
);
CREATE INDEX live_activities_surface_idx ON live_activities(workspace_id,surface_id,ended_at);

CREATE TABLE delivery_queue (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    surface_id text NOT NULL,
    device_id text NOT NULL,
    channel text NOT NULL,
    attempts integer NOT NULL DEFAULT 0,
    due bigint NOT NULL DEFAULT 0,
    PRIMARY KEY(workspace_id,seq),
    UNIQUE(workspace_id,surface_id,device_id,channel),
    FOREIGN KEY(workspace_id,surface_id) REFERENCES surfaces ON DELETE CASCADE,
    FOREIGN KEY(workspace_id,device_id) REFERENCES devices ON DELETE CASCADE
);
CREATE INDEX delivery_due_idx ON delivery_queue(due,workspace_id);

CREATE TABLE secrets (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    name text NOT NULL,
    value text NOT NULL,
    updated_at bigint NOT NULL,
    PRIMARY KEY(workspace_id,name)
);

CREATE TABLE secret_grants (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    program_id text NOT NULL,
    version_id text NOT NULL,
    name text NOT NULL,
    PRIMARY KEY(workspace_id,program_id,version_id,name),
    FOREIGN KEY(workspace_id,program_id) REFERENCES programs ON DELETE CASCADE,
    FOREIGN KEY(workspace_id,version_id) REFERENCES program_versions ON DELETE CASCADE,
    FOREIGN KEY(workspace_id,name) REFERENCES secrets ON DELETE CASCADE
);

-- Forced RLS protects even queries issued by the table owner. A connection
-- with no transaction-local workspace sees no data and cannot insert rows.
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'devices','tokens','programs','program_versions','triggers','jobs',
        'job_external_writes','program_state','surfaces','card_preferences',
        'events','delivery_logs','live_activities','delivery_queue','secrets','secret_grants'
    ] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant ON %I USING (workspace_id=current_setting(''orbipin.workspace'', true))', t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['programs','triggers','jobs','surfaces','delivery_queue'] LOOP
        EXECUTE format('CREATE POLICY due ON %I FOR SELECT USING (current_setting(''orbipin.scheduling'', true)=''on'')', t);
    END LOOP;
END $$;

CREATE POLICY token_route ON tokens FOR SELECT USING (token_hash=current_setting('orbipin.token_hash',true));
CREATE POLICY hook_route ON triggers FOR SELECT USING (webhook_key=current_setting('orbipin.webhook_key',true));
