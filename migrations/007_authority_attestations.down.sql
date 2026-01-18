-- ============================================================================
-- Migration 007: Authority Attestations - Rollback
-- ============================================================================

-- Drop triggers first
DROP TRIGGER IF EXISTS trg_prevent_attestation_update ON attestations;
DROP TRIGGER IF EXISTS trg_prevent_attestation_delete ON attestations;

-- Drop functions
DROP FUNCTION IF EXISTS prevent_attestation_update();
DROP FUNCTION IF EXISTS prevent_attestation_delete();

-- Drop policies
DROP POLICY IF EXISTS attestations_read_all ON attestations;
DROP POLICY IF EXISTS attestations_insert ON attestations;

-- Drop indexes
DROP INDEX IF EXISTS idx_attestations_resource;
DROP INDEX IF EXISTS idx_attestations_actor;
DROP INDEX IF EXISTS idx_attestations_timestamp;
DROP INDEX IF EXISTS idx_attestations_action_resource;

-- Drop table
DROP TABLE IF EXISTS attestations;
