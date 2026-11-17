-- Older runners use next_probe_at for both claims and rescheduling and cannot
-- identify their completion writes. Retain a conservative, bounded legacy lease
-- so a manual/new runner cannot overlap a still-running old request.
ALTER TABLE account_health_states
    ADD COLUMN IF NOT EXISTS probe_legacy_lease_until TIMESTAMPTZ;

UPDATE account_health_states
SET probe_legacy_lease_until = LEAST(next_probe_at, CURRENT_TIMESTAMP + INTERVAL '5 minutes')
WHERE next_probe_at > CURRENT_TIMESTAMP AND probe_token = '';

CREATE FUNCTION bridge_account_probe_legacy_lease() RETURNS trigger AS $$
BEGIN
    IF current_setting('subapi.probe_policy_write', true) = 'on' THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        -- Explicit ownership changes are made by the policy/reset paths.
        IF NEW.probe_token IS DISTINCT FROM OLD.probe_token
           OR NEW.probe_lease_until IS DISTINCT FROM OLD.probe_lease_until THEN
            RETURN NEW;
        END IF;
        IF OLD.probe_lease_until > NEW.updated_at THEN
            IF NEW.next_probe_at > NEW.updated_at
               AND (OLD.next_probe_at IS NULL OR OLD.next_probe_at <= NEW.updated_at) THEN
                RETURN NULL; -- A legacy claim must report zero affected rows.
            END IF;
            NEW.next_probe_at := GREATEST(NEW.next_probe_at, OLD.probe_lease_until);
        END IF;
    END IF;
    IF NEW.next_probe_at > NEW.updated_at THEN
        NEW.probe_legacy_lease_until := GREATEST(NEW.probe_legacy_lease_until,
            LEAST(NEW.next_probe_at, NEW.updated_at + INTERVAL '5 minutes'));
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER account_probe_legacy_lease_bridge
BEFORE INSERT OR UPDATE OF next_probe_at ON account_health_states
FOR EACH ROW EXECUTE FUNCTION bridge_account_probe_legacy_lease();

-- Cancel result ownership immediately, but retain occupancy until the bounded
-- request deadline. A manual edit must not make an in-flight request disappear.
CREATE OR REPLACE FUNCTION reset_account_probe_policy() RETURNS trigger AS $$
BEGIN
    UPDATE account_health_states SET consecutive_failures=0, status='healthy',
        probe_token='', probe_config_hash='',
        next_probe_at=CASE
            WHEN GREATEST(probe_lease_until,probe_legacy_lease_until) > CURRENT_TIMESTAMP
            THEN GREATEST(probe_lease_until,probe_legacy_lease_until)
            ELSE NULL END
    WHERE account_id=NEW.id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
