-- ============================================================================
-- Migration 003: Rollback
-- ============================================================================

-- Drop views
DROP VIEW IF EXISTS v_inspection_media_stats;
DROP VIEW IF EXISTS v_user_management;

-- Drop triggers
DROP TRIGGER IF EXISTS trg_media_immutable ON media_uploads;
DROP FUNCTION IF EXISTS prevent_confirmed_media_modification();

-- Drop tables
DROP TABLE IF EXISTS media_uploads;
DROP TABLE IF EXISTS password_reset_tokens;

-- Drop type
DROP TYPE IF EXISTS media_upload_status;

-- Remove columns from inspections
ALTER TABLE inspections 
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS last_modified_by;

-- Remove columns from users
ALTER TABLE users 
    DROP CONSTRAINT IF EXISTS chk_deactivation_consistency,
    DROP COLUMN IF EXISTS deactivated_at,
    DROP COLUMN IF EXISTS deactivated_by,
    DROP COLUMN IF EXISTS last_login_at,
    DROP COLUMN IF EXISTS failed_login_attempts,
    DROP COLUMN IF EXISTS locked_until;

-- Note: Cannot remove enum values in PostgreSQL, they remain but unused
