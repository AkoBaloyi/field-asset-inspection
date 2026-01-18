-- ============================================================================
-- Full Seed Data for Testing
-- Field Asset Inspection System
-- ============================================================================
-- Password for all users: test123
-- bcrypt hash: $2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW

-- ============================================================================
-- USERS
-- ============================================================================

-- Admin user
INSERT INTO users (id, email, password_hash, role, is_active, created_at) 
VALUES (
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 
    'admin@test.com', 
    '$2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW', 
    'ADMIN', 
    true,
    NOW()
) ON CONFLICT (id) DO NOTHING;

-- Technician users
INSERT INTO users (id, email, password_hash, role, is_active, created_at) VALUES
('b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b01', 'alice@test.com', '$2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW', 'TECHNICIAN', true, NOW()),
('b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b02', 'bob@test.com', '$2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW', 'TECHNICIAN', true, NOW()),
('b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b03', 'charlie@test.com', '$2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW', 'TECHNICIAN', true, NOW())
ON CONFLICT (id) DO NOTHING;

-- ============================================================================
-- ASSETS (matching actual schema)
-- ============================================================================

INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, inspection_interval_days, is_active, created_at) VALUES
('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c01', 'TRANS-NORTH-001', 'Transformer-North', 40.7128, -74.0060, 'CRITICAL', 7, true, NOW()),
('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c02', 'HVAC-MAIN-001', 'HVAC-Unit-Main', 40.7130, -74.0055, 'HIGH', 14, true, NOW()),
('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c03', 'GEN-BACKUP-001', 'Generator-Backup', 40.7125, -74.0065, 'CRITICAL', 7, true, NOW()),
('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c04', 'FIRE-PANEL-001', 'Fire-Panel-East', 40.7135, -74.0050, 'MEDIUM', 30, true, NOW()),
('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c05', 'ELEV-MOTOR-001', 'Elevator-Motor-1', 40.7140, -74.0045, 'LOW', 60, true, NOW())
ON CONFLICT (id) DO NOTHING;

-- ============================================================================
-- INSPECTION TEMPLATE
-- ============================================================================

INSERT INTO inspection_templates (id, name, description, version, status, created_at) VALUES
('d1eebc99-9c0b-4ef8-bb6d-6bb9bd380d01', 'Standard Equipment Check', 'Standard 10-point equipment inspection checklist', 1, 'ACTIVE', NOW())
ON CONFLICT (id) DO NOTHING;

-- ============================================================================
-- SAMPLE INSPECTIONS (matching actual schema with technician_id)
-- ============================================================================

-- Alice's inspection from yesterday
INSERT INTO inspections (id, asset_id, technician_id, template_id, status, submitted_location_lat, submitted_location_lng, started_at, completed_at, synced_at, created_at) VALUES
('f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 
 'c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c01', 
 'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b01',
 'd1eebc99-9c0b-4ef8-bb6d-6bb9bd380d01',
 'SYNCED',
 40.7128, -74.0060,
 NOW() - INTERVAL '1 day' - INTERVAL '20 minutes',
 NOW() - INTERVAL '1 day',
 NOW() - INTERVAL '1 day',
 NOW() - INTERVAL '1 day')
ON CONFLICT (id) DO NOTHING;

-- Bob's inspection from 3 days ago
INSERT INTO inspections (id, asset_id, technician_id, template_id, status, submitted_location_lat, submitted_location_lng, started_at, completed_at, synced_at, created_at) VALUES
('f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 
 'c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c02', 
 'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b02',
 'd1eebc99-9c0b-4ef8-bb6d-6bb9bd380d01',
 'SYNCED',
 40.7130, -74.0055,
 NOW() - INTERVAL '3 days' - INTERVAL '15 minutes',
 NOW() - INTERVAL '3 days',
 NOW() - INTERVAL '3 days',
 NOW() - INTERVAL '3 days')
ON CONFLICT (id) DO NOTHING;

-- Charlie's inspection from 2 days ago
INSERT INTO inspections (id, asset_id, technician_id, template_id, status, submitted_location_lat, submitted_location_lng, started_at, completed_at, synced_at, created_at) VALUES
('f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 
 'c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c03', 
 'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b03',
 'd1eebc99-9c0b-4ef8-bb6d-6bb9bd380d01',
 'SYNCED',
 40.7125, -74.0065,
 NOW() - INTERVAL '2 days' - INTERVAL '10 minutes',
 NOW() - INTERVAL '2 days',
 NOW() - INTERVAL '2 days',
 NOW() - INTERVAL '2 days')
ON CONFLICT (id) DO NOTHING;

SELECT 'Seed data loaded successfully!' as status;
SELECT COUNT(*) as user_count FROM users;
SELECT COUNT(*) as asset_count FROM assets;
SELECT COUNT(*) as template_count FROM inspection_templates;
SELECT COUNT(*) as inspection_count FROM inspections;
