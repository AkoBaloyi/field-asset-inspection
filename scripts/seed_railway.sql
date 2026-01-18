-- ============================================================================
-- Railway Production Seed Data
-- ============================================================================

-- Create admin user (password: test123)
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'admin@test.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Admin User',
    'ADMIN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create test technician (password: test123)
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'tech@test.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Test Technician',
    'TECHNICIAN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create a second technician for testing
INSERT INTO users (id, email, password_hash, name, role, is_active, created_at, updated_at)
VALUES (
    gen_random_uuid(),
    'tech2@test.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeQpYvWwR1ltJxVXqWxlW5Q1iDQhSjOaq',
    'Second Technician',
    'TECHNICIAN',
    true,
    NOW(),
    NOW()
) ON CONFLICT (email) DO NOTHING;

-- Create sample assets
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump Station A', 40.7128, -74.0060, 'CRITICAL', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-002', 'Control Valve B-12', 40.7138, -74.0070, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'METER-003', 'Flow Meter C-45', 40.7148, -74.0080, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-004', 'Storage Tank D-7', 40.7158, -74.0090, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'SENSOR-005', 'Pressure Sensor E-22', 40.7168, -74.0100, 'LOW', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;

-- Verify seed data
SELECT 'Users seeded:' as info, count(*) as count FROM users;
SELECT 'Assets seeded:' as info, count(*) as count FROM assets;
