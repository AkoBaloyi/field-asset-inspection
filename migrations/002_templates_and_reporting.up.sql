-- ============================================================================
-- Migration 002: Templates, Reporting, Audit Log, Evidence
-- Business-critical features for enterprise readiness
-- ============================================================================

-- ============================================================================
-- INSPECTION TEMPLATES (Dynamic Checklists)
-- ============================================================================

-- Template status lifecycle
CREATE TYPE template_status AS ENUM ('DRAFT', 'ACTIVE', 'ARCHIVED');

-- Master template definition
CREATE TABLE inspection_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    description TEXT,
    asset_type VARCHAR(100),  -- Optional: link to asset categories
    criticality criticality_level NOT NULL DEFAULT 'MEDIUM',
    status template_status NOT NULL DEFAULT 'DRAFT',
    version INTEGER NOT NULL DEFAULT 1,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Only one active version per template name
    CONSTRAINT uq_active_template UNIQUE (name, version)
);

CREATE INDEX idx_templates_status ON inspection_templates(status);
CREATE INDEX idx_templates_asset_type ON inspection_templates(asset_type);

COMMENT ON TABLE inspection_templates IS 'Reusable inspection checklists that can be versioned';

-- Template checklist items
CREATE TABLE template_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL REFERENCES inspection_templates(id) ON DELETE CASCADE,
    check_name VARCHAR(255) NOT NULL,
    description TEXT,
    is_required BOOLEAN NOT NULL DEFAULT TRUE,
    requires_photo BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_template_items_template ON template_items(template_id);

COMMENT ON TABLE template_items IS 'Individual checklist items within a template';

-- Link inspections to templates (frozen at creation time)
ALTER TABLE inspections 
    ADD COLUMN template_id UUID REFERENCES inspection_templates(id),
    ADD COLUMN template_version INTEGER;

COMMENT ON COLUMN inspections.template_id IS 'Template used for this inspection (frozen at start)';
COMMENT ON COLUMN inspections.template_version IS 'Template version at time of inspection (immutable)';

-- ============================================================================
-- EVIDENCE CAPTURE (Photos, GPS, Signatures)
-- ============================================================================

CREATE TYPE media_type AS ENUM ('PHOTO', 'SIGNATURE', 'DOCUMENT');

-- Media attachments for inspection items
CREATE TABLE inspection_media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inspection_id UUID NOT NULL REFERENCES inspections(id) ON DELETE CASCADE,
    item_id UUID REFERENCES inspection_items(id) ON DELETE CASCADE,  -- NULL = inspection-level
    media_type media_type NOT NULL,
    file_url VARCHAR(2048),  -- S3/GCS URL after upload
    file_hash VARCHAR(64),   -- SHA-256 for tamper detection
    file_size_bytes INTEGER,
    mime_type VARCHAR(100),
    captured_at TIMESTAMPTZ NOT NULL,
    captured_lat DECIMAL(10, 8),
    captured_lng DECIMAL(11, 8),
    uploaded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    CONSTRAINT chk_media_coords CHECK (
        (captured_lat IS NULL AND captured_lng IS NULL) OR
        (captured_lat BETWEEN -90 AND 90 AND captured_lng BETWEEN -180 AND 180)
    )
);

CREATE INDEX idx_media_inspection ON inspection_media(inspection_id);
CREATE INDEX idx_media_item ON inspection_media(item_id);

COMMENT ON TABLE inspection_media IS 'Photos, signatures, and documents attached to inspections';
COMMENT ON COLUMN inspection_media.file_hash IS 'SHA-256 hash for tamper detection and deduplication';

-- ============================================================================
-- AUDIT LOG (Immutable, Append-Only)
-- ============================================================================

CREATE TYPE audit_action AS ENUM (
    'LOGIN', 'LOGOUT', 'TOKEN_REFRESH',
    'INSPECTION_CREATE', 'INSPECTION_UPDATE', 'INSPECTION_SYNC',
    'TEMPLATE_CREATE', 'TEMPLATE_UPDATE', 'TEMPLATE_ARCHIVE',
    'USER_CREATE', 'USER_UPDATE', 'USER_DEACTIVATE',
    'ASSET_CREATE', 'ASSET_UPDATE'
);

CREATE TABLE audit_log (
    id BIGSERIAL PRIMARY KEY,
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_id UUID REFERENCES users(id),
    action audit_action NOT NULL,
    resource_type VARCHAR(50) NOT NULL,  -- 'inspection', 'user', 'asset', etc.
    resource_id UUID,
    old_values JSONB,  -- Previous state (for updates)
    new_values JSONB,  -- New state
    ip_address INET,
    user_agent VARCHAR(500),
    correlation_id VARCHAR(36),  -- Request tracing
    metadata JSONB  -- Additional context
);

-- Partition by month for performance (optional, shown as comment)
-- CREATE TABLE audit_log (...) PARTITION BY RANGE (timestamp);

CREATE INDEX idx_audit_timestamp ON audit_log(timestamp DESC);
CREATE INDEX idx_audit_user ON audit_log(user_id);
CREATE INDEX idx_audit_resource ON audit_log(resource_type, resource_id);
CREATE INDEX idx_audit_action ON audit_log(action);
CREATE INDEX idx_audit_correlation ON audit_log(correlation_id);

-- Prevent updates/deletes on audit log
CREATE OR REPLACE FUNCTION prevent_audit_modification()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'Audit log is immutable. Updates and deletes are not allowed.';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_immutable
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION prevent_audit_modification();

COMMENT ON TABLE audit_log IS 'Immutable audit trail for compliance and debugging';

-- ============================================================================
-- REPORTING VIEWS (Manager Dashboard)
-- ============================================================================

-- Asset health overview
CREATE VIEW v_asset_health AS
SELECT 
    a.id AS asset_id,
    a.serial_number,
    a.name AS asset_name,
    a.criticality,
    a.is_active,
    COUNT(i.id) AS total_inspections,
    MAX(i.completed_at) AS last_inspection_at,
    COUNT(CASE WHEN i.status = 'SYNCED' AND i.completed_at > NOW() - INTERVAL '30 days' THEN 1 END) AS inspections_last_30_days,
    COUNT(CASE WHEN ii.is_pass = FALSE THEN 1 END) AS failed_checks_total
FROM assets a
LEFT JOIN inspections i ON a.id = i.asset_id
LEFT JOIN inspection_items ii ON i.id = ii.inspection_id
GROUP BY a.id, a.serial_number, a.name, a.criticality, a.is_active;

COMMENT ON VIEW v_asset_health IS 'Dashboard view: Asset inspection status and health metrics';

-- Technician performance
CREATE VIEW v_technician_performance AS
SELECT 
    u.id AS technician_id,
    u.email,
    u.role,
    COUNT(i.id) AS total_inspections,
    COUNT(CASE WHEN i.status = 'SYNCED' THEN 1 END) AS synced_inspections,
    COUNT(CASE WHEN i.status = 'COMPLETED' AND i.synced_at IS NULL THEN 1 END) AS pending_sync,
    AVG(EXTRACT(EPOCH FROM (i.completed_at - i.started_at)) / 60)::NUMERIC(10,2) AS avg_duration_minutes,
    COUNT(CASE WHEN i.completed_at > NOW() - INTERVAL '7 days' THEN 1 END) AS inspections_last_7_days,
    MAX(i.completed_at) AS last_inspection_at
FROM users u
LEFT JOIN inspections i ON u.id = i.technician_id
WHERE u.role = 'TECHNICIAN'
GROUP BY u.id, u.email, u.role;

COMMENT ON VIEW v_technician_performance IS 'Dashboard view: Technician productivity metrics';

-- Inspection summary for reporting
CREATE VIEW v_inspection_summary AS
SELECT 
    i.id AS inspection_id,
    i.status,
    i.started_at,
    i.completed_at,
    i.synced_at,
    EXTRACT(EPOCH FROM (i.completed_at - i.started_at)) / 60 AS duration_minutes,
    a.serial_number AS asset_serial,
    a.name AS asset_name,
    a.criticality AS asset_criticality,
    u.email AS technician_email,
    t.name AS template_name,
    COUNT(ii.id) AS total_items,
    COUNT(CASE WHEN ii.is_pass = TRUE THEN 1 END) AS passed_items,
    COUNT(CASE WHEN ii.is_pass = FALSE THEN 1 END) AS failed_items,
    COUNT(CASE WHEN ii.is_pass IS NULL THEN 1 END) AS pending_items
FROM inspections i
JOIN assets a ON i.asset_id = a.id
JOIN users u ON i.technician_id = u.id
LEFT JOIN inspection_templates t ON i.template_id = t.id
LEFT JOIN inspection_items ii ON i.id = ii.inspection_id
GROUP BY i.id, i.status, i.started_at, i.completed_at, i.synced_at,
         a.serial_number, a.name, a.criticality, u.email, t.name;

COMMENT ON VIEW v_inspection_summary IS 'Dashboard view: Detailed inspection data for reports';

-- ============================================================================
-- VERSIONED RECORDS (Conflict Resolution)
-- ============================================================================

-- Add version column for optimistic locking
ALTER TABLE inspections ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

COMMENT ON COLUMN inspections.version IS 'Optimistic locking version for conflict detection';

-- ============================================================================
-- SLA TRACKING
-- ============================================================================

-- Add SLA fields to assets
ALTER TABLE assets 
    ADD COLUMN inspection_interval_days INTEGER DEFAULT 30,
    ADD COLUMN last_inspection_at TIMESTAMPTZ,
    ADD COLUMN next_inspection_due TIMESTAMPTZ;

COMMENT ON COLUMN assets.inspection_interval_days IS 'Required inspection frequency in days';
COMMENT ON COLUMN assets.next_inspection_due IS 'Calculated due date for next inspection';

-- Function to update asset inspection dates
CREATE OR REPLACE FUNCTION update_asset_inspection_dates()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status = 'SYNCED' AND OLD.status != 'SYNCED' THEN
        UPDATE assets 
        SET 
            last_inspection_at = NEW.completed_at,
            next_inspection_due = NEW.completed_at + (inspection_interval_days || ' days')::INTERVAL
        WHERE id = NEW.asset_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_asset_inspection
    AFTER UPDATE ON inspections
    FOR EACH ROW EXECUTE FUNCTION update_asset_inspection_dates();

-- View for overdue inspections (SLA violations)
CREATE VIEW v_overdue_inspections AS
SELECT 
    a.id AS asset_id,
    a.serial_number,
    a.name AS asset_name,
    a.criticality,
    a.last_inspection_at,
    a.next_inspection_due,
    NOW() - a.next_inspection_due AS overdue_by,
    EXTRACT(DAY FROM NOW() - a.next_inspection_due) AS days_overdue
FROM assets a
WHERE a.is_active = TRUE
  AND a.next_inspection_due < NOW()
ORDER BY a.criticality DESC, a.next_inspection_due ASC;

COMMENT ON VIEW v_overdue_inspections IS 'Dashboard view: Assets with overdue inspections (SLA violations)';
