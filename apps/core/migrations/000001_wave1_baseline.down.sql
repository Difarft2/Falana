-- Rollback FALA Wave 1 Baseline Schema in reverse foreign-key dependency order.

BEGIN;

DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS memories;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS ai_providers;
DROP TABLE IF EXISTS system_settings;
DROP TABLE IF EXISTS owner_auth_attempts;
DROP TABLE IF EXISTS owner_auth_sessions;

COMMIT;
