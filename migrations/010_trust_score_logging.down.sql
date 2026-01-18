-- Rollback trust score change logging

DROP TABLE IF EXISTS trust_score_changes;

ALTER TABLE technician_trust_scores 
DROP COLUMN IF EXISTS evidence_quality_score;
