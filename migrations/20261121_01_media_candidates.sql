-- schema-hash: 941f4015e13332bf463061ddb8c6ccb55ff0b8737667cdcc82435c09763d9dd1
-- Retain source-native media identity without storing expiring download locators.
ALTER TABLE event_search_candidates ADD COLUMN IF NOT EXISTS source_ref JSONB;

DO $$ BEGIN
IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conrelid = 'event_search_candidates'::regclass
      AND conname = 'event_search_candidates_source_reference'
) THEN
ALTER TABLE event_search_candidates
ADD CONSTRAINT event_search_candidates_source_reference CHECK (
    source_ref IS NULL OR ((
        jsonb_typeof(source_ref) = 'object'
        AND source_ref - ARRAY['source', 'id', 'match_id', 'play_id']::text[] = '{}'::jsonb
        AND jsonb_typeof(source_ref->'source') = 'string'
        AND source_ref->>'source' IN ('twitter', 'espn')
        AND jsonb_typeof(source_ref->'id') = 'string'
        AND source_ref->>'id' ~ '^[1-9][0-9]{0,31}$'
        AND CASE source_ref->>'source'
            WHEN 'espn' THEN
                jsonb_typeof(source_ref->'match_id') = 'string'
                AND source_ref->>'match_id' ~ '^[1-9][0-9]{0,31}$'
                AND jsonb_typeof(source_ref->'play_id') = 'string'
                AND source_ref->>'play_id' ~ '^[1-9][0-9]{0,31}$'
                AND tweet_url = 'https://www.espn.com/video/clip/_/id/' || (source_ref->>'id')
            WHEN 'twitter' THEN
                NOT source_ref ? 'match_id'
                AND NOT source_ref ? 'play_id'
                AND tweet_url ~ ('^https://(x|twitter)[.]com/[^/?#]+/status/' || (source_ref->>'id') || '$')
            ELSE false
        END
    ) IS TRUE)
);
END IF;
END $$;
