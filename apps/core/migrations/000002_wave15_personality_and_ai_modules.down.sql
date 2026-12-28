-- Rollback FALA Wave 1.5 Migration

ALTER TABLE messages
    DROP COLUMN IF EXISTS expression;

DROP INDEX IF EXISTS idx_personality_versions_created_at;
DROP INDEX IF EXISTS idx_personality_versions_single_active;
DROP TABLE IF EXISTS personality_versions;
