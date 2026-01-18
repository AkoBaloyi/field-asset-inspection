-- ============================================================================
-- Migration 011: Job Locking
-- Implements: Requirements 9.3 (job locking), 9.4 (concurrent start prevention)
-- ============================================================================

-- Add job locking columns to work_orders table
ALTER TABLE work_orders ADD COLUMN IF NOT EXISTS locked_by UUID REFERENCES users(id);
ALTER TABLE work_orders ADD COLUMN IF NOT EXISTS locked_at TIMESTAMPTZ;

-- Create index for efficient lock queries
CREATE INDEX IF NOT EXISTS idx_work_orders_locked_by ON work_orders(locked_by) WHERE locked_by IS NOT NULL;

-- Add comment for documentation
COMMENT ON COLUMN work_orders.locked_by IS 'Technician who has locked this job (Requirement 9.3)';
COMMENT ON COLUMN work_orders.locked_at IS 'Timestamp when the job was locked';
