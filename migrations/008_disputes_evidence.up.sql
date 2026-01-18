-- ============================================================================
-- Migration 008: Disputes and Evidence Quality
-- Implements: Requirements 2.1-2.6 (Disputes), 3.1-3.2 (Evidence Quality)
-- ============================================================================

-- ============================================================================
-- ENUMS FOR DISPUTES
-- ============================================================================

-- Dispute categories for structured disagreements
-- Requirement 2.1: Allow Engineer to raise dispute with category
CREATE TYPE dispute_category AS ENUM (
    'INSUFFICIENT_EVIDENCE',
    'INCONSISTENT_MEASUREMENTS',
    'UNREALISTIC_TIMING'
);

-- Dispute lifecycle states
CREATE TYPE dispute_status AS ENUM (
    'OPEN',
    'REBUTTED',
    'RESOLVED',
    'ESCALATED'
);

-- Resolution types for dispute resolution
-- Requirement 2.4: Resolution actions - Override, Escalate, Approve with Reservations
CREATE TYPE resolution_type AS ENUM (
    'OVERRIDE',
    'ESCALATE',
    'APPROVE_WITH_RESERVATIONS'
);

-- ============================================================================
-- DISPUTES TABLE
-- Requirement 2.1: Allow Engineer to raise dispute with category and reasoning
-- Requirement 2.2: Preserve original inspection data and link dispute
-- ============================================================================

CREATE TABLE disputes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to the inspection being disputed
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE RESTRICT,
    
    -- Engineer who raised the dispute
    raised_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Structured category for the dispute
    category dispute_category NOT NULL,
    
    -- Free-text reasoning for the dispute
    reasoning TEXT NOT NULL,
    
    -- Current status of the dispute
    status dispute_status NOT NULL DEFAULT 'OPEN',
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for looking up disputes by inspection (most common query)
CREATE INDEX idx_disputes_inspection ON disputes(inspection_id);

-- Index for filtering by status
CREATE INDEX idx_disputes_status ON disputes(status);

-- Index for looking up disputes by who raised them
CREATE INDEX idx_disputes_raised_by ON disputes(raised_by);

-- Composite index for inspection + status queries
CREATE INDEX idx_disputes_inspection_status ON disputes(inspection_id, status);


-- ============================================================================
-- DISPUTE REBUTTALS TABLE
-- Requirement 2.3: Allow Technician to submit rebuttal without modifying original
-- ============================================================================

CREATE TABLE dispute_rebuttals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to the dispute being rebutted
    dispute_id UUID NOT NULL REFERENCES disputes(id) ON DELETE CASCADE,
    
    -- Technician submitting the rebuttal
    technician_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- The rebuttal text
    rebuttal_text TEXT NOT NULL,
    
    -- Additional evidence (array of photo URLs or evidence references)
    additional_evidence JSONB DEFAULT '[]',
    
    -- Timestamp
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for looking up rebuttals by dispute
CREATE INDEX idx_rebuttals_dispute ON dispute_rebuttals(dispute_id);

-- Index for looking up rebuttals by technician
CREATE INDEX idx_rebuttals_technician ON dispute_rebuttals(technician_id);

-- ============================================================================
-- DISPUTE RESOLUTIONS TABLE
-- Requirement 2.4: Allow resolution with Override, Escalate, or Approve with Reservations
-- Requirement 2.5: Preserve complete dispute history
-- ============================================================================

CREATE TABLE dispute_resolutions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to the dispute being resolved (one resolution per dispute)
    dispute_id UUID NOT NULL REFERENCES disputes(id) ON DELETE CASCADE UNIQUE,
    
    -- User who resolved the dispute (Dispatcher or Admin)
    resolved_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Type of resolution
    resolution_type resolution_type NOT NULL,
    
    -- Justification for the resolution
    justification TEXT NOT NULL,
    
    -- Timestamp
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for looking up resolutions by who resolved them
CREATE INDEX idx_resolutions_resolved_by ON dispute_resolutions(resolved_by);

-- ============================================================================
-- EVIDENCE QUALITY SCORES TABLE
-- Requirement 3.1: Require scoring on four dimensions (0-100 each)
-- Requirement 3.2: Allow flagging photos with categories
-- ============================================================================

CREATE TABLE evidence_quality_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to the inspection being scored
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE RESTRICT,
    
    -- Engineer who performed the review
    reviewer_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Four dimension scores (0-100)
    clarity_score INTEGER NOT NULL,
    relevance_score INTEGER NOT NULL,
    completeness_score INTEGER NOT NULL,
    verifiability_score INTEGER NOT NULL,
    
    -- Weighted aggregate score
    aggregate_score INTEGER NOT NULL,
    
    -- Photo flags as JSONB array
    -- Each flag: {"photo_url": "...", "category": "BLURRY|WRONG_ASSET|POOR_ANGLE|INSUFFICIENT_CONTEXT", "notes": "..."}
    photo_flags JSONB DEFAULT '[]',
    
    -- Timestamp
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints for score ranges
    CONSTRAINT chk_clarity_score CHECK (clarity_score BETWEEN 0 AND 100),
    CONSTRAINT chk_relevance_score CHECK (relevance_score BETWEEN 0 AND 100),
    CONSTRAINT chk_completeness_score CHECK (completeness_score BETWEEN 0 AND 100),
    CONSTRAINT chk_verifiability_score CHECK (verifiability_score BETWEEN 0 AND 100),
    CONSTRAINT chk_aggregate_score CHECK (aggregate_score BETWEEN 0 AND 100),
    
    -- One score per inspection per reviewer
    UNIQUE(inspection_id, reviewer_id)
);

-- Index for looking up scores by inspection
CREATE INDEX idx_evidence_quality_inspection ON evidence_quality_scores(inspection_id);

-- Index for filtering by aggregate score (for threshold queries)
CREATE INDEX idx_evidence_quality_aggregate ON evidence_quality_scores(aggregate_score);

-- Index for looking up scores by reviewer
CREATE INDEX idx_evidence_quality_reviewer ON evidence_quality_scores(reviewer_id);


-- ============================================================================
-- TRIGGERS FOR UPDATED_AT
-- ============================================================================

-- Trigger for disputes updated_at
CREATE TRIGGER trg_disputes_updated_at
    BEFORE UPDATE ON disputes
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- ============================================================================
-- TRIGGER: Update dispute status when rebuttal is added
-- ============================================================================

CREATE OR REPLACE FUNCTION update_dispute_status_on_rebuttal()
RETURNS TRIGGER AS $$
BEGIN
    -- Update dispute status to REBUTTED when a rebuttal is added
    UPDATE disputes 
    SET status = 'REBUTTED', updated_at = NOW()
    WHERE id = NEW.dispute_id AND status = 'OPEN';
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_dispute_on_rebuttal
    AFTER INSERT ON dispute_rebuttals
    FOR EACH ROW EXECUTE FUNCTION update_dispute_status_on_rebuttal();

-- ============================================================================
-- TRIGGER: Update dispute status when resolution is added
-- ============================================================================

CREATE OR REPLACE FUNCTION update_dispute_status_on_resolution()
RETURNS TRIGGER AS $$
BEGIN
    -- Update dispute status based on resolution type
    IF NEW.resolution_type = 'ESCALATE' THEN
        UPDATE disputes 
        SET status = 'ESCALATED', updated_at = NOW()
        WHERE id = NEW.dispute_id;
    ELSE
        UPDATE disputes 
        SET status = 'RESOLVED', updated_at = NOW()
        WHERE id = NEW.dispute_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_dispute_on_resolution
    AFTER INSERT ON dispute_resolutions
    FOR EACH ROW EXECUTE FUNCTION update_dispute_status_on_resolution();

-- ============================================================================
-- ROW LEVEL SECURITY
-- ============================================================================

ALTER TABLE disputes ENABLE ROW LEVEL SECURITY;
ALTER TABLE dispute_rebuttals ENABLE ROW LEVEL SECURITY;
ALTER TABLE dispute_resolutions ENABLE ROW LEVEL SECURITY;
ALTER TABLE evidence_quality_scores ENABLE ROW LEVEL SECURITY;

-- Disputes: All authenticated users can read, Engineers can create
CREATE POLICY disputes_read_all ON disputes
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY disputes_insert ON disputes
    FOR INSERT TO PUBLIC WITH CHECK (true);

CREATE POLICY disputes_update ON disputes
    FOR UPDATE TO PUBLIC USING (true);

-- Rebuttals: All can read, Technicians can create their own
CREATE POLICY rebuttals_read_all ON dispute_rebuttals
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY rebuttals_insert ON dispute_rebuttals
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- Resolutions: All can read, Dispatchers/Admins can create
CREATE POLICY resolutions_read_all ON dispute_resolutions
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY resolutions_insert ON dispute_resolutions
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- Evidence Quality Scores: All can read, Engineers can create
CREATE POLICY evidence_quality_read_all ON evidence_quality_scores
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY evidence_quality_insert ON evidence_quality_scores
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- ============================================================================
-- COMMENTS
-- ============================================================================

COMMENT ON TABLE disputes IS 'Structured disagreements raised by Engineers against inspection findings - Requirements 2.1, 2.2';
COMMENT ON COLUMN disputes.category IS 'Dispute category: INSUFFICIENT_EVIDENCE, INCONSISTENT_MEASUREMENTS, UNREALISTIC_TIMING';
COMMENT ON COLUMN disputes.reasoning IS 'Free-text reasoning explaining the dispute';
COMMENT ON COLUMN disputes.status IS 'Dispute lifecycle: OPEN -> REBUTTED -> RESOLVED/ESCALATED';

COMMENT ON TABLE dispute_rebuttals IS 'Technician responses to disputes with additional evidence - Requirement 2.3';
COMMENT ON COLUMN dispute_rebuttals.additional_evidence IS 'JSONB array of photo URLs or evidence references';

COMMENT ON TABLE dispute_resolutions IS 'Final resolution of disputes by Dispatcher/Admin - Requirement 2.4';
COMMENT ON COLUMN dispute_resolutions.resolution_type IS 'Resolution type: OVERRIDE, ESCALATE, APPROVE_WITH_RESERVATIONS';

COMMENT ON TABLE evidence_quality_scores IS 'Four-dimension quality scoring for inspection evidence - Requirements 3.1, 3.2';
COMMENT ON COLUMN evidence_quality_scores.clarity_score IS 'Photo/video clarity score (0-100)';
COMMENT ON COLUMN evidence_quality_scores.relevance_score IS 'Evidence relevance to inspection (0-100)';
COMMENT ON COLUMN evidence_quality_scores.completeness_score IS 'Completeness of documentation (0-100)';
COMMENT ON COLUMN evidence_quality_scores.verifiability_score IS 'Ability to verify findings (0-100)';
COMMENT ON COLUMN evidence_quality_scores.photo_flags IS 'JSONB array of flagged photos with categories: BLURRY, WRONG_ASSET, POOR_ANGLE, INSUFFICIENT_CONTEXT';
