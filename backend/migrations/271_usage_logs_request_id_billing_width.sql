-- Retain the full request ID accepted by usage_billing_dedup.
SET LOCAL lock_timeout = '2s';
ALTER TABLE usage_logs ALTER COLUMN request_id TYPE VARCHAR(255);
