-- Seed trust data for demo
INSERT INTO sync_patterns (user_id, date, sync_count, inspection_count, avg_inspection_duration_seconds, perfect_score_ratio, anomaly_score, anomaly_flags)
SELECT 
    u.id,
    CURRENT_DATE - (n || ' days')::interval,
    2 + (random() * 5)::int,
    1 + (random() * 4)::int,
    600 + (random() * 1200)::int,
    0.3 + (random() * 0.5),
    CASE WHEN random() > 0.8 THEN 55 + (random() * 40)::int ELSE (random() * 30)::int END,
    '[]'::jsonb
FROM users u
CROSS JOIN generate_series(0, 6) n
WHERE u.role = 'TECHNICIAN'
ON CONFLICT (user_id, date) DO NOTHING;

-- Add some anomaly flags to a few records
UPDATE sync_patterns 
SET anomaly_flags = '["TOO_FAST", "HIGH_VOLUME"]'::jsonb,
    anomaly_score = 72
WHERE user_id = (SELECT id FROM users WHERE email = 'charlie@test.com')
AND date = CURRENT_DATE - interval '2 days';

-- Asset risk scores
INSERT INTO asset_risk_scores (asset_id, risk_score, trend, days_since_inspection, sla_breach_count, risk_factors)
SELECT 
    id,
    CASE criticality 
        WHEN 'CRITICAL' THEN 60 + (random() * 30)::int
        WHEN 'HIGH' THEN 40 + (random() * 30)::int
        ELSE 20 + (random() * 30)::int
    END,
    CASE 
        WHEN random() > 0.7 THEN 'DEGRADING'
        WHEN random() > 0.9 THEN 'CRITICAL'
        ELSE 'STABLE'
    END,
    (random() * 14)::int,
    (random() * 3)::int,
    '["overdue_inspection", "high_criticality"]'::jsonb
FROM assets
ON CONFLICT (asset_id) DO NOTHING;

SELECT 'Trust data seeded!' as status;
