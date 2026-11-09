-- schema-hash: ac333fedcc691853a6a19dccbb427a56f24a26f6a513e63e9655ab28d1aeba6e
-- Preserve fixture creation provenance and allocate native canonical fixtures without enabling a live importer.
ALTER TABLE fixtures ADD COLUMN IF NOT EXISTS origin_source TEXT NOT NULL DEFAULT 'api-football';
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='fixtures_origin_source_check') THEN
        ALTER TABLE fixtures ADD CONSTRAINT fixtures_origin_source_check
            CHECK (origin_source IN ('api-football', 'espn'));
    END IF;
END $$;

CREATE OR REPLACE FUNCTION guard_fixture_origin_source() RETURNS trigger AS $$
BEGIN
    IF NEW.origin_source IS DISTINCT FROM OLD.origin_source THEN
        RAISE EXCEPTION 'fixture creation source is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='trg_fixtures_origin_source' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_fixtures_origin_source BEFORE UPDATE OF origin_source ON fixtures
            FOR EACH ROW EXECUTE FUNCTION guard_fixture_origin_source();
    END IF;
END $$;

-- Seeding cannot make later raw vendor-ID writers safe. Runtime cutover must retire them.
CREATE SEQUENCE IF NOT EXISTS football_fixture_ids AS BIGINT NO CYCLE;
SELECT setval('football_fixture_ids',GREATEST(COALESCE((SELECT max(id) FROM fixtures),1),(SELECT last_value FROM football_fixture_ids)),true);

-- Native-origin fixtures must never fabricate API-Football entity references.
CREATE OR REPLACE FUNCTION backfill_legacy_football_identities() RETURNS void AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(7381240941004933444);

    IF EXISTS (SELECT 1 FROM fixtures WHERE origin_source='api-football' AND (home_team_id<=0 OR away_team_id<=0 OR league_id<=0))
        OR EXISTS (SELECT 1 FROM events WHERE source_occurrence_id IS NULL AND (team_id<=0 OR player_id<=0 OR assist_id<=0))
        OR EXISTS (SELECT 1 FROM team_aliases WHERE team_id<=0)
        OR EXISTS (SELECT 1 FROM tracked_teams_cache WHERE team_id<=0 OR league_id<=0) THEN
        RAISE EXCEPTION 'legacy football identity must be positive; backfill requires review' USING ERRCODE='23514';
    END IF;

    -- An already allocated native ID must not become a different legacy entity
    -- merely because a new provider integer happens to equal it.
    IF EXISTS (
        WITH ids AS (
            SELECT home_team_id id FROM fixtures WHERE origin_source='api-football' UNION SELECT away_team_id FROM fixtures WHERE origin_source='api-football'
            UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases
            UNION SELECT team_id FROM tracked_teams_cache
        ) SELECT 1 FROM ids JOIN team_source_refs r ON r.team_id=ids.id
        WHERE NOT EXISTS (SELECT 1 FROM team_source_refs old WHERE old.source='api-football' AND old.external_id=ids.id::text AND old.team_id=ids.id)
    ) THEN
        RAISE EXCEPTION 'legacy team identity conflicts with an existing source binding' USING ERRCODE='23514';
    END IF;
    IF EXISTS (
        WITH ids AS (
            SELECT player_id id FROM events WHERE player_id IS NOT NULL AND source_occurrence_id IS NULL
            UNION SELECT assist_id FROM events WHERE assist_id IS NOT NULL AND source_occurrence_id IS NULL
        ) SELECT 1 FROM ids JOIN player_source_refs r ON r.player_id=ids.id
        WHERE NOT EXISTS (SELECT 1 FROM player_source_refs old WHERE old.source='api-football' AND old.external_id=ids.id::text AND old.player_id=ids.id)
    ) THEN
        RAISE EXCEPTION 'legacy player identity conflicts with an existing source binding' USING ERRCODE='23514';
    END IF;
    IF EXISTS (
        WITH ids AS (SELECT league_id id FROM fixtures WHERE origin_source='api-football' UNION SELECT league_id FROM tracked_teams_cache)
        SELECT 1 FROM ids JOIN competition_source_refs r ON r.competition_id=ids.id
        WHERE NOT EXISTS (SELECT 1 FROM competition_source_refs old WHERE old.source='api-football' AND old.external_id=ids.id::text AND old.competition_id=ids.id)
    ) THEN
        RAISE EXCEPTION 'legacy competition identity conflicts with an existing source binding' USING ERRCODE='23514';
    END IF;

    INSERT INTO football_teams(id)
        SELECT home_team_id FROM fixtures WHERE origin_source='api-football' UNION SELECT away_team_id FROM fixtures WHERE origin_source='api-football'
        UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases
        UNION SELECT team_id FROM tracked_teams_cache ON CONFLICT DO NOTHING;
    INSERT INTO football_players(id)
        SELECT player_id FROM events WHERE player_id IS NOT NULL AND source_occurrence_id IS NULL
        UNION SELECT assist_id FROM events WHERE assist_id IS NOT NULL AND source_occurrence_id IS NULL ON CONFLICT DO NOTHING;
    INSERT INTO football_competitions(id,priority)
        SELECT league_id,league_id FROM fixtures WHERE origin_source='api-football' UNION SELECT league_id,league_id FROM tracked_teams_cache
        ON CONFLICT DO NOTHING;

    INSERT INTO team_source_refs(source,external_id,team_id)
        SELECT 'api-football',id::text,id FROM football_teams
        WHERE id IN (SELECT home_team_id FROM fixtures WHERE origin_source='api-football' UNION SELECT away_team_id FROM fixtures WHERE origin_source='api-football'
            UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases UNION SELECT team_id FROM tracked_teams_cache)
        ON CONFLICT DO NOTHING;
    INSERT INTO player_source_refs(source,external_id,player_id)
        SELECT 'api-football',id::text,id FROM football_players
        WHERE id IN (SELECT player_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT assist_id FROM events WHERE source_occurrence_id IS NULL)
        ON CONFLICT DO NOTHING;
    INSERT INTO competition_source_refs(source,external_id,competition_id)
        SELECT 'api-football',id::text,id FROM football_competitions
        WHERE id IN (SELECT league_id FROM fixtures WHERE origin_source='api-football' UNION SELECT league_id FROM tracked_teams_cache)
        ON CONFLICT DO NOTHING;

    -- ON CONFLICT must never turn an external-ID collision into a silent skip.
    IF EXISTS (
        WITH ids AS (SELECT home_team_id id FROM fixtures WHERE origin_source='api-football' UNION SELECT away_team_id FROM fixtures WHERE origin_source='api-football'
            UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases UNION SELECT team_id FROM tracked_teams_cache)
        SELECT 1 FROM ids LEFT JOIN team_source_refs r ON r.source='api-football' AND r.external_id=ids.id::text AND r.team_id=ids.id
        WHERE r.team_id IS NULL
    ) OR EXISTS (
        WITH ids AS (SELECT player_id id FROM events WHERE player_id IS NOT NULL AND source_occurrence_id IS NULL UNION SELECT assist_id FROM events WHERE assist_id IS NOT NULL AND source_occurrence_id IS NULL)
        SELECT 1 FROM ids LEFT JOIN player_source_refs r ON r.source='api-football' AND r.external_id=ids.id::text AND r.player_id=ids.id
        WHERE r.player_id IS NULL
    ) OR EXISTS (
        WITH ids AS (SELECT league_id id FROM fixtures WHERE origin_source='api-football' UNION SELECT league_id FROM tracked_teams_cache)
        SELECT 1 FROM ids LEFT JOIN competition_source_refs r ON r.source='api-football' AND r.external_id=ids.id::text AND r.competition_id=ids.id
        WHERE r.competition_id IS NULL
    ) THEN
        RAISE EXCEPTION 'legacy source identity backfill requires review' USING ERRCODE='23514';
    END IF;

    -- Sequence advancement may survive rollback; skipped IDs are harmless.
    -- GREATEST prevents a repeated backfill from rewinding any allocation.
    PERFORM setval('football_team_ids', GREATEST(COALESCE((SELECT max(id) FROM football_teams),1), (SELECT last_value FROM football_team_ids)), true);
    PERFORM setval('football_player_ids', GREATEST(COALESCE((SELECT max(id) FROM football_players),1), (SELECT last_value FROM football_player_ids)), true);
    PERFORM setval('football_competition_ids', GREATEST(COALESCE((SELECT max(id) FROM football_competitions),1), (SELECT last_value FROM football_competition_ids)), true);
END $$ LANGUAGE plpgsql;

SELECT backfill_legacy_football_identities();
