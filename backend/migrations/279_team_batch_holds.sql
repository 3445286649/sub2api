SET LOCAL lock_timeout='5s';
CREATE TABLE team_batch_holds (
 batch_id TEXT NOT NULL,
 api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE RESTRICT,
 team_id BIGINT NOT NULL REFERENCES teams(id),
 user_id BIGINT NOT NULL REFERENCES users(id),
 amount NUMERIC(20,8) NOT NULL CHECK(amount>=0),
 actual_amount NUMERIC(20,8),
 state TEXT NOT NULL DEFAULT 'reserved' CHECK(state IN ('reserved','captured','released')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(batch_id,api_key_id)
);
CREATE INDEX idx_team_batch_holds_reserved ON team_batch_holds(team_id,user_id) WHERE state='reserved';
