-- ============================================================================
-- SYNC CONFLICTS TABLE (Requirement 14.3, 14.4)
-- Preserves both offline and server versions when conflicts are detected
-- ============================================================================

CREATE TABLE IF NOT EXISTS sync_conflicts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inspection_id UUID NOT NULL REFERENCES inspections(id),
    offline_data JSONB NOT NULL,
    server_data JSONB NOT NULL,
    offline_hash VARCHAR(64) NOT NULL,
    server_hash VARCHAR(64) NOT NULL,
    conflict_type VARCHAR(50) NOT NULL CHECK (
        conflict_type IN ('DATA_MISMATCH', 'VERSION_CONFLICT', 'INTEGRITY_ERROR')
    ),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (
        status IN ('PENDING', 'RESOLVED')
    ),
    resolved_by UUID REFERENCES users(id),
    resolution_choice VARCHAR(20) CHECK (
        resolution_choice IS NULL OR resolution_choice IN ('KEEP_OFFLINE', 'KEEP_SERVER', 'MERGE')
    ),
    resolution_notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ
);

-- Indexes for efficient querying
CREATE INDEX idx_sync_conflicts_inspection ON sync_conflicts(inspection_id);
CREATE INDEX idx_sync_conflicts_status ON sync_conflicts(status);
CREATE INDEX idx_sync_conflicts_created ON sync_conflicts(created_at DESC);

-- Comments for documentation
COMMENT ON TABLE sync_conflicts IS 'Stores sync conflicts between offline and server data for manual resolution (Requirement 14.4)';
COMMENT ON COLUMN sync_conflicts.offline_data IS 'JSON representation of the offline inspection data';
COMMENT ON COLUMN sync_conflicts.server_data IS 'JSON representation of the server inspection data at time of conflict';
COMMENT ON COLUMN sync_conflicts.conflict_type IS 'Type of conflict: DATA_MISMATCH, VERSION_CONFLICT, or INTEGRITY_ERROR';
COMMENT ON COLUMN sync_conflicts.resolution_choice IS 'How the conflict was resolved: KEEP_OFFLINE, KEEP_SERVER, or MERGE';
