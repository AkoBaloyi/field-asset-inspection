-- Quick setup script for Railway
-- Run with: railway run psql $DATABASE_URL < scripts/seed_and_setup.sql

-- Create test users (password: test123)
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

-- Create sample assets
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active, created_at, updated_at)
VALUES 
    (gen_random_uuid(), 'PUMP-001', 'Main Water Pump', 40.7128, -74.0060, 'HIGH', true, NOW(), NOW()),
    (gen_random_uuid(), 'VALVE-042', 'Control Valve 42', 40.7580, -73.9855, 'MEDIUM', true, NOW(), NOW()),
    (gen_random_uuid(), 'TANK-003', 'Storage Tank 3', 40.7489, -73.9680, 'CRITICAL', true, NOW(), NOW())
ON CONFLICT (serial_number) DO NOTHING;

SELECT 'Setup complete!' as status;
SELECT 'Users:' as info, count(*) as count FROM users;
SELECT 'Assets:' as info, count(*) as count FROM assets;
