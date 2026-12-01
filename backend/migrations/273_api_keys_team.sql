SET LOCAL lock_timeout = '5s';
ALTER TABLE api_keys ADD COLUMN team_id BIGINT NULL REFERENCES teams(id);
