-- Migration 005: Trust & Intelligence Layer
-- Phase 4: System of Trust - Tamper Detection, Trust Scoring, Multi-Tenant

-- ============================================================================
-- MULTI-TENANT FOUNDATION
-- ============================================================================

-- Add tenant_id to all major tables (nullable for backward compatibility)
ALTER TABLE users ADD COLUMN IF NOT EXISTS tenant_id UUID;
ALTER TABLE assets ADD COLUMN IF NOT EXISTS tenant_id UUID;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS tenant_id UUID;
ALTER TABLE inspection_templates ADD COLUMN IF NOT EXISTS tenant_id UUID;

-- Tenants table
CREATE TABLE IF NOT EXISTS tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,
    settings JSONB DEFAULT '{}',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Default tenant for existing data
INSERT INTO tenants (id, name, slug) 
VALUES ('00000000-0000-0000-0000-000000000001', 'Default', 'default')
ON CONFLICT (slug) DO NOTHING;

-- Update existing records to default tenant
UPDATE users SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE assets SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE inspections SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;
UPDATE inspection_templates SET tenant_id = '00000000-0000-0000-0000-000000000001' WHERE tenant_id IS NULL;

-- Indexes for tenant isolation
CREATE INDEX IF NOT EXISTS idx_users_tenant ON users(tenant_id);
CREATE INDEX IF NOT EXISTS idx_assets_tenant ON assets(tenant_id);
CREATE INDEX IF NOT EXISTS idx_inspections_tenant ON inspections(tenant_id);
CREATE INDEX IF NOT EXISTS idx_templates_tenant ON inspection_templates(tenant_id);

-- ============================================================================
-- INSPECTION INTEGRITY (Hash Chaining)
-- ============================================================================

-- Add integrity fields to inspections
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS content_hash VARCHAR(64);
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS previous_hash VARCHAR(64);
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS chain_sequence INTEGER;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS client_signature TEXT;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS integrity_verified BOOLEAN DEFAULT false;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS integrity_flags JSONB DEFAULT '[]';

-- Index for chain verification
CREATE INDEX IF NOT EXISTS idx_inspections_chain ON inspections(asset_id, chain_sequence);
CREATE INDEX IF NOT EXISTS idx_inspections_hash ON inspections(content_hash);

-- ============================================================================
-- DEVICE FINGERPRINTING & CLIENT TRUST
-- ============================================================================

CREATE TABLE IF NOT EXISTS device_registrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    device_fingerprint VARCHAR(64) NOT NULL,
    device_name VARCHAR(255),
    device_model VARCHAR(255),
    os_version VARCHAR(50),
    app_version VARCHAR(20),
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    is_trusted BOOLEAN NOT NULL DEFAULT false,
    trust_score INTEGER NOT NULL DEFAULT 50, -- 0-100
    flags JSONB DEFAULT '[]',
    
    UNIQUE(user_id, device_fingerprint)
);

CREATE INDEX idx_device_user ON device_registrations(user_id);
CREATE INDEX idx_device_fingerprint ON device_registrations(device_fingerprint);

-- ============================================================================
-- SYNC ANOMALY DETECTION
-- ============================================================================

CREATE TABLE IF NOT EXISTS sync_patterns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    date DATE NOT NULL,
    sync_count INTEGER NOT NULL DEFAULT 0,
    inspection_count INTEGER NOT NULL DEFAULT 0,
    avg_inspection_duration_seconds INTEGER,
    avg_items_per_inspection NUMERIC(5,2),
    perfect_score_ratio NUMERIC(5,4), -- 0.0000 to 1.0000
    location_variance_km NUMERIC(10,3),
    device_count INTEGER NOT NULL DEFAULT 1,
    anomaly_score INTEGER NOT NULL DEFAULT 0, -- 0-100, higher = more suspicious
    anomaly_flags JSONB DEFAULT '[]',
    
    UNIQUE(user_id, date)
);

CREATE INDEX idx_sync_patterns_user ON sync_patterns(user_id);
CREATE INDEX idx_sync_patterns_date ON sync_patterns(date DESC);
CREATE INDEX idx_sync_patterns_anomaly ON sync_patterns(anomaly_score DESC) WHERE anomaly_score > 50;

-- ============================================================================
-- TRUST SCORES (Technician Reliability Index)
-- ============================================================================

CREATE TABLE IF NOT EXISTS technician_trust_scores (
    user_id UUID PRIMARY KEY REFERENCES users(id),
    overall_score INTEGER NOT NULL DEFAULT 50, -- 0-100
    consistency_score INTEGER NOT NULL DEFAULT 50,
    completeness_score INTEGER NOT NULL DEFAULT 50,
    timeliness_score INTEGER NOT NULL DEFAULT 50,
    accuracy_score INTEGER NOT NULL DEFAULT 50,
    total_inspections INTEGER NOT NULL DEFAULT 0,
    flagged_inspections INTEGER NOT NULL DEFAULT 0,
    avg_inspection_time_seconds INTEGER,
    last_calculated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    score_history JSONB DEFAULT '[]', -- [{date, score, factors}]
    
    CONSTRAINT valid_scores CHECK (
        overall_score BETWEEN 0 AND 100 AND
        consistency_score BETWEEN 0 AND 100 AND
        completeness_score BETWEEN 0 AND 100 AND
        timeliness_score BETWEEN 0 AND 100 AND
        accuracy_score BETWEEN 0 AND 100
    )
);

-- ============================================================================
-- ASSET RISK TRAJECTORY
-- ============================================================================

CREATE TABLE IF NOT EXISTS asset_risk_scores (
    asset_id UUID PRIMARY KEY REFERENCES assets(id),
    risk_score INTEGER NOT NULL DEFAULT 50, -- 0-100, higher = more risk
    trend VARCHAR(20) NOT NULL DEFAULT 'STABLE', -- IMPROVING, STABLE, DEGRADING, CRITICAL
    days_since_inspection INTEGER,
    failed_item_ratio NUMERIC(5,4),
    sla_breach_count INTEGER NOT NULL DEFAULT 0,
    predicted_failure_date DATE,
    confidence_level NUMERIC(5,4), -- 0.0000 to 1.0000
    risk_factors JSONB DEFAULT '[]',
    last_calculated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    CONSTRAINT valid_risk_score CHECK (risk_score BETWEEN 0 AND 100),
    CONSTRAINT valid_trend CHECK (trend IN ('IMPROVING', 'STABLE', 'DEGRADING', 'CRITICAL'))
);

CREATE INDEX idx_asset_risk_score ON asset_risk_scores(risk_score DESC);
CREATE INDEX idx_asset_risk_trend ON asset_risk_scores(trend) WHERE trend IN ('DEGRADING', 'CRITICAL');

-- ============================================================================
-- INSPECTION CONFIDENCE SCORE
-- ============================================================================

ALTER TABLE inspections ADD COLUMN IF NOT EXISTS confidence_score INTEGER DEFAULT 100;
ALTER TABLE inspections ADD COLUMN IF NOT EXISTS confidence_factors JSONB DEFAULT '[]';

-- ============================================================================
-- VIEWS FOR INTELLIGENCE LAYER
-- ============================================================================

-- High-risk assets view
CREATE OR REPLACE VIEW v_high_risk_assets AS
SELECT 
    a.id,
    a.name,
    a.location_lat,
    a.location_lng,
    a.criticality,
    r.risk_score,
    r.trend,
    r.days_since_inspection,
    r.predicted_failure_date,
    r.risk_factors
FROM assets a
JOIN asset_risk_scores r ON r.asset_id = a.id
WHERE r.risk_score >= 70 OR r.trend IN ('DEGRADING', 'CRITICAL')
ORDER BY r.risk_score DESC;

-- Suspicious activity view
CREATE OR REPLACE VIEW v_suspicious_activity AS
SELECT 
    u.id as user_id,
    u.email,
    sp.date,
    sp.sync_count,
    sp.inspection_count,
    sp.perfect_score_ratio,
    sp.anomaly_score,
    sp.anomaly_flags,
    ts.overall_score as trust_score
FROM users u
JOIN sync_patterns sp ON sp.user_id = u.id
LEFT JOIN technician_trust_scores ts ON ts.user_id = u.id
WHERE sp.anomaly_score >= 50
ORDER BY sp.anomaly_score DESC, sp.date DESC;

-- Trust leaderboard view
CREATE OR REPLACE VIEW v_technician_trust_leaderboard AS
SELECT 
    u.id,
    u.email,
    ts.overall_score,
    ts.consistency_score,
    ts.completeness_score,
    ts.timeliness_score,
    ts.accuracy_score,
    ts.total_inspections,
    ts.flagged_inspections,
    CASE 
        WHEN ts.overall_score >= 80 THEN 'EXCELLENT'
        WHEN ts.overall_score >= 60 THEN 'GOOD'
        WHEN ts.overall_score >= 40 THEN 'FAIR'
        ELSE 'NEEDS_IMPROVEMENT'
    END as trust_tier
FROM users u
JOIN technician_trust_scores ts ON ts.user_id = u.id
WHERE u.role = 'TECHNICIAN' AND u.is_active = true
ORDER BY ts.overall_score DESC;
