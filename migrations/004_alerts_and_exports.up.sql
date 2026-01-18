-- Migration 004: Alert Subscriptions and Export Tracking
-- Phase 3: Business Differentiation

-- ============================================================================
-- ALERT SUBSCRIPTIONS TABLE
-- ============================================================================

CREATE TABLE IF NOT EXISTS alert_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    alert_type VARCHAR(50) NOT NULL,
    channel VARCHAR(20) NOT NULL,
    destination TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    CONSTRAINT valid_alert_type CHECK (alert_type IN ('SLA_VIOLATION', 'INSPECTION_FAILED', 'SYSTEM_ERROR')),
    CONSTRAINT valid_channel CHECK (channel IN ('EMAIL', 'WEBHOOK'))
);

-- Indexes for alert subscriptions
CREATE INDEX idx_alert_subscriptions_user ON alert_subscriptions(user_id);
CREATE INDEX idx_alert_subscriptions_type ON alert_subscriptions(alert_type) WHERE is_active = true;
CREATE INDEX idx_alert_subscriptions_active ON alert_subscriptions(is_active) WHERE is_active = true;

-- ============================================================================
-- EXPORT TRACKING TABLE (Audit trail for compliance)
-- ============================================================================

CREATE TABLE IF NOT EXISTS export_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    export_type VARCHAR(50) NOT NULL,
    format VARCHAR(10) NOT NULL,
    record_count INTEGER NOT NULL DEFAULT 0,
    filters JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    CONSTRAINT valid_export_type CHECK (export_type IN ('INSPECTIONS', 'ASSETS', 'AUDIT_LOG', 'SLA_REPORT')),
    CONSTRAINT valid_format CHECK (format IN ('CSV', 'JSON', 'PDF'))
);

CREATE INDEX idx_export_log_user ON export_log(user_id);
CREATE INDEX idx_export_log_created ON export_log(created_at DESC);
