-- schema-hash: 47d1dc6aafd8c7c3995076856ac92021135e59756b3dbe63018dd626ed46a376
-- Preserve optional, bounded Firefox attachment identity independently of candidate outcomes.
ALTER TABLE event_search_candidates ADD COLUMN IF NOT EXISTS browser_media JSONB;

DO $$ BEGIN
IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conrelid = 'event_search_candidates'::regclass
      AND conname = 'event_search_candidates_browser_media'
) THEN
ALTER TABLE event_search_candidates ADD CONSTRAINT event_search_candidates_browser_media CHECK (
        browser_media IS NULL OR ((
            source_ref IS NULL
            AND tweet_url ~ '^https://x[.]com/[A-Za-z0-9_]{1,15}/status/[1-9][0-9]{17,21}$'
            AND jsonb_typeof(browser_media)='object' AND octet_length(browser_media::text)<=4096
            AND browser_media - ARRAY['media_id','source_status_id','decision','variants']::text[] = '{}'::jsonb
            AND jsonb_typeof(browser_media->'decision')='string'
            AND browser_media->>'decision' ~ '^[a-z_]{1,32}$'
            AND (NOT browser_media ? 'media_id' OR (
                jsonb_typeof(browser_media->'media_id')='string' AND browser_media->>'media_id' ~ '^[1-9][0-9]{17,21}$'))
            AND (NOT browser_media ? 'source_status_id' OR (
                jsonb_typeof(browser_media->'source_status_id')='string' AND browser_media->>'source_status_id' ~ '^[1-9][0-9]{17,21}$'))
            AND (NOT browser_media ? 'variants' OR (
                jsonb_typeof(browser_media->'variants')='array' AND jsonb_array_length(browser_media->'variants')<=16
                AND NOT browser_media @? '$.variants[*] ? (@.type() != "object" || !exists(@.width) || !exists(@.height) || !exists(@.bitrate))'
                AND NOT browser_media @? '$.variants[*].keyvalue() ? (@.value.type() != "number" || !(@.key == "width" || @.key == "height" || @.key == "bitrate"))'
            ))
        ) IS TRUE)
);
END IF;
END $$;
