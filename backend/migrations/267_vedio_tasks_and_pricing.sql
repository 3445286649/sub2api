ALTER TABLE channel_model_pricing ADD COLUMN IF NOT EXISTS media_prices JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE IF NOT EXISTS vedio_tasks (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    api_key_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    idempotency_key TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'created',
    document JSONB NOT NULL,
    lease_token TEXT NOT NULL DEFAULT '',
    lease_until TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(api_key_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS vedio_tasks_poll_idx ON vedio_tasks (lease_until, created_at)
    WHERE state NOT IN ('completed', 'failed', 'uncertain', 'manual_required');
CREATE INDEX IF NOT EXISTS vedio_tasks_owner_idx ON vedio_tasks (user_id, api_key_id, created_at DESC);
