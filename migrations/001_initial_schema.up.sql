-- ============================================================================
-- Field Asset Inspection System - Initial Schema Migration (UP)
-- Version: 001
-- Description: Creates foundational schema with strict data integrity constraints
-- ============================================================================

-- ============================================================================
-- ENUMS
-- ============================================================================

-- Inspection lifecycle states: DRAFT -> COMPLETED -> SYNCED (one-way progression)
CREATE TYPE inspection_status AS ENUM ('DRAFT', 'COMPLETED', 'SYNCED');

-- Asset criticality for prioritization and SLA enforcement
CREATE TYPE criticality_level AS ENUM ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL');

-- User roles for RBAC enforcement
CREATE TYPE user_role AS ENUM ('ADMIN', 'TECHNICIAN');

-- ============================================================================
-- TABLES
-- ============================================================================

-- Users table: Authentication and authorization source of truth
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role user_role NOT NULL DEFAULT 'TECHNICIAN',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for login lookups (email is already unique, but explicit for clarity)
CREATE INDEX idx_users_email_active ON users(email) WHERE is_active = TRUE;

COMMENT ON TABLE users IS 'System users with role-based access control';
COMMENT ON COLUMN users.password_hash IS 'bcrypt or argon2 hashed password - never store plaintext';

-- ============================================================================

-- Assets table: Physical equipment/infrastructure being inspected
CREATE TABLE assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    serial_number VARCHAR(100) NOT NULL UNIQUE,
    name VARCHAR(255) NOT NULL,
    -- Storing lat/long as separate columns for query flexibility
    -- Alternative: PostGIS GEOGRAPHY type for advanced spatial queries
    location_lat DECIMAL(10, 8),  -- Latitude: -90 to +90
    location_lng DECIMAL(11, 8), -- Longitude: -180 to +180
    criticality criticality_level NOT NULL DEFAULT 'MEDIUM',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Ensures valid coordinate ranges if provided
    CONSTRAINT chk_valid_latitude CHECK (
        location_lat IS NULL OR (location_lat >= -90 AND location_lat <= 90)
    ),
    CONSTRAINT chk_valid_longitude CHECK (
        location_lng IS NULL OR (location_lng >= -180 AND location_lng <= 180)
    )
);

CREATE INDEX idx_assets_serial ON assets(serial_number);
CREATE INDEX idx_assets_criticality ON assets(criticality) WHERE is_active = TRUE;

COMMENT ON TABLE assets IS 'Physical field assets subject to inspection';
COMMENT ON COLUMN assets.serial_number IS 'Manufacturer or internal unique identifier';

-- ============================================================================

-- Inspections table: Core entity linking technicians to asset inspections
CREATE TABLE inspections (
    id UUID PRIMARY KEY,  -- Client-generated UUID for offline-first support
    asset_id UUID NOT NULL,
    technician_id UUID NOT NULL,
    
    -- Temporal fields with strict ordering constraints
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ,
    
    status inspection_status NOT NULL DEFAULT 'DRAFT',
    
    -- Location where inspection was submitted (may differ from asset location)
    submitted_location_lat DECIMAL(10, 8),
    submitted_location_lng DECIMAL(11, 8),
    
    -- Metadata for sync conflict resolution
    client_version VARCHAR(50),  -- Mobile app version for debugging
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Foreign Keys with explicit referential actions
    -- RESTRICT: Prevent deleting users/assets with inspection history (audit trail)
    CONSTRAINT fk_inspections_asset 
        FOREIGN KEY (asset_id) REFERENCES assets(id) ON DELETE RESTRICT,
    CONSTRAINT fk_inspections_technician 
        FOREIGN KEY (technician_id) REFERENCES users(id) ON DELETE RESTRICT,
    
    -- ========================================================================
    -- TEMPORAL CONSISTENCY CONSTRAINTS
    -- These prevent logically impossible states in the inspection lifecycle
    -- ========================================================================
    
    -- Ensures completed_at >= started_at (time travel is impossible)
    -- An inspection cannot be completed before it was started
    CONSTRAINT chk_completion_after_start CHECK (
        completed_at IS NULL OR completed_at >= started_at
    ),
    
    -- Ensures synced_at >= completed_at (sync happens after completion)
    -- Data cannot be synced to server before the inspection is finished
    CONSTRAINT chk_sync_after_completion CHECK (
        synced_at IS NULL OR (completed_at IS NOT NULL AND synced_at >= completed_at)
    ),
    
    -- Status consistency: COMPLETED/SYNCED requires completed_at timestamp
    CONSTRAINT chk_status_completion_consistency CHECK (
        (status = 'DRAFT') OR 
        (status IN ('COMPLETED', 'SYNCED') AND completed_at IS NOT NULL)
    ),
    
    -- Status consistency: SYNCED requires synced_at timestamp
    CONSTRAINT chk_status_sync_consistency CHECK (
        (status != 'SYNCED') OR (synced_at IS NOT NULL)
    ),
    
    -- Coordinate validation
    CONSTRAINT chk_submitted_latitude CHECK (
        submitted_location_lat IS NULL OR 
        (submitted_location_lat >= -90 AND submitted_location_lat <= 90)
    ),
    CONSTRAINT chk_submitted_longitude CHECK (
        submitted_location_lng IS NULL OR 
        (submitted_location_lng >= -180 AND submitted_location_lng <= 180)
    )
);

-- Performance indexes for common query patterns
CREATE INDEX idx_inspections_asset ON inspections(asset_id);
CREATE INDEX idx_inspections_technician ON inspections(technician_id);
CREATE INDEX idx_inspections_status ON inspections(status);
CREATE INDEX idx_inspections_started_at ON inspections(started_at DESC);

-- Composite index for technician dashboard queries
CREATE INDEX idx_inspections_technician_status ON inspections(technician_id, status);

COMMENT ON TABLE inspections IS 'Field inspection records with offline-first UUID generation';
COMMENT ON COLUMN inspections.id IS 'Client-generated UUID - enables offline creation';
COMMENT ON CONSTRAINT chk_completion_after_start ON inspections IS 'Temporal integrity: completion cannot precede start';
COMMENT ON CONSTRAINT chk_sync_after_completion ON inspections IS 'Temporal integrity: sync cannot precede completion';

-- ============================================================================

-- Inspection Items: Individual checklist items within an inspection
CREATE TABLE inspection_items (
    id UUID PRIMARY KEY,  -- Client-generated UUID for offline-first support
    inspection_id UUID NOT NULL,
    check_name VARCHAR(255) NOT NULL,
    is_pass BOOLEAN,  -- NULL = not yet evaluated
    notes TEXT,
    photo_url VARCHAR(2048),  -- S3/GCS presigned URL or CDN path
    sort_order INTEGER NOT NULL DEFAULT 0,  -- Preserve checklist ordering
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- CASCADE: Deleting an inspection removes all its items (atomic unit)
    CONSTRAINT fk_items_inspection 
        FOREIGN KEY (inspection_id) REFERENCES inspections(id) ON DELETE CASCADE
);

CREATE INDEX idx_inspection_items_inspection ON inspection_items(inspection_id);

COMMENT ON TABLE inspection_items IS 'Individual checklist items within an inspection';
COMMENT ON COLUMN inspection_items.is_pass IS 'NULL indicates item not yet evaluated';
COMMENT ON CONSTRAINT fk_items_inspection ON inspection_items IS 'CASCADE: items are atomic with parent inspection';

-- ============================================================================
-- ROW LEVEL SECURITY (RLS)
-- Enforces data isolation at the database level - defense in depth
-- ============================================================================

ALTER TABLE inspections ENABLE ROW LEVEL SECURITY;

-- Force RLS even for table owners (prevents accidental bypass)
ALTER TABLE inspections FORCE ROW LEVEL SECURITY;

-- Policy: Technicians can only see their own inspections
-- Assumes app sets current_setting('app.current_user_id') and ('app.current_user_role')
CREATE POLICY technician_own_inspections ON inspections
    FOR ALL
    TO PUBLIC
    USING (
        -- Admins see everything
        current_setting('app.current_user_role', TRUE) = 'ADMIN'
        OR
        -- Technicians see only their own records
        (
            current_setting('app.current_user_role', TRUE) = 'TECHNICIAN'
            AND technician_id = current_setting('app.current_user_id', TRUE)::UUID
        )
    )
    WITH CHECK (
        -- Same logic for INSERT/UPDATE operations
        current_setting('app.current_user_role', TRUE) = 'ADMIN'
        OR
        (
            current_setting('app.current_user_role', TRUE) = 'TECHNICIAN'
            AND technician_id = current_setting('app.current_user_id', TRUE)::UUID
        )
    );

COMMENT ON POLICY technician_own_inspections ON inspections IS 
    'RLS: Technicians access own records only; Admins access all';

-- ============================================================================
-- TRIGGER: Auto-update updated_at timestamp
-- ============================================================================

CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_assets_updated_at
    BEFORE UPDATE ON assets
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_inspections_updated_at
    BEFORE UPDATE ON inspections
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_inspection_items_updated_at
    BEFORE UPDATE ON inspection_items
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
