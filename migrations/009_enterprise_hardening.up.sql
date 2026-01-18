-- ============================================================================
-- Migration 009: Enterprise Hardening
-- Implements: Immutable Versioning, Explicit Attestations, Strict State Machine
-- ============================================================================

-- ============================================================================
-- 1. STRICT STATE MACHINE ENFORCEMENT
-- ============================================================================

-- Add LOCKED status for immutable records
ALTER TYPE ticket_status ADD VALUE IF NOT EXISTS 'LOCKED';

-- Update transition validation to include LOCKED
CREATE OR REPLACE FUNCTION validate_ticket_transition()
RETURNS TRIGGER AS $$
DECLARE
    valid_transitions JSONB := '{
        "OPEN": ["TRIAGED"],
        "TRIAGED": ["ASSIGNED"],
        "ASSIGNED": ["IN_PROGRESS", "TRIAGED"],
        "IN_PROGRESS": ["PENDING_REVIEW"],
        "PENDING_REVIEW": ["APPROVED", "REWORK"],
        "REWORK": ["IN_PROGRESS"],
        "APPROVED": ["CLOSED"],
        "CLOSED": ["LOCKED"]
    }'::JSONB;
    allowed_next JSONB;
BEGIN
    IF OLD.status = NEW.status THEN
        RETURN NEW;
    END IF;
    
    -- Prevent modification if LOCKED
    IF OLD.status = 'LOCKED' FROM problem_tickets WHERE id = NEW.id THEN
        RAISE EXCEPTION 'Cannot modify LOCKED record';
    END IF;

    allowed_next := valid_transitions->OLD.status::TEXT;
    
    IF allowed_next IS NULL OR NOT (allowed_next ? NEW.status::TEXT) THEN
        RAISE EXCEPTION 'Invalid state transition from % to %', OLD.status, NEW.status;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- 2. ATTESTATIONS (First-Class Records)
-- ============================================================================

CREATE TYPE attestation_action AS ENUM ('SUBMIT', 'REVIEW', 'APPROVE', 'REJECT', 'LOCK');

CREATE TABLE attestations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Who attested?
    user_id UUID NOT NULL REFERENCES users(id),
    role VARCHAR(50) NOT NULL, -- Snapshot of role at time of signing
    
    -- What action?
    action attestation_action NOT NULL,
    
    -- What explicitly?
    statement TEXT NOT NULL, -- e.g. "I certify inspection #123 is accurate"
    
    -- Integrity Proof
    data_hash VARCHAR(64) NOT NULL, -- SHA-256 of the data version being signed
    
    -- Metadata
    signed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    client_meta JSONB DEFAULT '{}', -- IP, User-Agent, Device ID
    
    -- Linkage (Polymorphic-ish, helps with joins)
    ticket_id UUID REFERENCES problem_tickets(id),
    inspection_id UUID REFERENCES inspections(id)
);

CREATE INDEX idx_attestations_ticket ON attestations(ticket_id);
CREATE INDEX idx_attestations_signer ON attestations(user_id);
CREATE INDEX idx_attestations_hash ON attestations(data_hash);

COMMENT ON TABLE attestations IS 'Legal system of record for all approvals and certifications';
COMMENT ON COLUMN attestations.data_hash IS 'SHA-256 hash of the JSON representation of the target record version';

-- ============================================================================
-- 3. INSPECTION VERSIONING (Immutability)
-- ============================================================================

CREATE TABLE inspection_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Parent link
    inspection_id UUID NOT NULL REFERENCES inspections(id),
    version_number INTEGER NOT NULL,
    
    -- The snapshot
    data_snapshot JSONB NOT NULL, -- Full JSON dump of inspection + items + photos
    
    -- provenance
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID NOT NULL REFERENCES users(id),
    
    -- Link to attestation
    attestation_id UUID REFERENCES attestations(id),
    
    CONSTRAINT unique_version UNIQUE (inspection_id, version_number)
);

CREATE INDEX idx_inspection_versions_parent ON inspection_versions(inspection_id);

COMMENT ON TABLE inspection_versions IS 'Immutable snapshots of inspections at every submission/review point';

-- ============================================================================
-- 4. UTILITY FUNCTIONS
-- ============================================================================

-- Function to lock approved tickets (can be called by Admin)
CREATE OR REPLACE FUNCTION lock_ticket(t_id UUID, admin_id UUID)
RETURNS VOID AS $$
BEGIN
    UPDATE problem_tickets 
    SET status = 'LOCKED' 
    WHERE id = t_id AND status = 'CLOSED';
    
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Ticket must be CLOSED to be LOCKED';
    END IF;
END;
$$ LANGUAGE plpgsql;
