-- schema-hash: 7b5088e54ae8de8deadd328595c404481ffa6ecaeb6826f19771cd65ca2d83f5
-- Isolate native semantic evidence by source and fixture authority without copying legacy baselines or retaining packets.
ALTER TABLE fixture_source_state ADD COLUMN IF NOT EXISTS health_evidence JSONB;
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='fixture_source_state'::regclass AND conname='fixture_source_state_health_check') THEN
ALTER TABLE fixture_source_state ADD CONSTRAINT fixture_source_state_health_check CHECK (
    health_evidence IS NULL OR (
        jsonb_typeof(health_evidence) = 'object'
        AND health_evidence->'version' = '1'::jsonb
        AND jsonb_typeof(health_evidence->'state') = 'object'
        AND octet_length(health_evidence::text) <= 262144
    ) IS TRUE
);
END IF;
END $$;
CREATE TABLE IF NOT EXISTS football_source_health (
    source TEXT PRIMARY KEY CHECK (source = 'espn'),
    generation BIGINT NOT NULL DEFAULT 0 CHECK (generation >= 0),
    policy TEXT NOT NULL DEFAULT 'trusted' CHECK (policy IN ('trusted','positive_only','rejected')),
    last_assessed_at TIMESTAMPTZ CHECK (last_assessed_at IS NULL OR isfinite(last_assessed_at)),
    evidence JSONB,
    CONSTRAINT football_source_health_evidence_check CHECK (
        (evidence IS NULL AND last_assessed_at IS NULL AND generation = 0 AND policy = 'trusted')
        OR (last_assessed_at IS NOT NULL AND (
            jsonb_typeof(evidence) = 'object' AND octet_length(evidence::text) <= 262144
        ) IS TRUE)
    )
);
INSERT INTO football_source_health(source) VALUES ('espn') ON CONFLICT DO NOTHING;
