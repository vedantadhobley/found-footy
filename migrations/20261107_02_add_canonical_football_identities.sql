-- schema-hash: 2685a1eecda7c4bdd28a10626d880a07d53ead74046d22e6e688f2bd9f5a7906
-- Add typed canonical entity namespaces; no legacy runtime is switched to local allocation.
CREATE SEQUENCE IF NOT EXISTS football_team_ids AS INTEGER NO CYCLE;
CREATE SEQUENCE IF NOT EXISTS football_player_ids AS INTEGER NO CYCLE;
CREATE SEQUENCE IF NOT EXISTS football_competition_ids AS INTEGER NO CYCLE;

CREATE TABLE IF NOT EXISTS football_teams (
    id INT PRIMARY KEY DEFAULT nextval('football_team_ids') CHECK (id > 0)
);
CREATE TABLE IF NOT EXISTS football_players (
    id INT PRIMARY KEY DEFAULT nextval('football_player_ids') CHECK (id > 0)
);
CREATE TABLE IF NOT EXISTS football_competitions (
    id INT PRIMARY KEY DEFAULT nextval('football_competition_ids') CHECK (id > 0),
    priority INT NOT NULL CHECK (priority > 0)
);

CREATE TABLE IF NOT EXISTS team_source_refs (
    source TEXT NOT NULL CHECK (source IN ('espn', 'api-football')),
    external_id TEXT NOT NULL CHECK (octet_length(external_id) BETWEEN 1 AND 128 AND external_id !~ '[[:space:][:cntrl:]]'),
    team_id INT NOT NULL REFERENCES football_teams(id),
    PRIMARY KEY (source, external_id),
    UNIQUE (source, team_id)
);
CREATE TABLE IF NOT EXISTS player_source_refs (
    source TEXT NOT NULL CHECK (source IN ('espn', 'api-football')),
    external_id TEXT NOT NULL CHECK (octet_length(external_id) BETWEEN 1 AND 128 AND external_id !~ '[[:space:][:cntrl:]]'),
    player_id INT NOT NULL REFERENCES football_players(id),
    PRIMARY KEY (source, external_id),
    UNIQUE (source, player_id)
);
CREATE TABLE IF NOT EXISTS competition_source_refs (
    source TEXT NOT NULL CHECK (source IN ('espn', 'api-football')),
    external_id TEXT NOT NULL CHECK (octet_length(external_id) BETWEEN 1 AND 128 AND external_id !~ '[[:space:][:cntrl:]]'),
    competition_id INT NOT NULL REFERENCES football_competitions(id),
    PRIMARY KEY (source, external_id),
    UNIQUE (source, competition_id)
);

-- UPDATE cannot retarget an already-reviewed binding. No delete/rebind API exists.
CREATE OR REPLACE FUNCTION guard_football_entity_ref() RETURNS trigger AS $$
BEGIN
    IF OLD IS DISTINCT FROM NEW THEN
        RAISE EXCEPTION 'football entity source binding is immutable' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='trg_team_source_refs_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_team_source_refs_identity BEFORE UPDATE ON team_source_refs
            FOR EACH ROW EXECUTE FUNCTION guard_football_entity_ref();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='trg_player_source_refs_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_player_source_refs_identity BEFORE UPDATE ON player_source_refs
            FOR EACH ROW EXECUTE FUNCTION guard_football_entity_ref();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='trg_competition_source_refs_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_competition_source_refs_identity BEFORE UPDATE ON competition_source_refs
            FOR EACH ROW EXECUTE FUNCTION guard_football_entity_ref();
    END IF;
END $$;

-- One bounded backfill routine shares the migration's exact DML with later
-- explicitly requested legacy-registration passes. The registry lock is also
-- taken by the local allocator. It does NOT intercept old raw-ID writers.
CREATE OR REPLACE FUNCTION backfill_legacy_football_identities() RETURNS void AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(7381240941004933444);

    IF EXISTS (SELECT 1 FROM fixtures WHERE home_team_id<=0 OR away_team_id<=0 OR league_id<=0)
        OR EXISTS (SELECT 1 FROM events WHERE source_occurrence_id IS NULL AND (team_id<=0 OR player_id<=0 OR assist_id<=0))
        OR EXISTS (SELECT 1 FROM team_aliases WHERE team_id<=0)
        OR EXISTS (SELECT 1 FROM tracked_teams_cache WHERE team_id<=0 OR league_id<=0) THEN
        RAISE EXCEPTION 'legacy football identity must be positive; backfill requires review' USING ERRCODE='23514';
    END IF;

    -- An already allocated native ID must not become a different legacy entity
    -- merely because a new provider integer happens to equal it.
    IF EXISTS (
        WITH ids AS (
            SELECT home_team_id id FROM fixtures UNION SELECT away_team_id FROM fixtures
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
        WITH ids AS (SELECT league_id id FROM fixtures UNION SELECT league_id FROM tracked_teams_cache)
        SELECT 1 FROM ids JOIN competition_source_refs r ON r.competition_id=ids.id
        WHERE NOT EXISTS (SELECT 1 FROM competition_source_refs old WHERE old.source='api-football' AND old.external_id=ids.id::text AND old.competition_id=ids.id)
    ) THEN
        RAISE EXCEPTION 'legacy competition identity conflicts with an existing source binding' USING ERRCODE='23514';
    END IF;

    INSERT INTO football_teams(id)
        SELECT home_team_id FROM fixtures UNION SELECT away_team_id FROM fixtures
        UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases
        UNION SELECT team_id FROM tracked_teams_cache ON CONFLICT DO NOTHING;
    INSERT INTO football_players(id)
        SELECT player_id FROM events WHERE player_id IS NOT NULL AND source_occurrence_id IS NULL
        UNION SELECT assist_id FROM events WHERE assist_id IS NOT NULL AND source_occurrence_id IS NULL ON CONFLICT DO NOTHING;
    INSERT INTO football_competitions(id,priority)
        SELECT league_id,league_id FROM fixtures UNION SELECT league_id,league_id FROM tracked_teams_cache
        ON CONFLICT DO NOTHING;

    INSERT INTO team_source_refs(source,external_id,team_id)
        SELECT 'api-football',id::text,id FROM football_teams
        WHERE id IN (SELECT home_team_id FROM fixtures UNION SELECT away_team_id FROM fixtures
            UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases UNION SELECT team_id FROM tracked_teams_cache)
        ON CONFLICT DO NOTHING;
    INSERT INTO player_source_refs(source,external_id,player_id)
        SELECT 'api-football',id::text,id FROM football_players
        WHERE id IN (SELECT player_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT assist_id FROM events WHERE source_occurrence_id IS NULL)
        ON CONFLICT DO NOTHING;
    INSERT INTO competition_source_refs(source,external_id,competition_id)
        SELECT 'api-football',id::text,id FROM football_competitions
        WHERE id IN (SELECT league_id FROM fixtures UNION SELECT league_id FROM tracked_teams_cache)
        ON CONFLICT DO NOTHING;

    -- ON CONFLICT must never turn an external-ID collision into a silent skip.
    IF EXISTS (
        WITH ids AS (SELECT home_team_id id FROM fixtures UNION SELECT away_team_id FROM fixtures
            UNION SELECT team_id FROM events WHERE source_occurrence_id IS NULL UNION SELECT team_id FROM team_aliases UNION SELECT team_id FROM tracked_teams_cache)
        SELECT 1 FROM ids LEFT JOIN team_source_refs r ON r.source='api-football' AND r.external_id=ids.id::text AND r.team_id=ids.id
        WHERE r.team_id IS NULL
    ) OR EXISTS (
        WITH ids AS (SELECT player_id id FROM events WHERE player_id IS NOT NULL AND source_occurrence_id IS NULL UNION SELECT assist_id FROM events WHERE assist_id IS NOT NULL AND source_occurrence_id IS NULL)
        SELECT 1 FROM ids LEFT JOIN player_source_refs r ON r.source='api-football' AND r.external_id=ids.id::text AND r.player_id=ids.id
        WHERE r.player_id IS NULL
    ) OR EXISTS (
        WITH ids AS (SELECT league_id id FROM fixtures UNION SELECT league_id FROM tracked_teams_cache)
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

-- Native clocks retain unknown precision; legacy rows keep their concrete minute.
ALTER TABLE events
    ALTER COLUMN minute DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS event_period TEXT NOT NULL DEFAULT '';
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='events_native_clock_check') THEN
        ALTER TABLE events ADD CONSTRAINT events_native_clock_check CHECK (
            (minute IS NOT NULL OR source_occurrence_id IS NOT NULL)
            AND (minute IS NULL OR minute >= 0)
            AND (extra IS NULL OR (extra >= 0 AND minute IS NOT NULL))
            AND event_period IN ('', 'first_half', 'second_half', 'extra_first', 'extra_second', 'shootout')
            AND (extra IS NULL OR extra = 0 OR event_period = '' OR
                minute = CASE event_period WHEN 'first_half' THEN 45 WHEN 'second_half' THEN 90
                    WHEN 'extra_first' THEN 105 WHEN 'extra_second' THEN 120 ELSE -1 END)
        );
    END IF;
END $$;
