-- Durable probe ownership; no account is re-enabled by this migration.
ALTER TABLE account_health_states
    ADD COLUMN IF NOT EXISTS probe_token TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS probe_lease_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS probe_config_hash TEXT NOT NULL DEFAULT '';

-- Scheduling writes (including explicitly writing false again) revoke probe
-- ownership atomically. Probe policy writes restore their own state later in
-- the same transaction. This covers admin edits, bulk edits and hard errors.
CREATE OR REPLACE FUNCTION reset_account_probe_policy() RETURNS trigger AS $$
BEGIN
    UPDATE account_health_states SET consecutive_failures=0, status='healthy',
        probe_token='', probe_lease_until=NULL, probe_config_hash='', next_probe_at=NULL
    WHERE account_id=NEW.id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER account_probe_scheduling_reset AFTER UPDATE OF schedulable, status ON accounts
FOR EACH ROW EXECUTE FUNCTION reset_account_probe_policy();

CREATE TRIGGER account_probe_config_reset AFTER UPDATE OF credentials, proxy_id,
    health_probe_model, health_probe_enabled, health_probe_interval_minutes ON accounts
FOR EACH ROW WHEN (OLD.credentials IS DISTINCT FROM NEW.credentials
    OR OLD.proxy_id IS DISTINCT FROM NEW.proxy_id
    OR OLD.health_probe_model IS DISTINCT FROM NEW.health_probe_model
    OR OLD.health_probe_enabled IS DISTINCT FROM NEW.health_probe_enabled
    OR OLD.health_probe_interval_minutes IS DISTINCT FROM NEW.health_probe_interval_minutes)
EXECUTE FUNCTION reset_account_probe_policy();
