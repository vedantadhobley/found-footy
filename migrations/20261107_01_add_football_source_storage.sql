-- schema-hash: ba4d5bb6b7df1ab47a315104f96a7605a7cdd3ad3bb0453b062567642c53015c
-- Add native source bindings and fenced reader state without enabling a provider.
-- Native source identity is internal. Canonical fixture/event IDs and all
-- historical media references stay unchanged; these tables do not select a
-- live provider or authorize the existing API-Football writer.
CREATE TABLE IF NOT EXISTS fixture_source_refs (
    source TEXT NOT NULL CHECK (source IN ('espn', 'api-football')),
    external_id TEXT NOT NULL,
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    is_current BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (source, external_id),
    CONSTRAINT fixture_source_refs_external_id_check CHECK (
        octet_length(external_id) BETWEEN 1 AND 128
        AND external_id !~ '[[:space:][:cntrl:]]'
    ),
    CONSTRAINT fixture_source_refs_identity_unique UNIQUE (source, external_id, fixture_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS fixture_source_refs_current
    ON fixture_source_refs (fixture_id, source) WHERE is_current;

-- An authority epoch is an immutable ownership assignment, not a timestamp,
-- health generation or reader reconnect counter.
CREATE TABLE IF NOT EXISTS fixture_source_authorities (
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    authority_epoch BIGINT NOT NULL CHECK (authority_epoch > 0),
    source TEXT NOT NULL,
    external_id TEXT NOT NULL,
    PRIMARY KEY (fixture_id, authority_epoch),
    CONSTRAINT fixture_source_authorities_ref_fkey
        FOREIGN KEY (source, external_id, fixture_id)
        REFERENCES fixture_source_refs (source, external_id, fixture_id)
        DEFERRABLE INITIALLY DEFERRED
);

-- This latest-only row holds one effective reader and bounded normalized
-- state. An expired ready flag is unusable: readers and writers must also
-- compare the database-time lease and expected authority/session fence.
CREATE TABLE IF NOT EXISTS fixture_source_state (
    fixture_id BIGINT PRIMARY KEY REFERENCES fixtures(id) ON DELETE CASCADE,
    authority_epoch BIGINT NOT NULL,
    session_generation BIGINT NOT NULL DEFAULT 0,
    session_id UUID,
    lease_until TIMESTAMPTZ,
    continuity BIGINT NOT NULL DEFAULT 0,
    delivery_ordinal BIGINT NOT NULL DEFAULT 0,
    wire_mid BIGINT NOT NULL DEFAULT 0,
    checkpoint_mid BIGINT NOT NULL DEFAULT 0,
    revision BIGINT NOT NULL DEFAULT 0,
    readiness TEXT NOT NULL DEFAULT 'unavailable',
    baseline BOOLEAN NOT NULL DEFAULT TRUE,
    normalized_observation JSONB,
    received_at TIMESTAMPTZ,
    wire_received_at TIMESTAMPTZ,
    delivery_hash BYTEA,
    CONSTRAINT fixture_source_state_authority_fkey
        FOREIGN KEY (fixture_id, authority_epoch)
        REFERENCES fixture_source_authorities (fixture_id, authority_epoch)
        DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fixture_source_state_session_check CHECK (
        (session_generation = 0 AND session_id IS NULL AND lease_until IS NULL
            AND continuity = 0 AND delivery_ordinal = 0 AND wire_mid = 0
            AND checkpoint_mid = 0 AND revision = 0 AND normalized_observation IS NULL
            AND received_at IS NULL AND wire_received_at IS NULL AND delivery_hash IS NULL)
        OR (session_generation > 0 AND session_id IS NOT NULL AND lease_until IS NOT NULL)
    ),
    CONSTRAINT fixture_source_state_versions_check CHECK (
        continuity >= 0 AND delivery_ordinal >= 0 AND wire_mid >= 0
        AND checkpoint_mid >= 0 AND checkpoint_mid <= wire_mid AND revision >= 0
    ),
    CONSTRAINT fixture_source_state_readiness_check CHECK (
        readiness IN ('catching_up', 'ready', 'unavailable')
        AND (readiness <> 'ready' OR (
            session_id IS NOT NULL AND normalized_observation IS NOT NULL AND continuity > 0
        ))
    ),
    CONSTRAINT fixture_source_state_observation_check CHECK (
        normalized_observation IS NULL OR (
            jsonb_typeof(normalized_observation) = 'object'
            AND normalized_observation->'version' = '1'::jsonb
            AND jsonb_typeof(normalized_observation->'observation') = 'object'
            AND octet_length(normalized_observation::text) <= 8388608
        ) IS TRUE
    ),
    CONSTRAINT fixture_source_state_hash_check CHECK (
        delivery_hash IS NULL OR octet_length(delivery_hash) = 32
    )
);

-- Source occurrence identity is match/play identity, not actor/clock or array
-- position. Application generations remain ordinary event UUIDs.
CREATE TABLE IF NOT EXISTS source_occurrences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    source TEXT NOT NULL,
    external_match_id TEXT NOT NULL,
    play_id TEXT NOT NULL,
    last_generation BIGINT NOT NULL DEFAULT 0 CHECK (last_generation >= 0),
    current_event_id UUID,
    current_generation BIGINT,
    CONSTRAINT source_occurrences_source_unique UNIQUE (source, external_match_id, play_id),
    CONSTRAINT source_occurrences_identity_unique UNIQUE (id, fixture_id),
    CONSTRAINT source_occurrences_ref_fkey
        FOREIGN KEY (source, external_match_id, fixture_id)
        REFERENCES fixture_source_refs (source, external_id, fixture_id)
        DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT source_occurrences_play_id_check CHECK (
        octet_length(play_id) BETWEEN 1 AND 128 AND play_id !~ '[[:space:][:cntrl:]]'
    ),
    CONSTRAINT source_occurrences_current_check CHECK (
        (current_event_id IS NULL AND current_generation IS NULL)
        OR (current_event_id IS NOT NULL AND current_generation IS NOT NULL
            AND current_generation > 0 AND current_generation <= last_generation)
    )
);

-- The native generation FK and the reverse current-event pointer form a
-- controlled cycle. Deferred NO ACTION checks allow fixture cascades and
-- same-transaction generation transitions without uncorrelated UUID pointers.
ALTER TABLE events
    ALTER COLUMN natural_key DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS source_occurrence_id UUID,
    ADD COLUMN IF NOT EXISTS source_generation BIGINT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'events_native_identity_unique') THEN
        ALTER TABLE events ADD CONSTRAINT events_native_identity_unique UNIQUE (source_occurrence_id, source_generation);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'events_source_binding_unique') THEN
        ALTER TABLE events ADD CONSTRAINT events_source_binding_unique UNIQUE (id, fixture_id, source_occurrence_id, source_generation);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'events_source_identity_check') THEN
        ALTER TABLE events ADD CONSTRAINT events_source_identity_check CHECK (
            (natural_key IS NOT NULL AND source_occurrence_id IS NULL AND source_generation IS NULL)
            OR (natural_key IS NULL AND source_occurrence_id IS NOT NULL
                AND source_generation IS NOT NULL AND source_generation > 0)
        );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'events_source_occurrence_fkey') THEN
        ALTER TABLE events ADD CONSTRAINT events_source_occurrence_fkey
            FOREIGN KEY (source_occurrence_id, fixture_id) REFERENCES source_occurrences (id, fixture_id)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'source_occurrences_current_event_fkey') THEN
        ALTER TABLE source_occurrences ADD CONSTRAINT source_occurrences_current_event_fkey
            FOREIGN KEY (current_event_id, fixture_id, id, current_generation)
            REFERENCES events (id, fixture_id, source_occurrence_id, source_generation)
            DEFERRABLE INITIALLY DEFERRED;
    END IF;
END $$;

-- Database guards keep historical bindings immutable even when callers use
-- raw SQL. Current aliases, reader state and occurrence-generation pointers
-- remain mutable only through their separate guarded repository operations.
CREATE OR REPLACE FUNCTION guard_football_source_identity() RETURNS trigger AS $$
BEGIN
    IF TG_TABLE_NAME = 'fixture_source_refs' THEN
        IF ROW(OLD.source, OLD.external_id, OLD.fixture_id)
            IS DISTINCT FROM ROW(NEW.source, NEW.external_id, NEW.fixture_id) THEN
            RAISE EXCEPTION 'fixture source identity is immutable' USING ERRCODE = '23514';
        END IF;
    ELSIF TG_TABLE_NAME = 'fixture_source_authorities' THEN
        IF OLD IS DISTINCT FROM NEW THEN
            RAISE EXCEPTION 'fixture source authority is immutable' USING ERRCODE = '23514';
        END IF;
    ELSIF TG_TABLE_NAME = 'source_occurrences' THEN
        IF ROW(OLD.id, OLD.fixture_id, OLD.source, OLD.external_match_id, OLD.play_id)
            IS DISTINCT FROM ROW(NEW.id, NEW.fixture_id, NEW.source, NEW.external_match_id, NEW.play_id) THEN
            RAISE EXCEPTION 'source occurrence identity is immutable' USING ERRCODE = '23514';
        END IF;
    ELSIF TG_TABLE_NAME = 'events' THEN
        IF ROW(OLD.source_occurrence_id, OLD.source_generation)
            IS DISTINCT FROM ROW(NEW.source_occurrence_id, NEW.source_generation) THEN
            RAISE EXCEPTION 'event source binding is immutable' USING ERRCODE = '23514';
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_fixture_source_refs_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_fixture_source_refs_identity BEFORE UPDATE ON fixture_source_refs
            FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_fixture_source_authorities_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_fixture_source_authorities_identity BEFORE UPDATE ON fixture_source_authorities
            FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_source_occurrences_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_source_occurrences_identity BEFORE UPDATE ON source_occurrences
            FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_events_source_identity' AND NOT tgisinternal) THEN
        CREATE TRIGGER trg_events_source_identity BEFORE UPDATE ON events
            FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
    END IF;
END $$;
