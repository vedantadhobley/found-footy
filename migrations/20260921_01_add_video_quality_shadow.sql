-- schema-hash: e2892c1ade07d97659cf3bcd9f89ad944e639b9fb05013a1e8282891b50b1942
-- Persist versioned local pixel facts and immutable shadow-selection receipts.
CREATE TABLE IF NOT EXISTS video_asset_pixel_evidence (
    asset_id UUID NOT NULL,
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,
    version TEXT NOT NULL,
    evidence JSONB NOT NULL,
    measured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (asset_id, version),
    CONSTRAINT video_asset_pixel_evidence_asset_fkey
        FOREIGN KEY (asset_id, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT video_asset_pixel_evidence_record CHECK ((
        version <> ''
        AND jsonb_typeof(evidence) = 'object'
        AND evidence->>'version' = version
        AND evidence->>'asset_id' = asset_id::text
        AND evidence->>'event_id' = event_id::text
        AND evidence->>'fixture_id' = fixture_id::text
        AND jsonb_typeof(evidence->'windows') = 'array'
        AND jsonb_typeof(evidence->'window_counts') = 'object'
        AND jsonb_typeof(evidence->'active_picture') = 'object'
        AND octet_length(evidence::text) <= 65536
    ) IS TRUE)
);
CREATE INDEX IF NOT EXISTS video_asset_pixel_evidence_event
    ON video_asset_pixel_evidence(event_id,version,asset_id);

CREATE TABLE IF NOT EXISTS video_quality_shadow_plans (
    id UUID PRIMARY KEY,
    trigger_asset_id UUID NOT NULL,
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,
    evidence_version TEXT NOT NULL,
    policy_version TEXT NOT NULL,
    snapshot_hash TEXT NOT NULL,
    result JSONB NOT NULL,
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT video_quality_shadow_plans_asset_fkey
        FOREIGN KEY (trigger_asset_id, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT video_quality_shadow_plans_evidence_fkey
        FOREIGN KEY (trigger_asset_id, evidence_version)
        REFERENCES video_asset_pixel_evidence (asset_id, version) ON DELETE CASCADE,
    CONSTRAINT video_quality_shadow_plans_trigger_unique
        UNIQUE (trigger_asset_id, evidence_version, policy_version),
    CONSTRAINT video_quality_shadow_plans_record CHECK ((
        evidence_version <> '' AND policy_version <> ''
        AND snapshot_hash ~ '^[0-9a-f]{64}$'
        AND jsonb_typeof(result) = 'object'
        AND result->>'version' = policy_version
        AND result->>'evidence_version' = evidence_version
        AND result->>'event_id' = event_id::text
        AND result->>'fixture_id' = fixture_id::text
        AND result->>'snapshot_hash' = snapshot_hash
        AND octet_length(result::text) <= 1048576
    ) IS TRUE)
);
CREATE INDEX IF NOT EXISTS video_quality_shadow_plans_event
    ON video_quality_shadow_plans(event_id,evaluated_at,id);
