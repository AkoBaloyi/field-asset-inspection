-- Combined migrations for Railway deployment
-- This file contains all migrations in order

-- Create schema_migrations table if it doesn't exist
CREATE TABLE IF NOT EXISTS schema_migrations (
    version bigint NOT NULL PRIMARY KEY,
    dirty boolean NOT NULL
);

-- Migration 001: Initial Schema
