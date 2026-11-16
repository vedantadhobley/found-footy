-- schema-hash: b1db4654be2038fd2ba7df985d0a0a715618edcf24fd5726177b0c6910c4c723
-- Retain verified reader routes and complete seed rosters without fabricating historical play evidence or transferring authority.
ALTER TABLE fixture_source_refs ADD COLUMN IF NOT EXISTS reader_league TEXT;
ALTER TABLE fixture_source_refs ADD COLUMN IF NOT EXISTS route_observed_at TIMESTAMPTZ;
ALTER TABLE fixture_source_refs ADD COLUMN IF NOT EXISTS play_observed_at TIMESTAMPTZ;
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='fixture_source_refs'::regclass AND conname='fixture_source_refs_route_check') THEN
ALTER TABLE fixture_source_refs ADD CONSTRAINT fixture_source_refs_route_check CHECK (
    (reader_league IS NULL AND route_observed_at IS NULL)
    OR (source='espn' AND reader_league IS NOT NULL AND route_observed_at IS NOT NULL
        AND external_id ~ '^[1-9][0-9]{0,11}$'
        AND octet_length(reader_league) <= 64
        AND reader_league ~ '^[a-z][a-z0-9_]{1,15}(\.[a-z0-9_]{1,32}){1,3}$'
        AND isfinite(route_observed_at))
);
END IF;
IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='fixture_source_refs'::regclass AND conname='fixture_source_refs_play_time_check') THEN
ALTER TABLE fixture_source_refs ADD CONSTRAINT fixture_source_refs_play_time_check CHECK (play_observed_at IS NULL OR isfinite(play_observed_at));
END IF;
END $$;
CREATE OR REPLACE FUNCTION guard_football_feed_metadata() RETURNS trigger AS $$
BEGIN
    IF OLD.play_observed_at IS NOT NULL AND NEW.play_observed_at IS DISTINCT FROM OLD.play_observed_at THEN
        RAISE EXCEPTION 'football play evidence is immutable' USING ERRCODE='23514';
    END IF;
    IF OLD.route_observed_at IS NOT NULL AND (
        NEW.route_observed_at IS NULL OR NEW.route_observed_at < OLD.route_observed_at
        OR (NEW.route_observed_at = OLD.route_observed_at AND NEW.reader_league IS DISTINCT FROM OLD.reader_league)
    ) THEN
        RAISE EXCEPTION 'football reader route is stale' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='trg_fixture_source_refs_feed_metadata' AND NOT tgisinternal) THEN
CREATE TRIGGER trg_fixture_source_refs_feed_metadata BEFORE UPDATE ON fixture_source_refs
    FOR EACH ROW EXECUTE FUNCTION guard_football_feed_metadata();
END IF;
END $$;
CREATE TABLE IF NOT EXISTS football_memberships (
    source TEXT NOT NULL CHECK (source='espn'),
    seed_slug TEXT NOT NULL CHECK (
        octet_length(seed_slug) <= 64 AND seed_slug ~ '^[a-z][a-z0-9_]{1,15}(\.[a-z0-9_]{1,32}){1,3}$'
    ),
    season INTEGER NOT NULL CHECK (season > 0),
    refreshed_at TIMESTAMPTZ NOT NULL CHECK (isfinite(refreshed_at)),
    teams JSONB NOT NULL,
    PRIMARY KEY(source,seed_slug,season),
    CONSTRAINT football_memberships_teams_check CHECK ((
        jsonb_typeof(teams)='array' AND jsonb_array_length(teams) BETWEEN 1 AND 4096
        AND octet_length(teams::text) <= 1048576
    ) IS TRUE)
);
