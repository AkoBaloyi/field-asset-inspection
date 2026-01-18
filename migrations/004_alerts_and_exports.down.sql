-- Migration 004 Down: Remove Alert Subscriptions and Export Tracking

DROP TABLE IF EXISTS export_log;
DROP TABLE IF EXISTS alert_subscriptions;
