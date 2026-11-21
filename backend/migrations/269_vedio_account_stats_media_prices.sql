ALTER TABLE channel_account_stats_model_pricing
    ADD COLUMN IF NOT EXISTS media_prices JSONB NOT NULL DEFAULT '[]'::jsonb;
