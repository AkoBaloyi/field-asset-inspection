-- Migration 006: Workflow System - DOWN

DROP TABLE IF EXISTS job_closures CASCADE;
DROP TABLE IF EXISTS rework_history CASCADE;
DROP TABLE IF EXISTS engineering_reviews CASCADE;
DROP TABLE IF EXISTS ticket_state_transitions CASCADE;
DROP TABLE IF EXISTS work_orders CASCADE;
DROP TABLE IF EXISTS ticket_assignments CASCADE;
DROP TABLE IF EXISTS problem_tickets CASCADE;

DROP SEQUENCE IF EXISTS ticket_trace_seq;

DROP TYPE IF EXISTS review_decision CASCADE;
DROP TYPE IF EXISTS ticket_status CASCADE;
DROP TYPE IF EXISTS ticket_severity CASCADE;
DROP TYPE IF EXISTS ticket_source CASCADE;

-- Remove added columns from inspections
ALTER TABLE inspections DROP COLUMN IF EXISTS min_photos_required;
ALTER TABLE inspections DROP COLUMN IF EXISTS photo_count;
ALTER TABLE inspections DROP COLUMN IF EXISTS video_url;
ALTER TABLE inspections DROP COLUMN IF EXISTS video_hash;

-- Note: Cannot remove enum values in PostgreSQL, they remain but unused
