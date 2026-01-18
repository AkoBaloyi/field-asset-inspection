-- Migration 005 Down: Remove Trust & Intelligence Layer

DROP VIEW IF EXISTS v_technician_trust_leaderboard;
DROP VIEW IF EXISTS v_suspicious_activity;
DROP VIEW IF EXISTS v_high_risk_assets;

DROP TABLE IF EXISTS asset_risk_scores;
DROP TABLE IF EXISTS technician_trust_scores;
DROP TABLE IF EXISTS sync_patterns;
DROP TABLE IF EXISTS device_registrations;
DROP TABLE IF EXISTS tenants;

-- Remove columns from inspections
ALTER TABLE inspections DROP COLUMN IF EXISTS confidence_factors;
ALTER TABLE inspections DROP COLUMN IF EXISTS confidence_score;
ALTER TABLE inspections DROP COLUMN IF EXISTS integrity_flags;
ALTER TABLE inspections DROP COLUMN IF EXISTS integrity_verified;
ALTER TABLE inspections DROP COLUMN IF EXISTS client_signature;
ALTER TABLE inspections DROP COLUMN IF EXISTS chain_sequence;
ALTER TABLE inspections DROP COLUMN IF EXISTS previous_hash;
ALTER TABLE inspections DROP COLUMN IF EXISTS content_hash;

-- Remove tenant columns
ALTER TABLE inspection_templates DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE inspections DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE assets DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE users DROP COLUMN IF EXISTS tenant_id;
