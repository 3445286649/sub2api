-- Preserve applied upstream/local migration checksums. This installation uses
-- an explicit per-public-model selection, not a group-wide Ultrafast override.
COMMENT ON COLUMN groups.force_openai_ultrafast IS
    'Enable explicit openai_model_tiers Ultrafast selections for supported resolved upstream models; unselected models retain local Fast/client policy';
