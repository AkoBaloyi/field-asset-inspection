-- ============================================================================
-- Production Seed Data - Field Asset Inspection
-- ============================================================================
-- Run this after migrations to set up initial admin user
-- 
-- Usage:
--   psql -h your-db-host -U postgres -d inspections -f seed_production.sql
-- ============================================================================

-- Create admin user
-- Default password: ChangeMe123! (bcrypt hash)
-- IMPORTANT: Change this password immediately after first login!
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'admin@yourcompany.com',
    '$2a$10$rQnM1.Ey8sGPvPvPvPvPvOvPvPvPvPvPvPvPvPvPvPvPvPvPvPvPv',
    'System Administrator',
    'ADMIN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create default tenant (for multi-tenant support)
INSERT INTO tenants (id, name, is_active, created_at)
VALUES (
    gen_random_uuid(),
    'Default Organization',
    true,
    NOW()
) ON CONFLICT DO NOTHING;

-- Create default policy configuration
INSERT INTO policy_config (id, config_key, config_value, description, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'min_inspection_duration_minutes', '5', 'Minimum time for valid inspection', NOW(), NOW()),
    (gen_random_uuid(), 'max_rework_count', '3', 'Maximum rework iterations before escalation', NOW(), NOW()),
    (gen_random_uuid(), 'approval_rate_threshold', '0.95', 'Threshold for abnormal approval rate detection', NOW(), NOW()),
    (gen_random_uuid(), 'sla_override_threshold', '0.1', 'Maximum SLA override rate before alert', NOW(), NOW()),
    (gen_random_uuid(), 'evidence_quality_threshold', '0.7', 'Minimum evidence quality score for approval', NOW(), NOW())
ON CONFLICT DO NOTHING;

-- Verify setup
SELECT 'Users created:' as info, count(*) as count FROM users;
SELECT 'Tenants created:' as info, count(*) as count FROM tenants;
SELECT 'Policy configs:' as info, count(*) as count FROM policy_config;
