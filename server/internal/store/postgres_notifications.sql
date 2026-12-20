-- One bounded delivery per app installation. Terminal rows keep hashes and
-- timestamps for the workspace's rolling quota even if a program is deleted.
CREATE TABLE notification_outbox (
    workspace_id text NOT NULL DEFAULT current_setting('orbipin.workspace') REFERENCES accounts ON DELETE CASCADE,
    id text NOT NULL,
    job_id text NOT NULL,
    program_id text,
    version_id text NOT NULL,
    key_hash text NOT NULL,
    created_at bigint NOT NULL,
    device_id text,
    route_hash text NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    attempts integer NOT NULL DEFAULT 0,
    due bigint,
    PRIMARY KEY (workspace_id,id),
    FOREIGN KEY (workspace_id,program_id) REFERENCES programs ON DELETE SET NULL (program_id),
    FOREIGN KEY (workspace_id,device_id) REFERENCES devices ON DELETE SET NULL (device_id)
);
CREATE INDEX notification_due ON notification_outbox(due,workspace_id) WHERE due IS NOT NULL;
CREATE INDEX notification_history ON notification_outbox(workspace_id,created_at);
CREATE INDEX notification_identity ON notification_outbox(workspace_id,program_id,key_hash);
ALTER TABLE notification_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_outbox FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant ON notification_outbox USING (workspace_id=current_setting('orbipin.workspace',true));
CREATE POLICY due ON notification_outbox FOR SELECT USING (current_setting('orbipin.scheduling',true)='on');
