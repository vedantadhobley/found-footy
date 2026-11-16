-- schema-hash: cc533ebdf4a9f9ac54554704560fb1c1c901d731f1dc7f29de71d832d2d0780d
-- Preserve bounded native incident episodes and accepted source facts without a packet journal or duplicate generation table.
ALTER TABLE fixture_source_state ADD COLUMN IF NOT EXISTS destructive_allowed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE source_occurrences
    ADD COLUMN IF NOT EXISTS evidence JSONB,
    ADD COLUMN IF NOT EXISTS accepted_incident JSONB;
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='source_occurrences_evidence_check') THEN
ALTER TABLE source_occurrences ADD CONSTRAINT source_occurrences_evidence_check CHECK (
    evidence IS NULL OR (
        jsonb_typeof(evidence)='object' AND evidence->'version'='1'::jsonb
        AND jsonb_typeof(evidence->'evidence')='object'
        AND octet_length(evidence::text)<=16384
    ) IS TRUE
);
END IF;
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='source_occurrences_accepted_incident_check') THEN
ALTER TABLE source_occurrences ADD CONSTRAINT source_occurrences_accepted_incident_check CHECK (
    accepted_incident IS NULL OR (
        current_event_id IS NOT NULL AND jsonb_typeof(accepted_incident)='object'
        AND accepted_incident->'version'='1'::jsonb
        AND jsonb_typeof(accepted_incident->'incident')='object'
        AND octet_length(accepted_incident::text)<=16384
    ) IS TRUE
);
END IF;
END $$;
