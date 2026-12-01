CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_api_keys_team ON api_keys(team_id) WHERE team_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_team_time ON usage_logs(team_id,created_at DESC) WHERE team_id IS NOT NULL;
