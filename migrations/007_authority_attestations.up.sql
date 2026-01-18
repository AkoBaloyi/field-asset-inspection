-- ============================================================================
-- Migration 007: Authority Attestations - Formal Accountability Records
-- Implements: Requirement 1 - Formal Attestations for Critical Workflow Actions
-- ============================================================================

-- ============================================================================
-- ATTESTATIONS TABLE (Immutable accountability records)
-- ============================================================================

CREATE TABLE attestations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Action type: What workflow action is being attested
    action_type VARCHAR(50) NOT NULL,
    
    -- Actor information: Who is making the attestation
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    actor_name VARCHAR(255) NOT NULL,
    actor_role VARCHAR(50) NOT NULL,
    
    -- Declaration: The formal statement being attested
    declaration TEXT NOT NULL,
    
    -- Resource: What entity this attestation relates to
    resource_type VARCHAR(50) NOT NULL,
    resource_id UUID NOT NULL,
    
    -- Timestamp: When the attestation was made
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Context: Additional information for audit trail
    ip_address VARCHAR(45),
    device_id VARCHAR(255),
    
    -- Integrity: SHA-256 hash of attestation content for verification
    content_hash VARCHAR(64) NOT NULL,
    
    -- Constraints
    CONSTRAINT chk_action_type CHECK (
        action_type IN ('TRIAGE', 'ASSIGN', 'SUBMIT', 'APPROVE', 'REJECT', 'CLOSE')
    ),
    CONSTRAINT chk_resource_type CHECK (
        resource_type IN ('ticket', 'inspection', 'review', 'work_order')
    ),
    CONSTRAINT chk_content_hash_format CHECK (
        content_hash ~ '^[a-f0-9]{64}$'
    )
);

-- ============================================================================
-- INDEXES
-- ============================================================================

CREATE INDEX idx_attestations_resource ON attestations(resource_type, resource_id);
CREATE INDEX idx_attestations_actor ON attestations(actor_id);
CREATE INDEX idx_attestations_timestamp ON attestations(timestamp DESC);
CREATE INDEX idx_attestations_action_resource ON attestations(action_type, resource_type, resource_id);

-- ============================================================================
-- IMMUTABILITY ENFORCEMENT
-- ============================================================================

CREATE OR REPLACE FUNCTION prevent_attestation_update()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'Attestations are immutable and cannot be modified';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_prevent_attestation_update
    BEFORE UPDATE ON attestations
    FOR EACH ROW EXECUTE FUNCTION prevent_attestation_update();

CREATE OR REPLACE FUNCTION prevent_attestation_delete()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'Attestations are immutable and cannot be deleted';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_prevent_attestation_delete
    BEFORE DELETE ON attestations
    FOR EACH ROW EXECUTE FUNCTION prevent_attestation_delete();

-- ============================================================================
-- ROW LEVEL SECURITY
-- ============================================================================

ALTER TABLE attestations ENABLE ROW LEVEL SECURITY;

CREATE POLICY attestations_read_all ON attestations
    FOR SELECT
    TO PUBLIC
    USING (true);

CREATE POLICY attestations_insert ON attestations
    FOR INSERT
    TO PUBLIC
    WITH CHECK (true);

-- ============================================================================
-- COMMENTS
-- ============================================================================

COMMENT ON TABLE attestations IS 'Immutable formal declarations for critical workflow actions';
COMMENT ON COLUMN attestations.action_type IS 'Type of workflow action: TRIAGE, ASSIGN, SUBMIT, APPROVE, REJECT, CLOSE';
COMMENT ON COLUMN attestations.content_hash IS 'SHA-256 hash of attestation content for integrity verification';
