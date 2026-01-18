-- ============================================================================
-- TRUST SCORE CHANGE LOGGING
-- Implements: Requirement 7.4 (log before/after values and factors)
-- ============================================================================

CREATE TABLE trust_score_changes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    technician_id UUID NOT NULL REFERENCES users(id),
    inspection_id UUID REFERENCES inspections(id),
    ticket_id UUID REFERENCES problem_tickets(id),
    score_before INTEGER NOT NULL,
    score_after INTEGER NOT NULL,
    score_delta INTEGER NOT NULL,
    factors JSONB NOT NULL DEFAULT '{}',
    change_reason VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_trust_score_changes_technician ON trust_score_changes(technician_id);
CREATE INDEX idx_trust_score_changes_inspection ON trust_score_changes(inspection_id);
CREATE INDEX idx_trust_score_changes_created ON trust_score_changes(created_at DESC);

-- Add evidence_quality_score column to technician_trust_scores if not exists
ALTER TABLE technician_trust_scores 
ADD COLUMN IF NOT EXISTS evidence_quality_score INTEGER DEFAULT 50;

COMMENT ON TABLE trust_score_changes IS 'Audit log for all trust score changes with factors';
COMMENT ON COLUMN trust_score_changes.factors IS 'JSON object containing factors that influenced the change';
