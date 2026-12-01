-- Team API keys are authenticated by SHA-256 digest only (api_keys.key).
-- This side table keeps an AES-256-GCM encrypted copy so authorised team
-- members can view and copy a key after creation. Authentication never reads it.
CREATE TABLE IF NOT EXISTS team_api_key_secrets (
    api_key_id  BIGINT PRIMARY KEY REFERENCES api_keys(id) ON DELETE CASCADE,
    team_id     BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    ciphertext  TEXT NOT NULL,
    key_hint    VARCHAR(32) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_team_api_key_secrets_team_id ON team_api_key_secrets(team_id);
