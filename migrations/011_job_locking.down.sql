-- ============================================================================
-- Migration 011: Job Locking (Rollback)
-- ============================================================================

DROP INDEX IF EXISTS idx_work_orders_locked_by;
ALTER TABLE work_orders DROP COLUMN IF EXISTS locked_at;
ALTER TABLE work_orders DROP COLUMN IF EXISTS locked_by;
