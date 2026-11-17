-- Retire the generic two-failure pause. Only accounts still owned by that
-- policy can be restored; manual/status writes already revoke ownership via
-- reset_account_probe_policy. Independent cooldowns and holds remain intact.
-- Serialize with admin writes before taking the ownership snapshot.
LOCK TABLE accounts IN SHARE ROW EXCLUSIVE MODE;
LOCK TABLE account_health_states IN SHARE ROW EXCLUSIVE MODE;

WITH restored AS (
    UPDATE accounts a SET schedulable = true, updated_at = CURRENT_TIMESTAMP
    FROM account_health_states h
    WHERE a.id = h.account_id
      AND h.status = 'probe_paused'
      AND a.status = 'active'
      AND a.schedulable = false
      AND a.deleted_at IS NULL
      AND (a.expires_at IS NULL OR a.expires_at > CURRENT_TIMESTAMP OR NOT a.auto_pause_on_expired)
    RETURNING a.id
)
INSERT INTO scheduler_outbox (event_type, account_id)
SELECT 'account_changed', id FROM restored;

UPDATE account_health_states
SET status = 'suspect', consecutive_failures = 0
WHERE status = 'probe_paused';

-- Do not clear unexpired leases: old versions cannot distinguish a scheduled
-- timestamp from an active request. Existing legacy leases expire in <= 5 min.
