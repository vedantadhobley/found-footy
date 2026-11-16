-- schema-hash: aa96fb3bdc0e56cebc123f739f83a2d89c9d46f651c5722051fbf06d7c142b87
-- Preserve ordered source terminal episodes without changing canonical display recency or inventing historical receipt times.
ALTER TABLE fixture_source_state ADD COLUMN IF NOT EXISTS terminal_since TIMESTAMPTZ;
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='fixture_source_state'::regclass AND conname='fixture_source_state_terminal_check') THEN
ALTER TABLE fixture_source_state ADD CONSTRAINT fixture_source_state_terminal_check CHECK (
    terminal_since IS NULL OR (session_generation > 0 AND isfinite(terminal_since))
);
END IF;
END $$;
