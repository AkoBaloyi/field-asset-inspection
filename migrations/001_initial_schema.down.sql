-- ============================================================================
-- Field Asset Inspection System - Initial Schema Migration (DOWN)
-- Version: 001
-- Description: Rollback script - drops all objects in reverse dependency order
-- WARNING: This will destroy all data. Use with extreme caution in production.
-- ============================================================================

-- Drop triggers first (depend on function)
DROP TRIGGER IF EXISTS trg_inspection_items_updated_at ON inspection_items;
DROP TRIGGER IF EXISTS trg_inspections_updated_at ON inspections;
DROP TRIGGER IF EXISTS trg_assets_updated_at ON assets;
DROP TRIGGER IF EXISTS trg_users_updated_at ON users;

-- Drop the trigger function
DROP FUNCTION IF EXISTS update_updated_at_column();

-- Drop RLS policy before dropping table
DROP POLICY IF EXISTS technician_own_inspections ON inspections;

-- Drop tables in reverse dependency order (children before parents)
DROP TABLE IF EXISTS inspection_items;
DROP TABLE IF EXISTS inspections;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS users;

-- Drop enums last (tables depend on them)
DROP TYPE IF EXISTS user_role;
DROP TYPE IF EXISTS criticality_level;
DROP TYPE IF EXISTS inspection_status;
