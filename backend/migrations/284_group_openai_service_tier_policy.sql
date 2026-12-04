ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS openai_service_tier_policy VARCHAR(32) NOT NULL DEFAULT ''
    CHECK (openai_service_tier_policy IN ('', 'upstream_default', 'standard'));

COMMENT ON COLUMN groups.openai_service_tier_policy IS
    'Empty preserves legacy rules; upstream_default omits service_tier; standard sends default';
