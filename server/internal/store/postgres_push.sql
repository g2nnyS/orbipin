-- A single installation can sign into another account without a successful
-- sign-out. APNs routes identify that installation, NOT an Apple account.
-- Compare entire tokens. A transfer changes push delivery only, never login.
-- No account lookup or cross-workspace write is exposed to a request.
CREATE POLICY claimed_device ON devices FOR SELECT USING (
    pg_trigger_depth()=1 AND nullif(current_setting('orbipin.claim',true),'') IN (
        lower(app_push_token),lower(widget_push_token),lower(live_activity_start_token))
);
CREATE POLICY claimed_activity ON live_activities FOR SELECT USING (
    pg_trigger_depth()=1 AND nullif(current_setting('orbipin.claim',true),'')=lower(push_token)
);

CREATE FUNCTION orbipin_claim_push_route() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
DECLARE
    original text := current_setting('orbipin.workspace');
    channel text := TG_ARGV[0];
    claim text := lower(to_jsonb(NEW)->>channel);
    prior record;
BEGIN
    IF claim IS NULL OR claim='' OR pg_trigger_depth()<>1 THEN RETURN NEW; END IF;
    -- Serialize competing registrations. The following query only returns
    -- owners of this exact route, including registrations by older app builds.
    PERFORM pg_advisory_xact_lock(hashtextextended(channel||claim, 0));
    PERFORM set_config('orbipin.claim',claim,true);
    FOR prior IN EXECUTE format(
        'SELECT workspace_id,id FROM %I WHERE lower(%I)=$1 AND (workspace_id,id)<>($2,$3)',
        TG_TABLE_NAME,channel) USING claim,original,NEW.id
    LOOP
        -- Restore the normal tenant write policy for each previous owner.
        -- Recheck ownership after locking to avoid erasing a newer route.
        PERFORM set_config('orbipin.workspace',prior.workspace_id,true);
        IF TG_TABLE_NAME='devices' THEN
            EXECUTE format(
                'UPDATE devices SET app_push_token='''', widget_push_token='''', live_activity_start_token=''''
                 WHERE workspace_id=$1 AND id=$2 AND lower(%I)=$3 RETURNING id',channel)
                INTO prior.id USING prior.workspace_id,prior.id,claim;
            IF prior.id IS NOT NULL THEN
                UPDATE live_activities SET push_token='',ended_at=NEW.push_updated_at
                    WHERE workspace_id=prior.workspace_id AND device_id=prior.id AND ended_at IS NULL;
                DELETE FROM delivery_queue WHERE workspace_id=prior.workspace_id AND device_id=prior.id;
            END IF;
        ELSE
            UPDATE live_activities SET push_token='',ended_at=NEW.updated_at
                WHERE workspace_id=prior.workspace_id AND id=prior.id AND lower(push_token)=claim;
        END IF;
    END LOOP;
    PERFORM set_config('orbipin.workspace',original,true);
    PERFORM set_config('orbipin.claim','',true);
    RETURN NEW;
END $$;

CREATE TRIGGER claim_app BEFORE UPDATE OF app_push_token ON devices
    FOR EACH ROW WHEN (NEW.app_push_token!='') EXECUTE FUNCTION orbipin_claim_push_route('app_push_token');
CREATE TRIGGER claim_widget BEFORE UPDATE OF widget_push_token ON devices
    FOR EACH ROW WHEN (NEW.widget_push_token!='') EXECUTE FUNCTION orbipin_claim_push_route('widget_push_token');
CREATE TRIGGER claim_start BEFORE UPDATE OF live_activity_start_token ON devices
    FOR EACH ROW WHEN (NEW.live_activity_start_token!='') EXECUTE FUNCTION orbipin_claim_push_route('live_activity_start_token');
CREATE TRIGGER claim_activity BEFORE INSERT OR UPDATE OF push_token ON live_activities
    FOR EACH ROW WHEN (NEW.push_token!='') EXECUTE FUNCTION orbipin_claim_push_route('push_token');
