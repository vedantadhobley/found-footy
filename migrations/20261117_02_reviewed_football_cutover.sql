-- schema-hash: 475f247e0afd0a9a0aa7a8fd42766f709f658ee53fe49da2457a137ff2a1b11d
-- A reviewed cross-fixture cutover has one retry receipt without another operation table.
CREATE UNIQUE INDEX IF NOT EXISTS event_log_football_cutover_operation
    ON event_log ((payload->>'operation_id'))
    WHERE event_type='football.cutover_applied';

DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='event_log'::regclass AND conname='event_log_football_cutover_receipt') THEN
ALTER TABLE event_log ADD CONSTRAINT event_log_football_cutover_receipt CHECK (
    event_type <> 'football.cutover_applied' OR ((
        fixture_id IS NULL AND event_id IS NULL AND video_share_id IS NULL
        AND jsonb_typeof(payload)='object'
        AND jsonb_typeof(payload->'operation_id')='string'
        AND payload->>'operation_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND payload->>'operation_id' <> '00000000-0000-0000-0000-000000000000'
    ) IS TRUE)
);
END IF;
END $$;
