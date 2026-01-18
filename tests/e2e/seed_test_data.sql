-- ============================================================================
-- E2E Test Data Seed Script
-- Field Asset Inspection Intelligence Platform
-- ============================================================================

-- Clean existing test data (safe for test environments only)
DELETE FROM inspection_items WHERE inspection_id IN (SELECT id FROM inspections WHERE tenant_id = 't-test-001');
DELETE FROM inspections WHERE tenant_id = 't-test-001';
DELETE FROM template_items WHERE template_id IN (SELECT id FROM inspection_templates WHERE tenant_id = 't-test-001');
DELETE FROM inspection_templates WHERE tenant_id = 't-test-001';
DELETE FROM assets WHERE tenant_id = 't-test-001';
DELETE FROM users WHERE tenant_id = 't-test-001';
DELETE FROM tenants WHERE id = 't-test-001';

-- ============================================================================
-- TENANT
-- ============================================================================
INSERT INTO tenants (id, name, slug, is_active, created_at) VALUES 
('t-test-001', 'Acme Utilities', 'acme', true, NOW());

-- ============================================================================
-- USERS (password: 'test123' for all)
-- ============================================================================
INSERT INTO users (id, email, password_hash, role, tenant_id, is_active, created_at) VALUES
('u-alice-001', 'alice@acme.com', '$2a$10$rQEY7xKj8vQZvPzZvPzZvOzZvPzZvPzZvPzZvPzZvPzZvPzZvPzZu', 'TECHNICIAN', 't-test-001', true, NOW()),
('u-bob-001', 'bob@acme.com', '$2a$10$rQEY7xKj8vQZvPzZvPzZvOzZvPzZvPzZvPzZvPzZvPzZvPzZvPzZu', 'TECHNICIAN', 't-test-001', true, NOW()),
('u-charlie-001', 'charlie@acme.com', '$2a$10$rQEY7xKj8vQZvPzZvPzZvOzZvPzZvPzZvPzZvPzZvPzZvPzZvPzZu', 'TECHNICIAN', 't-test-001', true, NOW()),
('u-dave-001', 'dave@acme.com', '$2a$10$rQEY7xKj8vQZvPzZvPzZvOzZvPzZvPzZvPzZvPzZvPzZvPzZvPzZu', 'TECHNICIAN', 't-test-001', true, NOW()),
('u-admin-001', 'admin@acme.com', '$2a$10$rQEY7xKj8vQZvPzZvPzZvOzZvPzZvPzZvPzZvPzZvPzZvPzZvPzZu', 'ADMIN', 't-test-001', true, NOW());

-- ============================================================================
-- ASSETS
-- ============================================================================
INSERT INTO assets (id, name, description, location, criticality, inspection_interval_days, tenant_id, is_active, created_at) VALUES
('a-001', 'Transformer-North', 'Main power transformer for Building A', 'Building A, Floor 1', 'CRITICAL', 7, 't-test-001', true, NOW()),
('a-002', 'HVAC-Unit-Main', 'Primary HVAC system', 'Building A, Roof', 'HIGH', 14, 't-test-001', true, NOW()),
('a-003', 'Generator-Backup', 'Emergency backup generator', 'Building B, Basement', 'CRITICAL', 7, 't-test-001', true, NOW()),
('a-004', 'Fire-Panel-East', 'Fire alarm control panel', 'Building C, Lobby', 'MEDIUM', 30, 't-test-001', true, NOW()),
('a-005', 'Elevator-Motor-1', 'Elevator drive motor', 'Building A, Shaft', 'LOW', 60, 't-test-001', true, NOW());

-- ============================================================================
-- INSPECTION TEMPLATE
-- ============================================================================
INSERT INTO inspection_templates (id, name, description, version, status, tenant_id, created_at) VALUES
('t-001', 'Standard Equipment Check', 'Standard 10-point equipment inspection checklist', 1, 'ACTIVE', 't-test-001', NOW());

INSERT INTO template_items (id, template_id, name, description, is_required, sort_order) VALUES
('ti-001', 't-001', 'Visual Inspection', 'Check for visible damage, corrosion, or wear', true, 1),
('ti-002', 't-001', 'Noise Level Check', 'Listen for unusual sounds or vibrations', true, 2),
('ti-003', 't-001', 'Temperature Reading', 'Record operating temperature', true, 3),
('ti-004', 't-001', 'Vibration Test', 'Check for excessive vibration', false, 4),
('ti-005', 't-001', 'Lubrication Check', 'Verify lubrication levels and condition', true, 5),
('ti-006', 't-001', 'Electrical Connections', 'Inspect wiring and connections', true, 6),
('ti-007', 't-001', 'Safety Guards', 'Verify all safety guards are in place', true, 7),
('ti-008', 't-001', 'Documentation Present', 'Check for operation manuals', false, 8),
('ti-009', 't-001', 'Cleanliness', 'Assess general cleanliness', false, 9),
('ti-010', 't-001', 'Overall Condition Rating', 'Rate overall condition 1-5', true, 10);
