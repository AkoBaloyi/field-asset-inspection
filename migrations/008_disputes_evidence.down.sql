-- ============================================================================
-- Migration 008: Disputes and Evidence Quality (DOWN)
-- Rollback: Remove disputes and evidence quality tables
-- ============================================================================

-- Drop triggers first
DROP TRIGGER IF EXISTS trg_update_dispute_on_resolution ON dispute_resolutions;
DROP TRIGGER IF EXISTS trg_update_dispute_on_rebuttal ON dispute_rebuttals;
DROP TRIGGER IF EXISTS trg_disputes_updated_at ON disputes;

-- Drop trigger functions
DROP FUNCTION IF EXISTS update_dispute_status_on_resolution();
DROP FUNCTION IF EXISTS update_dispute_status_on_rebuttal();

-- Drop tables in reverse order of creation (respecting foreign keys)
DROP TABLE IF EXISTS evidence_quality_scores;
DROP TABLE IF EXISTS dispute_resolutions;
DROP TABLE IF EXISTS dispute_rebuttals;
DROP TABLE IF EXISTS disputes;

-- Drop enums
DROP TYPE IF EXISTS resolution_type;
DROP TYPE IF EXISTS dispute_status;
DROP TYPE IF EXISTS dispute_category;
