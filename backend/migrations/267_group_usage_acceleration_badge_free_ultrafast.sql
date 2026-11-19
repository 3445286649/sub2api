-- Add the missing display choice for free Ultrafast usage records.
-- The existing free_openai_fast flag already applies Standard billing to both
-- Fast and Ultrafast requests. This migration only expands the display enum.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'groups_usage_acceleration_badge_check'
          AND conrelid = 'groups'::regclass
    ) THEN
        ALTER TABLE groups DROP CONSTRAINT groups_usage_acceleration_badge_check;
    END IF;
END $$;

ALTER TABLE groups
    ADD CONSTRAINT groups_usage_acceleration_badge_check
    CHECK (usage_acceleration_badge IN ('', 'fast', 'ultrafast', 'free_fast', 'free_ultrafast', 'billed_fast', 'billed_ultrafast'));
