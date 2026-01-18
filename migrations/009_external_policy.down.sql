-- ============================================================================
-- Migration 009 DOWN: Remove External Verification Links and Policy Engine
-- ============================================================================

-- Drop triggers first
DROP TRIGGER IF EXISTS trg_increment_access_count ON external_access_logs;
DROP TRIGGER IF EXISTS trg_policy_config_updated_at ON policy_config;

-- Drop trigger functions
DROP FUNCTION IF EXISTS increment_external_link_access();

-- Drop tables in reverse dependency order
DROP TABLE IF EXISTS asset_verifications;
DROP TABLE IF EXISTS policy_config;
DROP TABLE IF EXISTS policy_violations;
DROP TABLE IF EXISTS report_hashes;
DROP TABLE IF EXISTS external_access_logs;
DROP TABLE IF EXISTS external_links;

-- Drop enums
DROP TYPE IF EXISTS policy_outcome;
DROP TYPE IF EXISTS policy_violation_type;
