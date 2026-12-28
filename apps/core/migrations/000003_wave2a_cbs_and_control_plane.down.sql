-- Rollback FALA Wave 2A Migration (reverses 000003_wave2a_cbs_and_control_plane.up.sql cleanly)

DROP TABLE IF EXISTS approval_requests;
DROP TABLE IF EXISTS platform_channels;
DROP TABLE IF EXISTS tool_integrations;
DROP TABLE IF EXISTS background_tasks;
DROP TABLE IF EXISTS agents;
DROP TABLE IF EXISTS initiative_events;
DROP TABLE IF EXISTS initiative_policies;
DROP TABLE IF EXISTS context_events;
DROP TABLE IF EXISTS activity_contexts;
DROP TABLE IF EXISTS personality_evolution_proposals;
DROP TABLE IF EXISTS relationship_contexts;

UPDATE personality_versions
SET source = 'dashboard_edit'
WHERE source = 'cbs_baseline';

ALTER TABLE personality_versions
    DROP CONSTRAINT IF EXISTS personality_versions_source_check;

ALTER TABLE personality_versions
    ADD CONSTRAINT personality_versions_source_check
    CHECK (source IN ('file_baseline', 'dashboard_edit'));

ALTER TABLE personality_versions
    DROP COLUMN IF EXISTS adaptive_modes_json,
    DROP COLUMN IF EXISTS core_identity_markdown;
