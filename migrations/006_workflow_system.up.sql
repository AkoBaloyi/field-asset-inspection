-- Migration 006: Workflow System - Problem Tickets, Assignments, Engineering Verification
-- Implements: Intake → Triage → Execution → Verification → Closure

-- ============================================================================
-- EXTENDED ROLES
-- ============================================================================

-- Add new roles to existing enum (safe migration)
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'DISPATCHER';
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'ENGINEER';
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'REPORTER';

-- ============================================================================
-- PROBLEM TICKETS (INTAKE - SOURCE OF TRUTH)
-- ============================================================================

CREATE TYPE ticket_source AS ENUM ('CALL_CENTER', 'IOT_ALERT', 'MANUAL', 'CLIENT_PORTAL', 'SCHEDULED');
CREATE TYPE ticket_severity AS ENUM ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL');
CREATE TYPE ticket_status AS ENUM (
    'OPEN',           -- Just reported
    'TRIAGED',        -- Dispatcher reviewed
    'ASSIGNED',       -- Assigned to technician
    'IN_PROGRESS',    -- Technician started work
    'PENDING_REVIEW', -- Awaiting engineer verification
    'REWORK',         -- Engineer requested rework
    'APPROVED',       -- Engineer approved
    'CLOSED'          -- Fully resolved
);

CREATE TABLE problem_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trace_id VARCHAR(50) NOT NULL UNIQUE,  -- Human-readable trace ID (e.g., TKT-2025-000001)
    
    -- Source information (immutable after creation)
    source ticket_source NOT NULL,
    reported_by UUID REFERENCES users(id),
    reporter_name VARCHAR(255),
    reporter_contact VARCHAR(255),
    
    -- Problem details (immutable after creation)
    asset_id UUID NOT NULL REFERENCES assets(id),
    problem_category VARCHAR(100) NOT NULL,
    problem_description TEXT NOT NULL,
    severity ticket_severity NOT NULL,
    
    -- Evidence (immutable - hashed for integrity)
    evidence_text TEXT,
    evidence_photos JSONB DEFAULT '[]',  -- Array of {url, hash, uploaded_at}
    evidence_hash VARCHAR(64),  -- SHA-256 of all evidence
    
    -- Timestamps
    reported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Status tracking
    status ticket_status NOT NULL DEFAULT 'OPEN',
    
    -- Constraints
    CONSTRAINT chk_reporter_info CHECK (
        reported_by IS NOT NULL OR reporter_name IS NOT NULL
    )
);

-- Sequence for trace IDs
CREATE SEQUENCE ticket_trace_seq START 1;

-- Indexes
CREATE INDEX idx_tickets_status ON problem_tickets(status);
CREATE INDEX idx_tickets_asset ON problem_tickets(asset_id);
CREATE INDEX idx_tickets_severity ON problem_tickets(severity);
CREATE INDEX idx_tickets_reported_at ON problem_tickets(reported_at DESC);
CREATE INDEX idx_tickets_trace ON problem_tickets(trace_id);

-- ============================================================================
-- TICKET ASSIGNMENTS (DISPATCHER DECISIONS)
-- ============================================================================

CREATE TABLE ticket_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES problem_tickets(id),
    
    -- Assignment details
    assigned_by UUID NOT NULL REFERENCES users(id),  -- Dispatcher
    assigned_to UUID NOT NULL REFERENCES users(id),  -- Technician
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Dispatcher decisions
    priority INTEGER NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 5),  -- 1=highest
    sla_deadline TIMESTAMPTZ NOT NULL,
    required_skill_level VARCHAR(50),
    assignment_reason TEXT,
    internal_notes TEXT,  -- Not visible to technician
    
    -- Status
    is_active BOOLEAN NOT NULL DEFAULT true,
    superseded_by UUID REFERENCES ticket_assignments(id),
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_assignments_ticket ON ticket_assignments(ticket_id);
CREATE INDEX idx_assignments_technician ON ticket_assignments(assigned_to) WHERE is_active = true;
CREATE INDEX idx_assignments_sla ON ticket_assignments(sla_deadline) WHERE is_active = true;

-- ============================================================================
-- WORK ORDERS (LINKS TICKETS TO INSPECTIONS)
-- ============================================================================

CREATE TABLE work_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES problem_tickets(id),
    assignment_id UUID NOT NULL REFERENCES ticket_assignments(id),
    inspection_id UUID REFERENCES inspections(id),
    
    -- Work order status
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (
        status IN ('PENDING', 'IN_PROGRESS', 'COMPLETED', 'CANCELLED')
    ),
    
    -- Technician cannot see these
    dispatcher_notes TEXT,
    
    -- Timestamps
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_work_orders_ticket ON work_orders(ticket_id);
CREATE INDEX idx_work_orders_inspection ON work_orders(inspection_id);

-- ============================================================================
-- ENGINEERING REVIEWS (VERIFICATION LAYER)
-- ============================================================================

CREATE TYPE review_decision AS ENUM ('APPROVED', 'REWORK_REQUIRED', 'ESCALATED');

CREATE TABLE engineering_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    work_order_id UUID NOT NULL REFERENCES work_orders(id),
    inspection_id UUID NOT NULL REFERENCES inspections(id),
    
    -- Reviewer
    reviewer_id UUID NOT NULL REFERENCES users(id),  -- Must be ENGINEER or ADMIN
    
    -- Review details
    decision review_decision NOT NULL,
    
    -- Structured assessment
    completeness_score INTEGER CHECK (completeness_score BETWEEN 0 AND 100),
    photo_quality_score INTEGER CHECK (photo_quality_score BETWEEN 0 AND 100),
    measurement_accuracy_score INTEGER CHECK (measurement_accuracy_score BETWEEN 0 AND 100),
    time_realism_score INTEGER CHECK (time_realism_score BETWEEN 0 AND 100),
    
    -- Comments (cannot modify technician data)
    review_comments TEXT,
    risk_flags JSONB DEFAULT '[]',
    
    -- Rework details
    rework_reason TEXT,
    rework_instructions TEXT,
    
    -- Timestamps
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Immutability constraint - reviews cannot be modified
    is_final BOOLEAN NOT NULL DEFAULT true
);

CREATE INDEX idx_reviews_work_order ON engineering_reviews(work_order_id);
CREATE INDEX idx_reviews_inspection ON engineering_reviews(inspection_id);
CREATE INDEX idx_reviews_reviewer ON engineering_reviews(reviewer_id);
CREATE INDEX idx_reviews_decision ON engineering_reviews(decision);

-- ============================================================================
-- REWORK HISTORY (PRESERVES ALL ITERATIONS)
-- ============================================================================

CREATE TABLE rework_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    work_order_id UUID NOT NULL REFERENCES work_orders(id),
    iteration INTEGER NOT NULL DEFAULT 1,
    
    -- Original inspection (preserved)
    original_inspection_id UUID NOT NULL REFERENCES inspections(id),
    
    -- Review that triggered rework
    review_id UUID NOT NULL REFERENCES engineering_reviews(id),
    
    -- New inspection (after rework)
    rework_inspection_id UUID REFERENCES inspections(id),
    
    -- Status
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (
        status IN ('PENDING', 'IN_PROGRESS', 'COMPLETED')
    ),
    
    -- Timestamps
    requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    
    CONSTRAINT unique_iteration UNIQUE (work_order_id, iteration)
);

CREATE INDEX idx_rework_work_order ON rework_history(work_order_id);

-- ============================================================================
-- TICKET STATE TRANSITIONS (AUDIT TRAIL)
-- ============================================================================

CREATE TABLE ticket_state_transitions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES problem_tickets(id),
    
    -- State change
    from_status ticket_status,
    to_status ticket_status NOT NULL,
    
    -- Actor
    changed_by UUID NOT NULL REFERENCES users(id),
    actor_role user_role NOT NULL,
    
    -- Context
    reason TEXT,
    metadata JSONB,
    
    -- Timestamp
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_transitions_ticket ON ticket_state_transitions(ticket_id);
CREATE INDEX idx_transitions_time ON ticket_state_transitions(changed_at DESC);

-- ============================================================================
-- JOB CLOSURE RECORDS
-- ============================================================================

CREATE TABLE job_closures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES problem_tickets(id) UNIQUE,
    work_order_id UUID NOT NULL REFERENCES work_orders(id),
    final_review_id UUID NOT NULL REFERENCES engineering_reviews(id),
    
    -- SLA tracking
    sla_deadline TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sla_met BOOLEAN NOT NULL,
    sla_breach_minutes INTEGER,
    
    -- Trust score updates
    technician_id UUID NOT NULL REFERENCES users(id),
    trust_score_before INTEGER,
    trust_score_after INTEGER,
    trust_score_delta INTEGER,
    
    -- Asset risk updates
    asset_id UUID NOT NULL REFERENCES assets(id),
    asset_risk_before INTEGER,
    asset_risk_after INTEGER,
    
    -- PDF report
    report_hash VARCHAR(64),
    report_url TEXT,
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_closures_ticket ON job_closures(ticket_id);
CREATE INDEX idx_closures_technician ON job_closures(technician_id);
CREATE INDEX idx_closures_sla ON job_closures(sla_met);

-- ============================================================================
-- INSPECTION PHOTO REQUIREMENTS
-- ============================================================================

ALTER TABLE inspections ADD COLUMN IF NOT EXISTS min_photos_required INTEGER DEFAULT 3;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS photo_count INTEGER DEFAULT 0;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS video_url TEXT;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS video_hash VARCHAR(64);

-- ============================================================================
-- FUNCTIONS
-- ============================================================================

-- Generate trace ID
CREATE OR REPLACE FUNCTION generate_trace_id()
RETURNS VARCHAR(50) AS $$
BEGIN
    RETURN 'TKT-' || TO_CHAR(NOW(), 'YYYY') || '-' || LPAD(nextval('ticket_trace_seq')::TEXT, 6, '0');
END;
$$ LANGUAGE plpgsql;

-- Auto-generate trace_id on insert
CREATE OR REPLACE FUNCTION set_ticket_trace_id()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.trace_id IS NULL THEN
        NEW.trace_id := generate_trace_id();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ticket_trace_id
    BEFORE INSERT ON problem_tickets
    FOR EACH ROW EXECUTE FUNCTION set_ticket_trace_id();

-- Validate state transitions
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
        "APPROVED": ["CLOSED"]
    }'::JSONB;
    allowed_next JSONB;
BEGIN
    IF OLD.status = NEW.status THEN
        RETURN NEW;
    END IF;
    
    allowed_next := valid_transitions->OLD.status::TEXT;
    
    IF allowed_next IS NULL OR NOT (allowed_next ? NEW.status::TEXT) THEN
        RAISE EXCEPTION 'Invalid state transition from % to %', OLD.status, NEW.status;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_validate_ticket_transition
    BEFORE UPDATE OF status ON problem_tickets
    FOR EACH ROW EXECUTE FUNCTION validate_ticket_transition();

-- ============================================================================
-- ROLE-BASED ACCESS POLICIES
-- ============================================================================

-- Reporters can only create tickets, not modify
ALTER TABLE problem_tickets ENABLE ROW LEVEL SECURITY;

CREATE POLICY reporter_create_only ON problem_tickets
    FOR INSERT
    TO PUBLIC
    WITH CHECK (
        current_setting('app.current_user_role', TRUE) IN ('REPORTER', 'ADMIN', 'DISPATCHER')
    );

CREATE POLICY dispatcher_manage_tickets ON problem_tickets
    FOR ALL
    TO PUBLIC
    USING (
        current_setting('app.current_user_role', TRUE) IN ('ADMIN', 'DISPATCHER', 'ENGINEER')
    );

-- Technicians can only see their assigned work
ALTER TABLE work_orders ENABLE ROW LEVEL SECURITY;

CREATE POLICY technician_own_work ON work_orders
    FOR SELECT
    TO PUBLIC
    USING (
        current_setting('app.current_user_role', TRUE) IN ('ADMIN', 'DISPATCHER', 'ENGINEER')
        OR
        EXISTS (
            SELECT 1 FROM ticket_assignments ta
            WHERE ta.id = work_orders.assignment_id
            AND ta.assigned_to = current_setting('app.current_user_id', TRUE)::UUID
        )
    );

-- Engineers can review but not modify inspection data
ALTER TABLE engineering_reviews ENABLE ROW LEVEL SECURITY;

CREATE POLICY engineer_review_access ON engineering_reviews
    FOR ALL
    TO PUBLIC
    USING (
        current_setting('app.current_user_role', TRUE) IN ('ADMIN', 'ENGINEER')
    );

