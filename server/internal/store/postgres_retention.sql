-- Only terminal jobs participate in retention. Keep the hot queue independent
-- from the size of completed history, including for busy tenants.
CREATE INDEX jobs_retention_idx ON jobs(workspace_id,updated_at)
    WHERE status IN ('done','failed','skipped');
CREATE INDEX jobs_queue_size_idx ON jobs(workspace_id) WHERE status IN ('pending','running');
CREATE INDEX delivery_retention_idx ON delivery_logs(workspace_id,created_at);
CREATE INDEX delivery_last_widget_idx ON delivery_logs(workspace_id,device_id,surface_id,created_at,id)
    WHERE kind='widget_push' AND status='sent';
