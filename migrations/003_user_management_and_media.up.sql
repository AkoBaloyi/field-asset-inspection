-- ============================================================================
-- Migration 003: User Management, Media Upload, Password Reset
-- Enterprise-grade user administration and evidence capture
-- ============================================================================

-- ============================================================================
-- USER MANAGEMENT ENHANCEMENTS
-- ============================================================================

-- Add deactivation tracking to users
ALTER TABLE users 
    ADD COLUMN deactivated_at TIMESTAMPTZ,
    ADD COLUMN deactivated_by UUID REFERENCES users(id),
    ADD COLUMN last_login_at TIMESTAMPTZ,
    ADD COLUMN failed_login_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN locked_until TIMESTAMPTZ;

-- Constraint: deactivated_at requires is_active = false
ALTER TABLE users ADD CONSTRAINT chk_deactivation_consistency 
    CHECK ((is_active = TRUE AND deactivated_at IS NULL) OR (is_active = FALSE));

COMMENT ON COLUMN users.deactivated_at IS 'Timestamp when user was deactivated (soft delete)';
COMMENT ON COLUMN users.deactivated_by IS 'Admin who deactivated this user';
COMMENT ON COLUMN users.failed_login_attempts IS 'Counter for progressive lockout';
COMMENT ON COLUMN users.locked_until IS 'Account locked until this time after failed attempts';

-- ============================================================================
-- PASSWORD RESET TOKENS
-- ============================================================================

CREATE TABLE password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL,  -- SHA-256 of the actual token
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Token can only be used once
    CONSTRAINT chk_token_single_use CHECK (used_at IS NULL OR used_at <= expires_at)
);

CREATE INDEX idx_reset_tokens_user ON password_reset_tokens(user_id);
CREATE INDEX idx_reset_tokens_hash ON password_reset_tokens(token_hash) WHERE used_at IS NULL;

-- Auto-cleanup expired tokens (run via cron or pg_cron)
CREATE INDEX idx_reset_tokens_expires ON password_reset_tokens(expires_at) WHERE used_at IS NULL;

COMMENT ON TABLE password_reset_tokens IS 'One-time password reset tokens with expiration';
COMMENT ON COLUMN password_reset_tokens.token_hash IS 'SHA-256 hash - never store raw token';

-- ============================================================================
-- MEDIA UPLOAD (S3 Presigned URL Flow)
-- ============================================================================

CREATE TYPE media_upload_status AS ENUM ('PENDING', 'CONFIRMED', 'EXPIRED', 'FAILED');

-- Media records - created before upload, confirmed after
CREATE TABLE media_uploads (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Ownership
    inspection_id UUID REFERENCES inspections(id) ON DELETE SET NULL,
    item_id UUID REFERENCES inspection_items(id) ON DELETE SET NULL,
    uploaded_by UUID NOT NULL REFERENCES users(id),
    
    -- File metadata (known at presign time)
    file_name VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    file_size_bytes BIGINT,  -- Declared size, verified on confirm
    
    -- S3 location
    s3_bucket VARCHAR(255) NOT NULL,
    s3_key VARCHAR(1024) NOT NULL UNIQUE,
    
    -- Upload lifecycle
    status media_upload_status NOT NULL DEFAULT 'PENDING',
    presigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    presign_expires_at TIMESTAMPTZ NOT NULL,
    confirmed_at TIMESTAMPTZ,
    
    -- Integrity verification
    content_hash VARCHAR(64),  -- SHA-256 from S3 ETag or client
    
    -- Capture context (for evidence chain)
    captured_at TIMESTAMPTZ,
    captured_lat DECIMAL(10, 8),
    captured_lng DECIMAL(11, 8),
    device_id VARCHAR(255),
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Coordinates validation
    CONSTRAINT chk_media_coords CHECK (
        (captured_lat IS NULL AND captured_lng IS NULL) OR
        (captured_lat BETWEEN -90 AND 90 AND captured_lng BETWEEN -180 AND 180)
    ),
    
    -- Status consistency
    CONSTRAINT chk_media_confirmed CHECK (
        status != 'CONFIRMED' OR confirmed_at IS NOT NULL
    )
);

CREATE INDEX idx_media_inspection ON media_uploads(inspection_id) WHERE status = 'CONFIRMED';
CREATE INDEX idx_media_item ON media_uploads(item_id) WHERE status = 'CONFIRMED';
CREATE INDEX idx_media_pending ON media_uploads(presign_expires_at) WHERE status = 'PENDING';
CREATE INDEX idx_media_uploader ON media_uploads(uploaded_by);

-- Prevent modification of confirmed media (immutability)
CREATE OR REPLACE FUNCTION prevent_confirmed_media_modification()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status = 'CONFIRMED' AND NEW.status != OLD.status THEN
        RAISE EXCEPTION 'Confirmed media records are immutable';
    END IF;
    IF OLD.status = 'CONFIRMED' AND (
        NEW.s3_key != OLD.s3_key OR
        NEW.content_hash != OLD.content_hash OR
        NEW.inspection_id != OLD.inspection_id
    ) THEN
        RAISE EXCEPTION 'Confirmed media records are immutable';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_media_immutable
    BEFORE UPDATE ON media_uploads
    FOR EACH ROW EXECUTE FUNCTION prevent_confirmed_media_modification();

COMMENT ON TABLE media_uploads IS 'Photo/video evidence with S3 presigned URL workflow';
COMMENT ON COLUMN media_uploads.s3_key IS 'Full S3 object key - immutable after confirmation';

-- ============================================================================
-- INSPECTION ENHANCEMENTS FOR WEB ADMIN
-- ============================================================================

-- Add created_by to track who initiated the inspection (may differ from technician)
ALTER TABLE inspections 
    ADD COLUMN created_by UUID REFERENCES users(id),
    ADD COLUMN last_modified_by UUID REFERENCES users(id);

COMMENT ON COLUMN inspections.created_by IS 'User who created the inspection (admin or technician)';
COMMENT ON COLUMN inspections.last_modified_by IS 'Last user to modify (for audit trail)';

-- ============================================================================
-- AUDIT LOG ENHANCEMENTS
-- ============================================================================

-- Add new audit actions
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'USER_DEACTIVATE';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'USER_REACTIVATE';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'PASSWORD_RESET_REQUEST';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'PASSWORD_RESET_COMPLETE';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'MEDIA_PRESIGN';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'MEDIA_CONFIRM';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'LOGIN_FAILED';
ALTER TYPE audit_action ADD VALUE IF NOT EXISTS 'ACCOUNT_LOCKED';

-- ============================================================================
-- VIEW: User Management Dashboard
-- ============================================================================

CREATE VIEW v_user_management AS
SELECT 
    u.id,
    u.email,
    u.role,
    u.is_active,
    u.created_at,
    u.last_login_at,
    u.deactivated_at,
    deactivator.email AS deactivated_by_email,
    u.failed_login_attempts,
    u.locked_until,
    COUNT(DISTINCT i.id) AS total_inspections,
    COUNT(DISTINCT CASE WHEN i.completed_at > NOW() - INTERVAL '30 days' THEN i.id END) AS inspections_last_30_days
FROM users u
LEFT JOIN users deactivator ON u.deactivated_by = deactivator.id
LEFT JOIN inspections i ON u.id = i.technician_id
GROUP BY u.id, u.email, u.role, u.is_active, u.created_at, u.last_login_at,
         u.deactivated_at, deactivator.email, u.failed_login_attempts, u.locked_until;

COMMENT ON VIEW v_user_management IS 'Admin view for user management with activity metrics';

-- ============================================================================
-- VIEW: Media per Inspection (for completeness metrics)
-- ============================================================================

CREATE VIEW v_inspection_media_stats AS
SELECT 
    i.id AS inspection_id,
    i.status,
    COUNT(m.id) FILTER (WHERE m.status = 'CONFIRMED') AS confirmed_media_count,
    COUNT(m.id) FILTER (WHERE m.status = 'PENDING') AS pending_media_count,
    SUM(m.file_size_bytes) FILTER (WHERE m.status = 'CONFIRMED') AS total_media_bytes,
    COUNT(DISTINCT ii.id) AS total_items,
    COUNT(DISTINCT ii.id) FILTER (WHERE ii.is_pass IS NOT NULL) AS evaluated_items,
    COUNT(DISTINCT m.item_id) FILTER (WHERE m.status = 'CONFIRMED') AS items_with_photos
FROM inspections i
LEFT JOIN inspection_items ii ON i.id = ii.inspection_id
LEFT JOIN media_uploads m ON i.id = m.inspection_id
GROUP BY i.id, i.status;

COMMENT ON VIEW v_inspection_media_stats IS 'Inspection completeness including media evidence';
