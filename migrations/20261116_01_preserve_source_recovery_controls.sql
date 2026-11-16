-- schema-hash: d3497d80d286d1f0b923f7fbaa0d84e284c1ac68ba30b036ac70aac260a9eccd
-- Preserve database-owned retry deadlines and sticky access refusal across reader crashes without extending ready leases.
ALTER TABLE fixture_source_state
    ADD COLUMN IF NOT EXISTS retry_not_before TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS access_refused BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS last_failure TEXT NOT NULL DEFAULT '';
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='fixture_source_state'::regclass AND conname='fixture_source_state_recovery_check') THEN
ALTER TABLE fixture_source_state ADD CONSTRAINT fixture_source_state_recovery_check CHECK (
    last_failure IN ('', 'transport', 'http', 'rate_limited', 'access_denied',
        'protocol', 'sequence_gap', 'payload', 'document', 'idle_timeout',
        'catch_up_timeout', 'maintenance', 'canceled')
    AND (retry_not_before IS NULL OR (isfinite(retry_not_before) AND last_failure <> ''))
    AND (NOT access_refused OR (session_generation > 0 AND readiness = 'unavailable'))
    AND (last_failure <> 'access_denied' OR access_refused)
);
END IF;
END $$;
