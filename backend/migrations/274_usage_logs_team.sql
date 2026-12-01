SET LOCAL lock_timeout = '5s';
ALTER TABLE usage_logs ADD COLUMN team_id BIGINT NULL;
