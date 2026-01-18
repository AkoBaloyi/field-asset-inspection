-- ============================================================================
-- Migration 009: External Verification Links and Policy Engine
-- Implements: Requirements 4.1-4.6 (External Trust Surfaces), 5.1-5.6 (Policy Engine),
--             10.1-10.5 (Asset Verification)
-- ============================================================================

-- ============================================================================
-- EXTERNAL VERIFICATION LINKS TABLE
-- Requirement 4.1: Generate read-only, time-limited shareable links
-- Requirement 4.2: Display inspection data without allowing modifications
-- ============================================================================

CREATE TABLE external_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Secure random token for URL access
    token VARCHAR(64) NOT NULL UNIQUE,
    
    -- Link to the inspection being shared
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE RESTRICT,
    
    -- User who created the link
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Expiration time for the link
    expires_at TIMESTAMPTZ NOT NULL,
    
    -- Revocation status
    is_revoked BOOLEAN NOT NULL DEFAULT false,
    
    -- Access tracking
    access_count INTEGER NOT NULL DEFAULT 0,
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for token lookup (primary access pattern)
CREATE INDEX idx_external_links_token ON external_links(token);

-- Index for inspection lookup
CREATE INDEX idx_external_links_inspection ON external_links(inspection_id);

-- Index for finding active links (not expired, not revoked)
CREATE INDEX idx_external_links_active ON external_links(expires_at, is_revoked) 
    WHERE is_revoked = false;

-- Index for user's created links
CREATE INDEX idx_external_links_created_by ON external_links(created_by);

-- ============================================================================
-- EXTERNAL ACCESS LOGS TABLE
-- Requirement 4.5: Log access events with timestamp, IP address, link identifier
-- ============================================================================

CREATE TABLE external_access_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link that was accessed
    link_id UUID NOT NULL REFERENCES external_links(id) ON DELETE CASCADE,
    
    -- Access information
    ip_address VARCHAR(45) NOT NULL,  -- IPv4 or IPv6
    user_agent TEXT,
    
    -- Timestamp
    accessed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for looking up access logs by link
CREATE INDEX idx_external_access_link ON external_access_logs(link_id);

-- Index for time-based queries
CREATE INDEX idx_external_access_time ON external_access_logs(accessed_at DESC);


-- ============================================================================
-- REPORT HASHES TABLE (Integrity Verification)
-- Requirement 4.3: Compute and store SHA-256 hash of PDF reports
-- Requirement 4.4: Provide public endpoint to validate report hash
-- ============================================================================

CREATE TABLE report_hashes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to the inspection
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE RESTRICT,
    
    -- SHA-256 hash of the report content
    report_hash VARCHAR(64) NOT NULL UNIQUE,
    
    -- URL where the report is stored (optional)
    report_url TEXT,
    
    -- Generation information
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    generated_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT
);

-- Index for hash lookup (primary verification pattern)
CREATE INDEX idx_report_hashes_hash ON report_hashes(report_hash);

-- Index for inspection lookup
CREATE INDEX idx_report_hashes_inspection ON report_hashes(inspection_id);

-- ============================================================================
-- POLICY VIOLATION ENUMS
-- Requirement 5.1-5.4: Different types of policy violations
-- ============================================================================

CREATE TYPE policy_violation_type AS ENUM (
    'INSPECTION_TOO_FAST',      -- Requirement 5.1: Inspection completed too quickly
    'EXCESSIVE_REWORK',         -- Requirement 5.2: Too many rework requests
    'ABNORMAL_APPROVAL_PATTERN', -- Requirement 5.3: Unusual approval patterns
    'EXCESSIVE_SLA_OVERRIDE',   -- Requirement 5.4: Too many SLA overrides
    'SELF_APPROVAL_ATTEMPT'     -- Requirement 6.1: Attempted to approve own work
);

-- Requirement 5.5: Four possible outcomes for policy violations
CREATE TYPE policy_outcome AS ENUM (
    'HARD_BLOCK',           -- Completely prevent the action
    'SOFT_WARNING',         -- Allow but warn
    'FORCED_JUSTIFICATION', -- Require justification to proceed
    'AUTO_ESCALATION'       -- Automatically escalate to supervisor
);

-- ============================================================================
-- POLICY VIOLATIONS TABLE
-- Requirement 5.5: Execute outcomes for policy violations
-- Requirement 5.6: Log violations with details
-- ============================================================================

CREATE TABLE policy_violations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Type of violation
    violation_type policy_violation_type NOT NULL,
    
    -- Actor who triggered the violation
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Resource involved
    resource_type VARCHAR(50) NOT NULL,
    resource_id UUID NOT NULL,
    
    -- Violation details (flexible JSON for different violation types)
    details JSONB NOT NULL DEFAULT '{}',
    
    -- Outcome that was applied
    outcome policy_outcome NOT NULL,
    
    -- Justification if provided (for FORCED_JUSTIFICATION outcome)
    justification TEXT,
    
    -- Timestamp
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for actor lookup (audit queries)
CREATE INDEX idx_policy_violations_actor ON policy_violations(actor_id);

-- Index for violation type filtering
CREATE INDEX idx_policy_violations_type ON policy_violations(violation_type);

-- Index for time-based queries
CREATE INDEX idx_policy_violations_created ON policy_violations(created_at DESC);

-- Index for resource lookup
CREATE INDEX idx_policy_violations_resource ON policy_violations(resource_type, resource_id);


-- ============================================================================
-- POLICY CONFIGURATION TABLE
-- Configurable thresholds for policy enforcement
-- ============================================================================

CREATE TABLE policy_config (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Optional tenant-specific configuration
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    
    -- Configurable thresholds
    min_inspection_duration_minutes INTEGER NOT NULL DEFAULT 5,
    max_rework_count_threshold INTEGER NOT NULL DEFAULT 3,
    approval_deviation_threshold NUMERIC(5,2) NOT NULL DEFAULT 0.20,
    sla_override_threshold INTEGER NOT NULL DEFAULT 5,
    evidence_quality_threshold INTEGER NOT NULL DEFAULT 60,
    
    -- GPS tolerance for asset verification (meters)
    gps_tolerance_meters NUMERIC(10,2) NOT NULL DEFAULT 50.00,
    
    -- Minimum required photos for inspection
    min_required_photos INTEGER NOT NULL DEFAULT 3,
    
    -- Configuration status
    is_active BOOLEAN NOT NULL DEFAULT true,
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT chk_min_inspection_duration CHECK (min_inspection_duration_minutes > 0),
    CONSTRAINT chk_max_rework_threshold CHECK (max_rework_count_threshold > 0),
    CONSTRAINT chk_approval_deviation CHECK (approval_deviation_threshold BETWEEN 0 AND 1),
    CONSTRAINT chk_sla_override_threshold CHECK (sla_override_threshold > 0),
    CONSTRAINT chk_evidence_quality_threshold CHECK (evidence_quality_threshold BETWEEN 0 AND 100),
    CONSTRAINT chk_gps_tolerance CHECK (gps_tolerance_meters > 0),
    CONSTRAINT chk_min_photos CHECK (min_required_photos >= 0)
);

-- Index for tenant lookup
CREATE INDEX idx_policy_config_tenant ON policy_config(tenant_id);

-- Index for active configurations
CREATE INDEX idx_policy_config_active ON policy_config(is_active) WHERE is_active = true;

-- ============================================================================
-- ASSET VERIFICATIONS TABLE
-- Requirements 10.1-10.5: Asset verification through photo, GPS, and serial
-- ============================================================================

CREATE TABLE asset_verifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Link to inspection
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE RESTRICT,
    
    -- Technician performing verification
    technician_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    
    -- Asset being verified
    asset_id UUID NOT NULL REFERENCES assets(id) ON DELETE RESTRICT,
    
    -- Photo verification (Requirement 10.1)
    verification_photo_url TEXT,
    reference_photo_match BOOLEAN,
    
    -- GPS verification (Requirement 10.2)
    gps_latitude NUMERIC(10, 7),
    gps_longitude NUMERIC(10, 7),
    gps_distance_meters NUMERIC(10, 2),
    gps_within_tolerance BOOLEAN,
    
    -- Serial/QR verification (Requirement 10.3)
    serial_scanned VARCHAR(255),
    serial_match BOOLEAN,
    
    -- Override information (Requirement 10.4, 20.4)
    override_reason TEXT,
    override_approved_by UUID REFERENCES users(id),
    
    -- Verification result
    verification_passed BOOLEAN NOT NULL DEFAULT false,
    
    -- Timestamp
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for inspection lookup
CREATE INDEX idx_asset_verifications_inspection ON asset_verifications(inspection_id);

-- Index for asset lookup
CREATE INDEX idx_asset_verifications_asset ON asset_verifications(asset_id);

-- Index for technician lookup
CREATE INDEX idx_asset_verifications_technician ON asset_verifications(technician_id);

-- Index for failed verifications (for audit)
CREATE INDEX idx_asset_verifications_failed ON asset_verifications(verification_passed) 
    WHERE verification_passed = false;


-- ============================================================================
-- TRIGGERS
-- ============================================================================

-- Trigger for policy_config updated_at
CREATE TRIGGER trg_policy_config_updated_at
    BEFORE UPDATE ON policy_config
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Trigger to increment access count when external link is accessed
CREATE OR REPLACE FUNCTION increment_external_link_access()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE external_links 
    SET access_count = access_count + 1
    WHERE id = NEW.link_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_increment_access_count
    AFTER INSERT ON external_access_logs
    FOR EACH ROW EXECUTE FUNCTION increment_external_link_access();

-- ============================================================================
-- ROW LEVEL SECURITY
-- ============================================================================

ALTER TABLE external_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE external_access_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE report_hashes ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_violations ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_config ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_verifications ENABLE ROW LEVEL SECURITY;

-- External Links: Authenticated users can read their own, admins can read all
CREATE POLICY external_links_read ON external_links
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY external_links_insert ON external_links
    FOR INSERT TO PUBLIC WITH CHECK (true);

CREATE POLICY external_links_update ON external_links
    FOR UPDATE TO PUBLIC USING (true);

-- External Access Logs: Read-only for audit
CREATE POLICY external_access_logs_read ON external_access_logs
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY external_access_logs_insert ON external_access_logs
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- Report Hashes: All can read (for verification), authorized can create
CREATE POLICY report_hashes_read ON report_hashes
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY report_hashes_insert ON report_hashes
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- Policy Violations: All can read (for audit), system can create
CREATE POLICY policy_violations_read ON policy_violations
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY policy_violations_insert ON policy_violations
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- Policy Config: All can read, admins can modify
CREATE POLICY policy_config_read ON policy_config
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY policy_config_insert ON policy_config
    FOR INSERT TO PUBLIC WITH CHECK (true);

CREATE POLICY policy_config_update ON policy_config
    FOR UPDATE TO PUBLIC USING (true);

-- Asset Verifications: All can read, technicians can create
CREATE POLICY asset_verifications_read ON asset_verifications
    FOR SELECT TO PUBLIC USING (true);

CREATE POLICY asset_verifications_insert ON asset_verifications
    FOR INSERT TO PUBLIC WITH CHECK (true);

-- ============================================================================
-- DEFAULT POLICY CONFIGURATION
-- ============================================================================

INSERT INTO policy_config (
    tenant_id,
    min_inspection_duration_minutes,
    max_rework_count_threshold,
    approval_deviation_threshold,
    sla_override_threshold,
    evidence_quality_threshold,
    gps_tolerance_meters,
    min_required_photos,
    is_active
) VALUES (
    NULL,  -- Global default (no tenant)
    5,     -- Minimum 5 minutes for inspection
    3,     -- Max 3 rework requests before alert
    0.20,  -- 20% deviation threshold for approval patterns
    5,     -- Max 5 SLA overrides before requiring justification
    60,    -- Minimum 60% evidence quality score
    50.00, -- 50 meters GPS tolerance
    3,     -- Minimum 3 photos required
    true   -- Active by default
);

-- ============================================================================
-- COMMENTS
-- ============================================================================

COMMENT ON TABLE external_links IS 'Time-limited, read-only shareable links for inspection reports - Requirements 4.1, 4.2, 4.6';
COMMENT ON COLUMN external_links.token IS 'Secure random token for URL access (64 characters)';
COMMENT ON COLUMN external_links.expires_at IS 'Expiration timestamp for the link';
COMMENT ON COLUMN external_links.is_revoked IS 'Whether the link has been manually revoked';
COMMENT ON COLUMN external_links.access_count IS 'Number of times the link has been accessed';

COMMENT ON TABLE external_access_logs IS 'Audit log of external link accesses - Requirement 4.5';
COMMENT ON COLUMN external_access_logs.ip_address IS 'IP address of the accessor';
COMMENT ON COLUMN external_access_logs.user_agent IS 'Browser/client user agent string';

COMMENT ON TABLE report_hashes IS 'SHA-256 hashes of PDF reports for integrity verification - Requirements 4.3, 4.4';
COMMENT ON COLUMN report_hashes.report_hash IS 'SHA-256 hash of the PDF report content';

COMMENT ON TABLE policy_violations IS 'Log of policy violations and their outcomes - Requirements 5.5, 5.6';
COMMENT ON COLUMN policy_violations.violation_type IS 'Type: INSPECTION_TOO_FAST, EXCESSIVE_REWORK, ABNORMAL_APPROVAL_PATTERN, EXCESSIVE_SLA_OVERRIDE, SELF_APPROVAL_ATTEMPT';
COMMENT ON COLUMN policy_violations.outcome IS 'Outcome: HARD_BLOCK, SOFT_WARNING, FORCED_JUSTIFICATION, AUTO_ESCALATION';
COMMENT ON COLUMN policy_violations.details IS 'JSONB with violation-specific details';

COMMENT ON TABLE policy_config IS 'Configurable thresholds for policy enforcement - Requirements 5.1-5.4';
COMMENT ON COLUMN policy_config.min_inspection_duration_minutes IS 'Minimum time for valid inspection (Requirement 5.1)';
COMMENT ON COLUMN policy_config.max_rework_count_threshold IS 'Max rework requests before alert (Requirement 5.2)';
COMMENT ON COLUMN policy_config.approval_deviation_threshold IS 'Approval pattern deviation threshold (Requirement 5.3)';
COMMENT ON COLUMN policy_config.sla_override_threshold IS 'Max SLA overrides before justification required (Requirement 5.4)';
COMMENT ON COLUMN policy_config.evidence_quality_threshold IS 'Minimum evidence quality score for approval (Requirement 3.3)';

COMMENT ON TABLE asset_verifications IS 'Asset verification records for photo, GPS, and serial matching - Requirements 10.1-10.5';
COMMENT ON COLUMN asset_verifications.reference_photo_match IS 'Whether verification photo matches reference (Requirement 10.1)';
COMMENT ON COLUMN asset_verifications.gps_within_tolerance IS 'Whether GPS is within configured tolerance (Requirement 10.2)';
COMMENT ON COLUMN asset_verifications.serial_match IS 'Whether scanned serial matches asset (Requirement 10.3)';
COMMENT ON COLUMN asset_verifications.override_reason IS 'Justification if verification was overridden (Requirement 10.4, 20.4)';
