-- Seed inspection items for richer reports
-- Run: Get-Content .\scripts\seed_inspection_items.sql | docker exec -i fai-postgres psql -U postgres -d inspections

-- Add items to Alice's inspection
INSERT INTO inspection_items (id, inspection_id, check_name, is_pass, notes, sort_order) VALUES
('11111111-1111-1111-1111-111111111101', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Visual Inspection', true, 'No visible damage or corrosion', 1),
('11111111-1111-1111-1111-111111111102', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Noise Level Check', true, 'Normal operating sounds, no unusual vibrations', 2),
('11111111-1111-1111-1111-111111111103', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Temperature Reading', true, 'Operating at 45°C - within acceptable range', 3),
('11111111-1111-1111-1111-111111111104', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Vibration Test', true, 'Minimal vibration detected', 4),
('11111111-1111-1111-1111-111111111105', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Lubrication Check', true, 'Oil levels adequate', 5),
('11111111-1111-1111-1111-111111111106', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Electrical Connections', true, 'All connections secure and properly insulated', 6),
('11111111-1111-1111-1111-111111111107', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Safety Guards', true, 'All guards in place and functional', 7),
('11111111-1111-1111-1111-111111111108', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Documentation Check', true, 'Operation manual present and accessible', 8),
('11111111-1111-1111-1111-111111111109', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Cleanliness Assessment', false, 'Dust accumulation noted - recommend cleaning', 9),
('11111111-1111-1111-1111-111111111110', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f01', 'Overall Condition Rating', true, 'Rating: 4/5 - Good condition overall', 10)
ON CONFLICT (id) DO NOTHING;

-- Add items to Bob's inspection
INSERT INTO inspection_items (id, inspection_id, check_name, is_pass, notes, sort_order) VALUES
('22222222-2222-2222-2222-222222222201', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Visual Inspection', true, 'Unit appears in good condition', 1),
('22222222-2222-2222-2222-222222222202', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Filter Status', true, 'Filter replaced during inspection', 2),
('22222222-2222-2222-2222-222222222203', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Airflow Check', true, 'Airflow within specifications', 3),
('22222222-2222-2222-2222-222222222204', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Refrigerant Levels', true, 'Levels normal', 4),
('22222222-2222-2222-2222-222222222205', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Thermostat Calibration', false, 'Slight calibration drift - scheduled for adjustment', 5),
('22222222-2222-2222-2222-222222222206', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f02', 'Ductwork Inspection', true, 'No leaks detected', 6)
ON CONFLICT (id) DO NOTHING;

-- Add items to Charlie's inspection
INSERT INTO inspection_items (id, inspection_id, check_name, is_pass, notes, sort_order) VALUES
('33333333-3333-3333-3333-333333333301', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Fuel Level Check', true, 'Tank at 85% capacity', 1),
('33333333-3333-3333-3333-333333333302', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Battery Status', true, 'Battery fully charged and terminals clean', 2),
('33333333-3333-3333-3333-333333333303', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Oil Level', true, 'Oil at proper level', 3),
('33333333-3333-3333-3333-333333333304', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Coolant Level', true, 'Coolant topped off', 4),
('33333333-3333-3333-3333-333333333305', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Start Test', true, 'Generator started successfully within 10 seconds', 5),
('33333333-3333-3333-3333-333333333306', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Load Test', true, 'Handled test load without issues', 6),
('33333333-3333-3333-3333-333333333307', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Transfer Switch', true, 'Automatic transfer functioning correctly', 7),
('33333333-3333-3333-3333-333333333308', 'f1eebc99-9c0b-4ef8-bb6d-6bb9bd380f03', 'Exhaust System', true, 'No leaks, proper ventilation', 8)
ON CONFLICT (id) DO NOTHING;

SELECT 'Inspection items seeded!' as status;
SELECT inspection_id, COUNT(*) as item_count FROM inspection_items GROUP BY inspection_id;
