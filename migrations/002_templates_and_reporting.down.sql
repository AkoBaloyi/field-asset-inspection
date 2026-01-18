-- ============================================================================
-- Migration 002: Rollback
-- ============================================================================

-- Drop triggers first
DROP TRIGGER IF EXISTS trg_update_asset_inspection ON inspections;
DROP TRIGGER IF EXISTS trg_audit_immutable ON audit_log;

-- Drop functions
DROP FUNCTION IF EXISTS update_asset_inspection_dates();
DROP FUNCTION IF EXISTS prevent_audit_modification();

-- Drop views
DROP VIEW IF EXISTS v_overdue_inspections;
DROP VIEW IF EXISTS v_inspection_summary;
DROP VIEW IF EXISTS v_technician_performance;
DROP VIEW IF EXISTS v_asset_health;

-- Remove columns from assets
ALTER TABLE assets 
    DROP COLUMN IF EXISTS inspection_interval_days,
    DROP COLUMN IF EXISTS last_inspection_at,
    DROP COLUMN IF EXISTS next_inspection_due;

-- Remove columns from inspections
ALTER TABLE inspections 
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS template_id,
    DROP COLUMN IF EXISTS template_version;

-- Drop tables in dependency order
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS inspection_media;
DROP TABLE IF EXISTS template_items;
DROP TABLE IF EXISTS inspection_templates;

-- Drop enums
DROP TYPE IF EXISTS audit_action;
DROP TYPE IF EXISTS media_type;
DROP TYPE IF EXISTS template_status;
