-- Seed data for testing
-- Password: test123
INSERT INTO users (id, email, password_hash, role, is_active) 
VALUES (
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 
    'admin@test.com', 
    '$2a$10$uLEl2K3miJQKMz7si77dmujxvFIzyy8NDEhEKskaw8wknB3Ev0neW', 
    'ADMIN', 
    true
);

-- Add a test asset
INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active)
VALUES (
    'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22',
    'ASSET-001',
    'Test Transformer',
    37.7749,
    -122.4194,
    'HIGH',
    true
);
