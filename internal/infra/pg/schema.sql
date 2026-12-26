-- found-footy initial schema
--
-- Source of truth for the Postgres schema. Applied by:
--   1. docker-compose.dev.yml: mounted into /docker-entrypoint-initdb.d/
--      so dev postgres provisions the schema on first startup (fresh
--      volume only — Postgres skips initdb.d when data dir is populated).
--   2. internal/infra/pg tests: passed to tcpostgres.WithInitScripts()
--      when spinning up ephemeral test containers.
--   3. cmd/migrate: ordered SQL files move durable databases between
--      snapshots; worker/API verify the embedded snapshot and ledger.
--
-- Derived from docs/design/rebuild-plan.md §3. This file is authoritative from
-- S2.2 onward; if the two diverge, this file wins and rebuild-plan.md
-- gets updated.

-- ────────────────────────────────────────────────────────────────
-- Extensions
-- ────────────────────────────────────────────────────────────────

CREATE EXTENSION IF NOT EXISTS pgcrypto;                    -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS unaccent;                    -- accent-insensitive public search
-- Note: pg_trgm was declared for a team_name fuzzy-match GIN index in
-- an earlier team_aliases shape. The new deterministic pipeline looks
-- up teams by exact team_id (API-Football), so trigram matching isn't
-- needed. Re-add if a future feature needs fuzzy string search.

-- ────────────────────────────────────────────────────────────────
-- Enums
-- ────────────────────────────────────────────────────────────────

-- Fixture lifecycle phase (our concept, derived from API status + our decisions)
CREATE TYPE fixture_state AS ENUM ('staging', 'active', 'completed');

-- Event type (API-Football's classification, title-cased)
-- API-Football uses lowercase 'subst'; ingest-side normalization title-cases
-- to match this enum before INSERT.
-- event_type is the DOMAIN classification (not raw vendor Type). Includes
-- `missed penalty` as a distinct domain type — the vendor sends this under
-- Type=Goal with Detail=Missed Penalty, but we classify it separately so
-- the UI can display "saved penalty" moments differently from goals.
-- Subst / Var currently parse but aren't stored (see TrackableEventType).
--
-- Casing policy (decisions.md 2026-07-09 lowercase-canonical entry):
-- ALL enum values across vendor + domain use lowercase, preserving
-- vendor's word separators (spaces) for multi-word values. Parse
-- normalizes at wire boundary so vendor's casing inconsistencies
-- (e.g., "Red Card" vs "Red card") don't propagate.
CREATE TYPE event_type AS ENUM ('goal', 'card', 'subst', 'var', 'missed penalty');

-- Video share state
CREATE TYPE share_state AS ENUM ('active', 'removed', 'superseded');

-- Removal reason for shares / events (why did we mark this removed)
CREATE TYPE removal_reason AS ENUM (
    'var',              -- VAR reversed the goal
    'policy',           -- manual policy decision
    'asset_gone'        -- underlying asset deleted (should be rare)
);

-- ────────────────────────────────────────────────────────────────
-- Trigger function
-- ────────────────────────────────────────────────────────────────

-- Auto-updating updated_at trigger shared by every table that carries an
-- updated_at column. Without this, updated_at DEFAULTs to NOW() at INSERT
-- but never advances on UPDATE (Postgres does not update a DEFAULT'd
-- column on UPDATE the way MySQL's ON UPDATE clause would).
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END $$ LANGUAGE plpgsql;

-- ────────────────────────────────────────────────────────────────
-- Tables (in dependency order)
-- ────────────────────────────────────────────────────────────────

-- 1. fixtures — one row per match, lifecycle state in a column
CREATE TABLE fixtures (
    id BIGINT PRIMARY KEY,                                  -- canonical fixture number; retained legacy IDs stay unchanged
    origin_source TEXT NOT NULL DEFAULT 'api-football'
        CONSTRAINT fixtures_origin_source_check CHECK (origin_source IN ('api-football', 'espn')),
    state fixture_state NOT NULL DEFAULT 'staging',

    -- API-reported (refreshed on each monitor poll for state='active')
    api_status_short TEXT NOT NULL,                         -- 'NS', '1H', 'FT', etc.
    api_status_long TEXT NOT NULL,
    api_elapsed INT,                                        -- match minute (nullable pre-kickoff)
    api_extra INT,                                          -- stoppage time
    kickoff TIMESTAMPTZ NOT NULL,
    home_team_id INT NOT NULL,
    home_team_name TEXT NOT NULL,
    away_team_id INT NOT NULL,
    away_team_name TEXT NOT NULL,
    league_id INT NOT NULL,
    league_name TEXT NOT NULL,
    league_season INT NOT NULL,
    -- Vendor display facts for the portal's competition line (api league.*).
    league_country TEXT NOT NULL DEFAULT '',                -- 'World', 'USA', 'England'
    league_round TEXT NOT NULL DEFAULT '',                  -- 'Group Stage - 1', 'Regular Season - 12'
    home_score INT,
    away_score INT,
    -- Penalty shootout result (api score.penalty). Nullable — non-null only on
    -- a shootout; the rest of the score breakdown (HT/FT/ET) stays dropped.
    home_penalty INT,
    away_penalty INT,
    -- Winner data. Ordinary play derives this from score; exceptional terminal
    -- outcomes use the provider flags because aggregate score is unreliable.
    home_winner BOOLEAN,
    away_winner BOOLEAN,

    -- Our enhancement fields
    activated_at TIMESTAMPTZ,                               -- when we moved to 'active'
    completed_at TIMESTAMPTZ,                               -- when we moved to 'completed'
    terminal_observed_at TIMESTAMPTZ,                       -- first terminal poll in current uninterrupted run
    last_activity_at TIMESTAMPTZ,                           -- for frontend sort ordering
    last_polled_at TIMESTAMPTZ,                             -- most recent monitor cycle

    -- Legacy completion counter retained for one rollback window. The Go
    -- system no longer reads or writes it; a later cleanup migration drops it.
    completion_counter INT NOT NULL DEFAULT 0
        CHECK (completion_counter >= 0 AND completion_counter <= 3),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        (state = 'staging' AND activated_at IS NULL AND completed_at IS NULL) OR
        (state = 'active' AND activated_at IS NOT NULL AND completed_at IS NULL) OR
        (state = 'completed' AND activated_at IS NOT NULL AND completed_at IS NOT NULL)
    ),
    CONSTRAINT fixtures_terminal_observation_state
        CHECK (terminal_observed_at IS NULL OR state IN ('active', 'completed'))
);

CREATE INDEX fixtures_staging_by_kickoff ON fixtures (kickoff) WHERE state = 'staging';
CREATE INDEX fixtures_active_by_polled ON fixtures (last_polled_at) WHERE state = 'active';
CREATE INDEX fixtures_completed_recent ON fixtures (completed_at DESC) WHERE state = 'completed';
CREATE INDEX fixtures_completed_by_kickoff ON fixtures (kickoff DESC) WHERE state = 'completed';

CREATE TRIGGER trg_fixtures_updated_at
    BEFORE UPDATE ON fixtures
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Creation provenance is not current source authority and cannot be rewritten
-- by a reviewed crosswalk or later provider transfer.
CREATE OR REPLACE FUNCTION guard_fixture_origin_source() RETURNS trigger AS $$
BEGIN
    IF NEW.origin_source IS DISTINCT FROM OLD.origin_source THEN
        RAISE EXCEPTION 'fixture creation source is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_fixtures_origin_source
    BEFORE UPDATE OF origin_source ON fixtures
    FOR EACH ROW EXECUTE FUNCTION guard_fixture_origin_source();

-- 2. events — one row per API-reported event, per-fixture unique on natural key
CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,

    -- Natural key: unique per fixture, human-readable
    natural_key TEXT,                                       -- legacy '{team_id}_{player_id}_{type}_{seq}' only
    source_occurrence_id UUID,                              -- native source match/play identity; FK declared below
    source_generation BIGINT,                               -- positive native application generation

    -- API-reported
    event_type event_type NOT NULL,
    detail TEXT NOT NULL,                                   -- 'Normal Goal', 'Yellow Card', etc.
    team_id INT NOT NULL,
    team_name TEXT NOT NULL,
    player_id INT,                                          -- nullable: API sometimes reports goals with unknown player
    player_name TEXT,
    assist_id INT,                                          -- nullable: the assisting player (API-Football 'assist' field); NULL when none
    assist_name TEXT,                                       -- searchable alongside scorer / team / league via GET /api/v1/search
    minute INT NOT NULL,
    extra INT,

    -- Our enhancement fields
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Symmetric debounce counter (0..3). Insert seeds it to 1.
    -- Presence votes increment (cap 3). Absence votes decrement (floor 0).
    -- On first crossing of 3: downstream_triggered flips TRUE (one-way).
    -- On hitting 0: event auto-removed (soft-delete) — see removed below.
    debounce_count INT NOT NULL DEFAULT 1
        CHECK (debounce_count BETWEEN 0 AND 3),
    downstream_triggered BOOLEAN NOT NULL DEFAULT FALSE,
    -- Legacy monitor_complete kept for backward compat during transition;
    -- downstream_triggered is the authoritative signal going forward.
    monitor_complete BOOLEAN NOT NULL DEFAULT FALSE,
    download_complete BOOLEAN NOT NULL DEFAULT FALSE,       -- 10 download attempts fired
    removed BOOLEAN NOT NULL DEFAULT FALSE,
    removed_reason removal_reason,
    removed_at TIMESTAMPTZ,

    -- Telemetry (Phase 1 from audit) — flexible JSONB for evolving structure
    telemetry JSONB,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (fixture_id, natural_key),                       -- prevents duplicate detection races
    CONSTRAINT events_identity_unique UNIQUE (id, fixture_id),
    CONSTRAINT events_removed_state CHECK (
        (removed = FALSE AND removed_reason IS NULL AND removed_at IS NULL) OR
        (removed = TRUE AND removed_reason IS NOT NULL AND removed_at IS NOT NULL)
    )
);

CREATE INDEX events_fixture ON events (fixture_id);
CREATE INDEX events_pending_work ON events (fixture_id)
    WHERE NOT removed AND (NOT monitor_complete OR NOT download_complete);
CREATE INDEX events_by_first_seen ON events (first_seen_at DESC);

CREATE TRIGGER trg_events_updated_at
    BEFORE UPDATE ON events
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. event_monitor_workflows — 3-poll debounce tracking, idempotent
CREATE TABLE event_monitor_workflows (
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (event_id, workflow_id)
);

-- 4. event_download_workflows — 10-download completion tracking with typed failure class
CREATE TABLE event_download_workflows (
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    outcome_class TEXT,                                     -- typed error class if failed, NULL if succeeded
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (event_id, workflow_id)
);

-- 5. event_drop_workflows — 3-drop VAR-detection tracking
CREATE TABLE event_drop_workflows (
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    workflow_id TEXT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (event_id, workflow_id)
);

-- 6. event_downstream_workflows — the pluggable fixture-completion
-- checklist. Every downstream workflow (Discovery, DownloadWorkflow-N,
-- UploadWorkflow, future sentiment analysis, etc.) registers a row at
-- START with completed_at=NULL and UPDATEs completed_at when it exits.
--
-- Fixture completion asks: any rows for any event in this fixture where
-- completed_at IS NULL? If yes, fixture stays active (downstream still
-- writing). If no, fixture is a candidate to complete (given API status
-- Terminal + counter satisfied + all events debounce-settled).
--
-- Pluggability: adding a new downstream workflow type requires ZERO
-- schema change — just pick a new workflow_type string. See
-- docs/design/proposals/completion-contract.md.
--
-- Coexistence note: event_download_workflows (above) tracks the 10-
-- download registration threshold specifically. As of the 2026-07-11
-- completion contract, new downstream workflows should register here
-- instead — event_download_workflows may be consolidated into this
-- table when O4 lands.
CREATE TABLE event_downstream_workflows (
    event_id      UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    workflow_type TEXT NOT NULL,                             -- 'discovery', 'download', 'upload', 'sentiment', ...
    workflow_id   TEXT NOT NULL,                             -- Temporal workflow ID
    started_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at  TIMESTAMPTZ,                               -- NULL = still in flight
    outcome_class TEXT,                                      -- 'success', 'failed_geo_restricted', 'timeout', ...
    metadata      JSONB,                                     -- workflow-type-specific extras
    PRIMARY KEY (event_id, workflow_type, workflow_id)
);

-- Partial index optimized for the "any in-flight?" completion check.
CREATE INDEX event_downstream_workflows_pending
    ON event_downstream_workflows (event_id)
    WHERE completed_at IS NULL;

-- 7a. video_assets — accepted byte-variant store, one row per distinct MD5 per EVENT.
--    Active rows with superseded_by=NULL are the canonical public roots. Retired rows
--    preserve the exact source variant and current ownership; reselection receipts
--    preserve prior topology. Graph connectivity never proves perceptual identity.
--    Dedup is scoped to the event and NEVER across events. Cross-event / per-fixture
--    dedup is dead: tried in Python, rejected — it collapsed genuinely-distinct goals
--    (visually-similar broadcast clips: same stadium, camera, celebration) into one and
--    dropped legitimate videos. Cross-event clip-bleed is instead handled by timestamp
--    extraction (the clock check rejects a clip whose broadcast minute doesn't match the
--    event's reported minute). See decisions.md 2026-07-25.
--
--    DEDUP LIVES IN WORKFLOW CODE, NOT HERE (2026-08-03, #166). Perceptual dedup is a
--    FUZZY sliding-window match over the per-frame hash SEQUENCE (offset/gap-tolerant) —
--    which no SQL constraint can express. The EventWorkflow consumer decides dedup
--    in-memory BEFORE insert, so the DB only enforces what it honestly can: exact-byte
--    uniqueness via UNIQUE (event_id, md5). frame_hashes is stored as a queryable RECORD
--    (debugging / re-dedup / analysis), NOT as a decision-maker. The old single
--    perceptual_hash + UNIQUE (event_id, perceptual_hash) + LSH prefix scheme is gone.
CREATE TABLE video_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- event_id is the dedup scope; fixture_id is a denormalized convenience for the
    -- object path + retention queries (an event never changes fixtures, so they can't disagree).
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,

    -- Storage
    s3_bucket TEXT NOT NULL,
    s3_key TEXT NOT NULL,                                   -- computed from (fixture_id, id); the uuid id guarantees uniqueness
    object_reclaimed_at TIMESTAMPTZ,                        -- successful idempotent Garage delete; NULL means bytes may remain

    -- Content identity
    md5 BYTEA NOT NULL,                                     -- 16-byte whole-file digest of retained representative bytes
    media_fingerprint TEXT,                                 -- versioned encoded-media identity; NULL for legacy/unsupported inputs
    hash_version TEXT NOT NULL DEFAULT 'dhash-v1-unversioned'
        CHECK (hash_version <> ''),                          -- algorithm + preprocessing + sample interval. Default keeps rolling migration safe for the old binary.
    frame_hashes BYTEA NOT NULL,                            -- per-frame dHash sequence: 8 bytes (big-endian uint64) each. Record only — dedup is in workflow code.

    -- Metadata
    width INT NOT NULL,
    height INT NOT NULL,
    duration_ms INT NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    bitrate INT,
    frame_rate DOUBLE PRECISION,
    aspect_ratio REAL GENERATED ALWAYS AS (width::REAL / height::REAL) STORED,

    -- Cached direct accepted-source support on selection-enabled live roots;
    -- older histories retain assigned credit. Scores may overlap across roots.
    -- Exact per-MD5 observations derive from candidate observed_asset_id.
    popularity INT NOT NULL DEFAULT 1,

    -- Direct supersession decision (dedup merge / re-encode / quality replacement,
    -- within one event). Following edges resolves a public root; it does not make
    -- dHash matching transitive.
    superseded_by UUID,

    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (event_id, md5),                                 -- exact-byte dedup + insert idempotency within an event
    CONSTRAINT video_assets_media_fingerprint_format CHECK (
        media_fingerprint IS NULL OR media_fingerprint ~ '^media-v[12]:[0-9a-f]{64}$'
    ),
    CONSTRAINT video_assets_identity_event_unique UNIQUE (id, event_id),
    CONSTRAINT video_assets_identity_event_fixture_unique UNIQUE (id, event_id, fixture_id),
    CONSTRAINT video_assets_event_fixture_fkey
        FOREIGN KEY (event_id, fixture_id)
        REFERENCES events (id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT video_assets_superseded_identity_fkey
        FOREIGN KEY (superseded_by, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id)
        ON DELETE SET NULL (superseded_by),
    CONSTRAINT video_assets_media_shape CHECK (
        octet_length(md5) = 16 AND
        octet_length(frame_hashes) >= 8 AND
        octet_length(frame_hashes) % 8 = 0 AND
        width > 0 AND height > 0 AND duration_ms > 0 AND
        file_size_bytes > 0 AND
        (bitrate IS NULL OR bitrate > 0)
    ),
    CONSTRAINT video_assets_popularity_positive CHECK (popularity >= 1),
    CONSTRAINT video_assets_frame_rate_positive CHECK (frame_rate IS NULL OR frame_rate > 0),
    CONSTRAINT video_assets_supersession_not_self CHECK (superseded_by IS NULL OR superseded_by <> id),
    CONSTRAINT video_assets_reclaimed_after_seen
        CHECK (object_reclaimed_at IS NULL OR object_reclaimed_at >= first_seen_at)
);

CREATE INDEX video_assets_event_popularity ON video_assets (event_id, popularity DESC)
    WHERE superseded_by IS NULL;
CREATE UNIQUE INDEX video_assets_event_media_fingerprint
    ON video_assets (event_id, media_fingerprint)
    WHERE media_fingerprint IS NOT NULL;
CREATE INDEX video_assets_unreclaimed_event ON video_assets (event_id)
    WHERE object_reclaimed_at IS NULL;
CREATE INDEX video_assets_unreclaimed_fixture_event ON video_assets (fixture_id, event_id)
    WHERE object_reclaimed_at IS NULL;

-- Accepted evaluations remain attached to exact bytes after supersession and
-- Temporal expiry. No historical evidence is fabricated during migration.
CREATE TABLE video_asset_validations (
    id UUID PRIMARY KEY,
    asset_id UUID NOT NULL,
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,
    evidence JSONB NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT video_asset_validations_asset_fkey
        FOREIGN KEY (asset_id, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT video_asset_validations_evidence CHECK ((
        jsonb_typeof(evidence) = 'object'
        AND ((evidence->'version' = '1'::jsonb AND octet_length(evidence::text) <= 16384)
             OR (evidence->'version' = '2'::jsonb AND octet_length(evidence::text) <= 65536
                 AND jsonb_typeof(evidence->'observation') = 'object'
                 AND jsonb_typeof(evidence#>'{observation,reused}') = 'boolean'
                 AND jsonb_typeof(evidence#>'{observation,observation}') = 'object'
                 AND evidence#>'{observation,observation,version}' = '1'::jsonb
                 AND evidence#>>'{observation,observation,key}' ~ '^[0-9a-f]{64}$'
                 AND jsonb_typeof(evidence#>'{observation,observation,manifest}') = 'object'
                 AND jsonb_array_length(evidence->'frames') = 3
                 AND evidence#>'{observation,observation,frames}' = evidence->'frames'))
        AND evidence->>'id' = id::text
        AND evidence->>'event_id' = event_id::text
        AND evidence->>'fixture_id' = fixture_id::text
        AND evidence->'version' IN ('1'::jsonb, '2'::jsonb)
        AND jsonb_typeof(evidence->'frames') = 'array'
        AND jsonb_array_length(evidence->'frames') BETWEEN 1 AND 3
        AND evidence#>>'{evaluation,Outcome}' IN ('verified', 'unverified')
    ) IS TRUE)
);
CREATE INDEX video_asset_validations_asset ON video_asset_validations (asset_id, recorded_at, id);
-- Selection reads one event's earliest evaluations without scanning retained history.
CREATE INDEX video_asset_validations_event ON video_asset_validations (event_id, asset_id, recorded_at, id);

-- Reversible selection receipts preserve previous topology and bind retries.
-- Dense hashes and validation payloads stay in their existing owning tables.
CREATE TABLE video_selection_commits (
    id UUID PRIMARY KEY,
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,
    request_hash TEXT NOT NULL,
    snapshot_hash TEXT NOT NULL,
    policy JSONB NOT NULL,
    before_state JSONB NOT NULL,
    result JSONB NOT NULL,
    committed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT video_selection_commits_event_fkey
        FOREIGN KEY (event_id, fixture_id) REFERENCES events (id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT video_selection_commits_record CHECK ((
        request_hash ~ '^[0-9a-f]{64}$' AND snapshot_hash ~ '^[0-9a-f]{64}$'
        AND jsonb_typeof(policy) = 'object'
        AND jsonb_typeof(before_state) = 'array'
        AND jsonb_typeof(result) = 'object'
        AND result#>>'{Plan,Version}' IN ('direct-restoration-v1', 'direct-restoration-support-v2')
        AND octet_length(before_state::text) <= 1048576
        AND octet_length(result::text) <= 1048576
    ) IS TRUE)
);
CREATE INDEX video_selection_commits_event ON video_selection_commits(event_id,committed_at,id);

-- 7b. video_shares — public share IDs. Public rank is derived at read time.
CREATE TABLE video_shares (
    id TEXT PRIMARY KEY,                                    -- 's_<12-hex>', public
    asset_id UUID NOT NULL,
    event_id UUID NOT NULL,

    -- Validation snapshot at share creation time
    timestamp_verified BOOLEAN NOT NULL,
    extracted_minute INT,

    -- State
    state share_state NOT NULL DEFAULT 'active',
    removed_reason removal_reason,
    removed_at TIMESTAMPTZ,

    -- Pre-FF-066 ranking compatibility. New histories append a collision-free
    -- value but public reads ignore it; remove after old histories age out.
    rank INT NOT NULL CHECK (rank >= 1),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- 'superseded' = replaced by a higher-quality/consolidated clip; not a
    -- removal (no reason), still resolvable for direct-URL play, just not listed.
    CONSTRAINT video_shares_asset_event_fkey
        FOREIGN KEY (asset_id, event_id)
        REFERENCES video_assets (id, event_id) ON DELETE RESTRICT,
    CONSTRAINT video_shares_removed_state CHECK (
        (state IN ('active', 'superseded') AND removed_reason IS NULL AND removed_at IS NULL) OR
        (state = 'removed' AND removed_reason IS NOT NULL AND removed_at IS NOT NULL)
    )
);

-- Compatibility invariant for old histories that still rebalance stored rank.
CREATE UNIQUE INDEX video_shares_event_rank_active
    ON video_shares (event_id, rank)
    WHERE state = 'active';

-- One public share per event/asset. This is the retry and concurrency
-- invariant for placement; the rank column/index above remains temporarily
-- for pre-FF-066 Temporal histories, while public rank is derived at read time.
CREATE UNIQUE INDEX video_shares_event_asset
    ON video_shares (event_id, asset_id);

CREATE INDEX video_shares_event ON video_shares (event_id);
CREATE INDEX video_shares_asset ON video_shares (asset_id);

-- Generic exact-input observations contain extraction facts, never event verdicts.
CREATE TABLE vision_observations (
    id UUID PRIMARY KEY,
    input_key TEXT NOT NULL UNIQUE,
    manifest JSONB NOT NULL,
    policy JSONB NOT NULL,
    state TEXT NOT NULL,
    owner_token UUID,
    lease_until TIMESTAMPTZ,
    attempts INT NOT NULL DEFAULT 0,
    not_before TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    result JSONB,
    failure_stage TEXT NOT NULL DEFAULT '',
    failure_class TEXT NOT NULL DEFAULT '',
    CONSTRAINT vision_observations_identity_check CHECK ((
        input_key ~ '^[0-9a-f]{64}$'
        AND jsonb_typeof(manifest)='object' AND octet_length(manifest::text)<=32768
        AND manifest->'version'='1'::jsonb
        AND manifest->>'media_identity' ~ '^(encoded:media-v[12]:[0-9a-f]{64}|raw-md5:[0-9a-f]{32})$'
        AND jsonb_typeof(manifest->'images')='array' AND jsonb_array_length(manifest->'images')=3
        AND jsonb_typeof(manifest->'contract')='object'
        AND jsonb_typeof(policy)='object' AND octet_length(policy::text)<=262144
        AND policy->'version'='1'::jsonb AND policy->'enabled'='true'::jsonb
        AND jsonb_typeof(policy->'schema')='string'
        AND policy->'max_model_attempts' IN ('1'::jsonb,'2'::jsonb,'3'::jsonb)
    ) IS TRUE),
    CONSTRAINT vision_observations_attempts_check CHECK (attempts BETWEEN 0 AND 3),
    CONSTRAINT vision_observations_times_check CHECK (
        isfinite(created_at) AND isfinite(not_before) AND isfinite(expires_at)
        AND expires_at>=created_at AND not_before>=created_at
        AND (lease_until IS NULL OR (isfinite(lease_until) AND lease_until>=created_at))
        AND (completed_at IS NULL OR (isfinite(completed_at) AND completed_at>=created_at))
    ),
    CONSTRAINT vision_observations_state_check CHECK ((
        length(failure_stage)<=64 AND length(failure_class)<=64
        AND ((state='pending' AND result IS NULL AND completed_at IS NULL
              AND (lease_until IS NULL OR (owner_token IS NOT NULL AND attempts>0)))
          OR (state='failed' AND result IS NULL AND completed_at IS NULL
              AND lease_until IS NULL AND attempts>0 AND failure_stage<>'' AND failure_class<>'')
          OR (state='ready' AND lease_until IS NULL AND owner_token IS NOT NULL AND attempts>0
              AND failure_stage='' AND failure_class=''
              AND completed_at IS NOT NULL AND expires_at>=completed_at
              AND jsonb_typeof(result)='object' AND octet_length(result::text)<=32768
              AND result->>'id'=id::text AND result->>'key'=input_key
              AND result->'manifest'=manifest
              AND jsonb_typeof(result->'frames')='array' AND jsonb_array_length(result->'frames')=3
              AND jsonb_typeof(result#>'{frames,0,soccer}')='boolean' AND jsonb_typeof(result#>'{frames,0,screen}')='boolean'
              AND jsonb_typeof(result#>'{frames,1,soccer}')='boolean' AND jsonb_typeof(result#>'{frames,1,screen}')='boolean'
              AND jsonb_typeof(result#>'{frames,2,soccer}')='boolean' AND jsonb_typeof(result#>'{frames,2,screen}')='boolean'
              AND jsonb_typeof(result->'origin')='object'
              AND jsonb_typeof(result->'observed_at')='string'))
    ) IS TRUE)
);
CREATE INDEX vision_observations_expiry ON vision_observations(expires_at,id);

-- 7b. event_search_candidates — Discovery workflow's raw candidate log.
--
-- Every video-carrying tweet DiscoveryWorkflow surfaces via a
-- /search call gets one row here — accepted or later rejected, we
-- want the audit trail. Enables post-hoc learning ("did our query
-- surface the tweet with the good goal video? was it discarded by
-- V-phase LLM validation or dedup?") without re-running historical
-- searches (which don't reliably reproduce past-window results, per
-- decisions.md 2026-07-22).
--
-- Per twitter-search-query.md D5 + 2026-07-23 sign-off: Discovery
-- runs a fixed number of attempts (config DISCOVERY_MAX_ATTEMPTS,
-- default 15) × 60 s spacing. search_attempt is the attempt number
-- (1..N; the CHECK below bounds it at 20 as a sanity ceiling) that
-- produced this candidate — attempts 2+
-- typically insert very few new rows because our T/c consecutive-
-- already-seen scroll stop terminates the search early once we hit
-- the exclude_urls tail.
--
-- Uniqueness: (event_id, tweet_url) — the same tweet can't be
-- re-inserted for the same event across attempts. The V-phase decision
-- fields (outcome_class / reject_reason / outcome_detail / outcome_at)
-- anticipated here SHIPPED 2026-08-15 (#181); the EventWorkflow consumer
-- stamps them at each candidate's terminal branch.
CREATE TABLE event_search_candidates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL,
    fixture_id BIGINT NOT NULL,

    -- Search context — which attempt surfaced this candidate.
    search_attempt INT NOT NULL CHECK (search_attempt BETWEEN 1 AND 20),
    query TEXT NOT NULL,                                    -- the exact query string; useful for observability + query-tuning audits

    -- Historical field names retain Temporal and audit compatibility. The
    -- page URL is stable public identity, never the media resolver selector.
    tweet_url TEXT NOT NULL,
    tweet_text TEXT NOT NULL DEFAULT '',
    video_page_url TEXT NOT NULL,
    duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    username TEXT NOT NULL DEFAULT '',
    age_minutes_at_discovery DOUBLE PRECISION,              -- extracted from time[datetime] at scrape time; NULL if Twitter didn't render it
    -- NULL preserves the historical Twitter resolver. Explicit references
    -- retain only source-native identity; fresh signed media URLs are resolved
    -- at download time and never become durable candidate identity.
    source_ref JSONB,
    -- Firefox attachment identity and numeric rendition hints, not response bodies or signed URLs.
    browser_media JSONB,
    -- Only pending callers protect a generation; terminal audit carries its own provenance.
    vision_processing JSONB,
    vision_observation_id UUID REFERENCES vision_observations(id) ON DELETE RESTRICT,

    discovered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Per-candidate terminal outcome (#181) — the V-phase decision fields the
    -- table comment above anticipated. The EventWorkflow consumer stamps these
    -- as each candidate reaches a terminal branch (previously dropped). Answers
    -- "why did this goal's candidates fail?" as a query; outcome_at minus
    -- discovered_at is the availability-decay clock.
    outcome_class TEXT NOT NULL DEFAULT 'pending'
        CHECK (outcome_class IN ('pending', 'promoted', 'duplicate', 'superseded', 'rejected', 'failed')),
    reject_reason TEXT,                                     -- stable slug when rejected/failed (geo_restricted, aspect_too_narrow_*, a vision reason); NULL otherwise
    outcome_detail JSONB,                                   -- specifics: {aspect} / {soccer_votes, screen_votes, frame_count} / {asset_id, verified}
    outcome_at TIMESTAMPTZ,                                 -- when the terminal outcome was recorded; NULL while pending

    -- Accepted media asset represented by this sighting. The raw download's
    -- MD5 is separate because metadata-only MP4 variants may share one asset.
    -- NULL remains valid for rejected/failed and pre-migration audit rows.
    observed_asset_id UUID,
    raw_md5 BYTEA CHECK (raw_md5 IS NULL OR octet_length(raw_md5) = 16),

    -- One canonical routing destination, also used for legacy assigned credit.
    -- Selection-enabled popularity derives from observed_asset_id and direct
    -- matches, not exclusive ownership. Routing never changes the observation.
    -- NULL remains valid for rejected/failed and pre-migration audit rows.
    credited_asset_id UUID,

    UNIQUE (event_id, tweet_url),                           -- same tweet can't re-insert across attempts
    CONSTRAINT event_search_candidates_event_fixture_fkey
        FOREIGN KEY (event_id, fixture_id)
        REFERENCES events (id, fixture_id) ON DELETE CASCADE,
    CONSTRAINT event_search_candidates_credited_identity_fkey
        FOREIGN KEY (credited_asset_id, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id) ON DELETE RESTRICT,
    CONSTRAINT event_search_candidates_observed_identity_fkey
        FOREIGN KEY (observed_asset_id, event_id, fixture_id)
        REFERENCES video_assets (id, event_id, fixture_id) ON DELETE RESTRICT,
    CONSTRAINT event_search_candidates_duration_nonnegative CHECK (duration_seconds >= 0),
    CONSTRAINT event_search_candidates_age_nonnegative CHECK (
        age_minutes_at_discovery IS NULL OR age_minutes_at_discovery >= 0
    ),
    CONSTRAINT event_search_candidates_vision_binding_check CHECK (
        (vision_processing IS NULL AND vision_observation_id IS NULL) OR ((
            outcome_class='pending' AND vision_observation_id IS NOT NULL
            AND jsonb_typeof(vision_processing)='object'
            AND octet_length(vision_processing::text)<=524288
            AND vision_processing->>'observation_id'=vision_observation_id::text
            AND vision_processing->>'event_id'=event_id::text
            AND vision_processing->>'fixture_id'=fixture_id::text
            AND vision_processing->>'tweet_url'=tweet_url
            AND vision_processing->>'key' ~ '^[0-9a-f]{64}$'
        ) IS TRUE)
    ),
    CONSTRAINT event_search_candidates_browser_media CHECK (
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
    ),
    CONSTRAINT event_search_candidates_source_reference CHECK (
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
    )
);

CREATE INDEX event_search_candidates_event
    ON event_search_candidates (event_id);
CREATE INDEX event_search_candidates_fixture
    ON event_search_candidates (fixture_id);
CREATE INDEX event_search_candidates_discovered_at
    ON event_search_candidates (discovered_at);
CREATE INDEX event_search_candidates_credited_asset
    ON event_search_candidates (credited_asset_id)
    WHERE credited_asset_id IS NOT NULL;
CREATE INDEX event_search_candidates_observed_asset
    ON event_search_candidates (observed_asset_id)
    WHERE observed_asset_id IS NOT NULL;
CREATE INDEX event_search_candidates_vision_observation ON event_search_candidates(vision_observation_id)
    WHERE vision_observation_id IS NOT NULL;

-- All terminal paths, including placement and event removal, release references atomically.
CREATE FUNCTION release_candidate_vision_observation() RETURNS trigger AS $$
BEGIN
    IF NEW.outcome_class <> 'pending' THEN
        NEW.vision_processing = NULL;
        NEW.vision_observation_id = NULL;
    ELSIF TG_OP = 'UPDATE' AND OLD.vision_observation_id IS NOT NULL
          AND (NEW.vision_observation_id IS DISTINCT FROM OLD.vision_observation_id
               OR NEW.vision_processing IS DISTINCT FROM OLD.vision_processing) THEN
        RAISE EXCEPTION 'pending vision binding is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER trg_candidate_vision_observation
    BEFORE INSERT OR UPDATE ON event_search_candidates
    FOR EACH ROW EXECUTE FUNCTION release_candidate_vision_observation();

COMMENT ON COLUMN video_assets.popularity IS
    'Selected-clip direct accepted-source support for selection-enabled histories; older histories retain assigned credit. Scores overlap across clips and are not an event source total.';
COMMENT ON COLUMN event_search_candidates.credited_asset_id IS
    'Canonical routing destination and legacy credit owner, not exclusive ownership of direct support. observed_asset_id identifies the accepted media asset; raw_md5 retains source-byte identity when known.';

-- 9. team_aliases — deterministic Wikidata alias cache.
--
-- One row per API-Football team. Two-phase population:
--
--   Phase 1 (Ingest): placeholder row inserted when we first see a team
--   (canonical_name + team_code + country + city + is_national from
--   the vendor). wikidata_qid and aliases stay NULL/empty until the
--   resolution activity runs.
--
--   Phase 2 (alias resolution): the deterministic Wikidata pipeline
--   populates wikidata_qid + aliases + resolved_at. wikidata_qid is
--   cached permanently — QIDs are stable, so once resolved a team is a
--   permanent cache-hit: the expensive Wikipedia CirrusSearch lookup +
--   selection never re-run (resolve-once; there is NO 30-day TTL — the
--   IsFresh check is dead code, see team-aliases.md).
--
-- Placeholder rows have resolved_at IS NULL (unresolved); a set
-- wikidata_qid means resolved + skipped forever. Design ref:
-- docs/design/proposals/team-aliases.md.
CREATE TABLE team_aliases (
    team_id INT PRIMARY KEY,                                -- API-Football team ID
    canonical_name TEXT NOT NULL,                           -- API-Football team.name at ingest time
    team_code TEXT,                                         -- API-Football team.code (3-letter FIFA/UEFA)
    country TEXT,                                           -- API-Football team.country
    city TEXT,                                              -- API-Football venue.city
    is_national BOOLEAN NOT NULL,                           -- API-Football team.national
    wikidata_qid TEXT,                                      -- NULL until first resolution; permanent thereafter
    aliases TEXT[] NOT NULL DEFAULT '{}',                   -- normalized lowercase words for Twitter OR-query
    resolved_at TIMESTAMPTZ,                                -- NULL = placeholder; set on successful resolution
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Refresh scan predicate: placeholders (resolved_at IS NULL) OR stale
-- (resolved_at < now() - '30 days'). Partial index keeps the scan cheap
-- even after every tracked team has been resolved.
CREATE INDEX team_aliases_needs_refresh
    ON team_aliases (resolved_at NULLS FIRST);

CREATE TRIGGER trg_team_aliases_updated_at
    BEFORE UPDATE ON team_aliases
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 9b. tracked_teams_cache — dynamic top-flight team list for ingest filter.
-- IngestWorkflow's step 0 refreshes this every 24h (default) by calling
-- /leagues?id=X for each TRACKED_LEAGUES entry to get current season, then
-- /teams?league=X&season=Y to get every team in that league. All those
-- team IDs land here; the fetch step filters returned fixtures by
-- (home_team_id OR away_team_id) ∈ this set.
--
-- Mirrors Python's `get_top_flight_team_ids` (archive/src/utils/team_data.py)
-- with pg replacing Mongo. Season rollover + promotion/relegation are handled
-- automatically because the refresh re-fetches every 24h. See decisions.md
-- 2026-07-09 Ingest-regression-fix entry for the design rationale.
CREATE TABLE tracked_teams_cache (
    team_id INT PRIMARY KEY,                                -- API-Football team ID
    team_name TEXT NOT NULL,                                -- for observability + debugging
    league_id INT NOT NULL,                                 -- which league's roster this team came from
    league_name TEXT NOT NULL,                              -- denormalized for debug logs
    season INT NOT NULL,                                    -- season year (2026 = 2026-27 for European leagues)
    refreshed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()         -- ingest workflow reads to decide refresh vs cache-hit
);

CREATE INDEX tracked_teams_cache_league_season ON tracked_teams_cache (league_id, season);
CREATE INDEX tracked_teams_cache_refreshed_at ON tracked_teams_cache (refreshed_at);

-- 10. twitter_sessions — cookie coordination, single-row canonical pattern
CREATE TABLE twitter_sessions (
    id TEXT PRIMARY KEY,                                    -- 'canonical'
    cookies BYTEA NOT NULL,                                 -- serialized cookie blob
    cookies_version BIGINT NOT NULL DEFAULT 1,              -- monotonic; bumped on each re-auth
    authenticated BOOLEAN NOT NULL DEFAULT FALSE,
    last_refresh_at TIMESTAMPTZ,
    last_search_succeeded_at TIMESTAMPTZ,
    consecutive_auth_failures INT NOT NULL DEFAULT 0,
    estimated_expiry_at TIMESTAMPTZ,
    reauth_notes TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_twitter_sessions_updated_at
    BEFORE UPDATE ON twitter_sessions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Provider request admission and Retry-After holds use one durable gate per
-- private key fingerprint. No raw credential or per-event reservation lives here.
CREATE TABLE twitter_api_request_gates (
    account TEXT PRIMARY KEY
        CONSTRAINT twitter_api_request_gates_account_check CHECK (account ~ '^[0-9a-f]{64}$'),
    next_allowed_at TIMESTAMPTZ NOT NULL
        CONSTRAINT twitter_api_request_gates_next_allowed_at_check CHECK (isfinite(next_allowed_at))
);

-- 11. event_log — durable audit trail + SSE-reconnect backfill source
CREATE TABLE event_log (
    id BIGSERIAL PRIMARY KEY,
    event_type TEXT NOT NULL,                               -- 'event.detected', 'event.video_ready', 'fixture.completed', ...
    fixture_id BIGINT,
    event_id UUID,
    video_share_id TEXT,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT event_log_football_cutover_receipt CHECK (
        event_type <> 'football.cutover_applied' OR ((
            fixture_id IS NULL AND event_id IS NULL AND video_share_id IS NULL
            AND jsonb_typeof(payload)='object'
            AND jsonb_typeof(payload->'operation_id')='string'
            AND payload->>'operation_id' ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            AND payload->>'operation_id' <> '00000000-0000-0000-0000-000000000000'
        ) IS TRUE)
    )
);

CREATE INDEX event_log_created ON event_log (created_at DESC);
CREATE INDEX event_log_event ON event_log (event_id) WHERE event_id IS NOT NULL;

-- Explicit access recovery is retry-idempotent without another operation table.
CREATE UNIQUE INDEX event_log_source_access_recovery_operation
    ON event_log ((payload->>'operation_id'))
    WHERE event_type='fixture.source_access_recovered';

-- Reviewed cross-fixture cutover retries reuse one global immutable receipt.
CREATE UNIQUE INDEX event_log_football_cutover_operation
    ON event_log ((payload->>'operation_id'))
    WHERE event_type='football.cutover_applied';

-- Retention: partition by day (pg_partman when it lands; manual DELETE on
-- cron until then), drop partitions after 30 days. 30-day window is a hard
-- cap on SSE-reconnect backfill; consumers offline longer must re-hydrate
-- via /api/v1/fixtures + /api/v1/events (see §8).

-- 12. webhook_subscriptions + webhook_deliveries (§8 webhook delivery)
CREATE TABLE webhook_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    consumer_name TEXT NOT NULL,                            -- 'vedanta-systems', 'og-server', etc.
    url TEXT NOT NULL,
    event_types TEXT[] NOT NULL DEFAULT '{}',               -- empty = all
    hmac_secret TEXT NOT NULL,                              -- for X-FF-Signature
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (consumer_name, url)
);

CREATE TRIGGER trg_webhook_subs_updated_at
    BEFORE UPDATE ON webhook_subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES webhook_subscriptions(id) ON DELETE CASCADE,
    event_log_id BIGINT NOT NULL REFERENCES event_log(id) ON DELETE CASCADE,
    attempt_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),          -- when the delivery attempt was first recorded
    last_attempt_at TIMESTAMPTZ,
    last_response_code INT,
    last_response_body TEXT,
    succeeded_at TIMESTAMPTZ,
    give_up_at TIMESTAMPTZ,                                 -- set when max_attempts reached
    UNIQUE (subscription_id, event_log_id)                  -- one delivery record per (subscription, event)
);

CREATE INDEX webhook_deliveries_created ON webhook_deliveries (created_at DESC);

-- 13. outbox_cursor — self-heal cursor for the §9 NATS outbox catch-up worker.
-- Singleton row (CHECK ensures it) tracking the highest event_log.id that
-- has been republished to the NATS stream by the outbox worker on
-- drop-recovery.
CREATE TABLE outbox_cursor (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    last_published_event_log_id BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO outbox_cursor DEFAULT VALUES ON CONFLICT DO NOTHING;

-- Provider health is internal evidence, not public fixture/event state. Poll
-- receipts expire after 14 days; unresolved incident baselines do not expire.
CREATE TABLE provider_health (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    last_observed_at TIMESTAMPTZ,
    generation BIGINT NOT NULL DEFAULT 0 CHECK (generation >= 0),
    policy TEXT NOT NULL DEFAULT 'trusted' CHECK (policy IN ('trusted', 'positive_only')),
    evidence JSONB NOT NULL DEFAULT '{"Version":1}'::jsonb,
    CONSTRAINT provider_health_evidence_check CHECK ((
        jsonb_typeof(evidence) = 'object' AND evidence->>'Version' = '1'
        AND octet_length(evidence::text) <= 1048576
    ) IS TRUE)
);
INSERT INTO provider_health DEFAULT VALUES;

CREATE TABLE provider_fixture_health (
    fixture_id BIGINT PRIMARY KEY REFERENCES fixtures(id) ON DELETE CASCADE,
    last_poll_id TEXT NOT NULL CHECK (length(last_poll_id) BETWEEN 1 AND 200),
    last_observed_at TIMESTAMPTZ NOT NULL,
    last_usable_at TIMESTAMPTZ,
    continuous_since TIMESTAMPTZ,
    clock_progress_at TIMESTAMPTZ,
    phase_since TIMESTAMPTZ,
    observed_status TEXT NOT NULL,
    clock_status TEXT NOT NULL,
    clock_elapsed INT CHECK (clock_elapsed >= 0),
    clock_extra INT CHECK (clock_extra >= 0),
    evidence JSONB NOT NULL,
    CONSTRAINT provider_fixture_health_evidence_check CHECK ((
        jsonb_typeof(evidence) = 'object' AND evidence->>'Version' = '1'
        AND evidence->>'Availability' IN ('usable', 'transport', 'contract', 'unobserved')
        AND evidence->>'Freshness' IN ('unknown', 'within_window', 'not_clocked', 'stalled', 'boundary_warning')
        AND jsonb_array_length(evidence->'Incidents') <= 10
        AND octet_length(evidence::text) <= 1048576
    ) IS TRUE),
    CONSTRAINT provider_fixture_health_times_check CHECK (
        (last_usable_at IS NULL OR last_usable_at <= last_observed_at)
        AND (continuous_since IS NULL OR (last_usable_at IS NOT NULL AND continuous_since <= last_usable_at))
        AND (clock_progress_at IS NULL OR (last_usable_at IS NOT NULL AND clock_progress_at <= last_usable_at))
        AND (phase_since IS NULL OR (last_usable_at IS NOT NULL AND phase_since <= last_usable_at))
    )
);

CREATE TABLE provider_health_polls (
    poll_id TEXT PRIMARY KEY CHECK (length(poll_id) BETWEEN 1 AND 200),
    observed_at TIMESTAMPTZ NOT NULL,
    failed_attempts JSONB NOT NULL DEFAULT '{}'::jsonb,
    result JSONB,
    CONSTRAINT provider_health_poll_evidence_check CHECK ((
        jsonb_typeof(failed_attempts) = 'object' AND octet_length(failed_attempts::text) <= 1048576
        AND (result IS NULL OR (jsonb_typeof(result) = 'object' AND octet_length(result::text) <= 4194304))
    ) IS TRUE)
);
CREATE INDEX provider_health_polls_observed ON provider_health_polls(observed_at);

-- One compact result per logical observation and fixture. The receipt closes
-- the activity-commit gap: a Temporal retry returns the original transition
-- effects instead of re-running votes and losing one-shot spawn/cleanup work.
CREATE TABLE provider_mutation_receipts (
    observation_id TEXT NOT NULL CHECK (length(observation_id) BETWEEN 1 AND 200),
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    observed_at TIMESTAMPTZ NOT NULL,
    health_generation BIGINT NOT NULL CHECK (health_generation >= 0),
    result JSONB NOT NULL,
    PRIMARY KEY (observation_id, fixture_id),
    CONSTRAINT provider_mutation_receipt_result_check CHECK ((
        jsonb_typeof(result) = 'object' AND octet_length(result::text) <= 1048576
    ) IS TRUE)
);
CREATE INDEX provider_mutation_receipts_observed ON provider_mutation_receipts(observed_at);

-- Native source identity is internal. Canonical fixture/event IDs and all
-- historical media references stay unchanged; these tables do not select a
-- live provider or authorize the existing API-Football writer.
CREATE TABLE fixture_source_refs (
    source TEXT NOT NULL CHECK (source IN ('espn', 'api-football')),
    external_id TEXT NOT NULL,
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    is_current BOOLEAN NOT NULL DEFAULT TRUE,
    reader_league TEXT,
    route_observed_at TIMESTAMPTZ,
    play_observed_at TIMESTAMPTZ,
    PRIMARY KEY (source, external_id),
    CONSTRAINT fixture_source_refs_external_id_check CHECK (
        octet_length(external_id) BETWEEN 1 AND 128
        AND external_id !~ '[[:space:][:cntrl:]]'
    ),
    CONSTRAINT fixture_source_refs_identity_unique UNIQUE (source, external_id, fixture_id),
    CONSTRAINT fixture_source_refs_route_check CHECK (
        (reader_league IS NULL AND route_observed_at IS NULL)
        OR (source='espn' AND reader_league IS NOT NULL AND route_observed_at IS NOT NULL
            AND external_id ~ '^[1-9][0-9]{0,11}$'
            AND octet_length(reader_league) <= 64
            AND reader_league ~ '^[a-z][a-z0-9_]{1,15}(\.[a-z0-9_]{1,32}){1,3}$'
            AND isfinite(route_observed_at))
    ),
    CONSTRAINT fixture_source_refs_play_time_check CHECK (play_observed_at IS NULL OR isfinite(play_observed_at))
);
CREATE UNIQUE INDEX fixture_source_refs_current
    ON fixture_source_refs (fixture_id, source) WHERE is_current;

-- A late schedule response cannot retarget a newer reader route or erase proof
-- that a scoreless fixture already played before a provider status regression.
CREATE FUNCTION guard_football_feed_metadata() RETURNS trigger AS $$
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
CREATE TRIGGER trg_fixture_source_refs_feed_metadata
    BEFORE UPDATE ON fixture_source_refs
    FOR EACH ROW EXECUTE FUNCTION guard_football_feed_metadata();

-- Whole-seed replacement keeps roster provenance and success time atomic.
-- This cache is independent of legacy tracked_teams_cache and canonical teams.
CREATE TABLE football_memberships (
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

-- An authority epoch is an immutable ownership assignment, not a timestamp,
-- health generation or reader reconnect counter.
CREATE TABLE fixture_source_authorities (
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
CREATE TABLE fixture_source_state (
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
    destructive_allowed BOOLEAN NOT NULL DEFAULT FALSE,
    -- Recovery controls survive reader release/replacement; provider hints
    -- never turn into a longer ready lease or worker-owned wall-clock claim.
    retry_not_before TIMESTAMPTZ,
    access_refused BOOLEAN NOT NULL DEFAULT FALSE,
    last_failure TEXT NOT NULL DEFAULT '',
    -- Ordered source terminal evidence is separate from canonical display recency.
    terminal_since TIMESTAMPTZ,
    -- Semantic evidence belongs to this authority, not the API-Football singleton.
    health_evidence JSONB,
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
    ),
    CONSTRAINT fixture_source_state_terminal_check CHECK (
        terminal_since IS NULL OR (session_generation > 0 AND isfinite(terminal_since))
    ),
    CONSTRAINT fixture_source_state_health_check CHECK (
        health_evidence IS NULL OR (
            jsonb_typeof(health_evidence) = 'object'
            AND health_evidence->'version' = '1'::jsonb
            AND jsonb_typeof(health_evidence->'state') = 'object'
            AND octet_length(health_evidence::text) <= 262144
        ) IS TRUE
    ),
    CONSTRAINT fixture_source_state_recovery_check CHECK (
        last_failure IN ('', 'transport', 'http', 'rate_limited', 'access_denied',
            'protocol', 'sequence_gap', 'payload', 'document', 'idle_timeout',
            'catch_up_timeout', 'maintenance', 'canceled')
        AND (retry_not_before IS NULL OR (isfinite(retry_not_before) AND last_failure <> ''))
        -- Last failure is source history; only explicit audited recovery clears
        -- the sticky access flag while retaining that error and Retry-After.
        AND (NOT access_refused OR (session_generation > 0 AND readiness = 'unavailable'))
        AND (last_failure <> 'access_denied' OR session_generation > 0)
    )
);

-- Source semantic policy is namespaced separately from legacy health. Fixture
-- causes live on their current authority row; no per-packet receipt is needed.
CREATE TABLE football_source_health (
    source TEXT PRIMARY KEY CHECK (source = 'espn'),
    generation BIGINT NOT NULL DEFAULT 0 CHECK (generation >= 0),
    policy TEXT NOT NULL DEFAULT 'trusted' CHECK (policy IN ('trusted','positive_only','rejected')),
    last_assessed_at TIMESTAMPTZ CHECK (last_assessed_at IS NULL OR isfinite(last_assessed_at)),
    evidence JSONB,
    CONSTRAINT football_source_health_evidence_check CHECK (
        (evidence IS NULL AND last_assessed_at IS NULL AND generation = 0 AND policy = 'trusted')
        OR (last_assessed_at IS NOT NULL AND (
            jsonb_typeof(evidence) = 'object' AND octet_length(evidence::text) <= 262144
        ) IS TRUE)
    )
);
INSERT INTO football_source_health(source) VALUES ('espn');

-- Source occurrence identity is match/play identity, not actor/clock or array
-- position. Application generations remain ordinary event UUIDs.
CREATE TABLE source_occurrences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fixture_id BIGINT NOT NULL REFERENCES fixtures(id) ON DELETE CASCADE,
    source TEXT NOT NULL,
    external_match_id TEXT NOT NULL,
    play_id TEXT NOT NULL,
    last_generation BIGINT NOT NULL DEFAULT 0 CHECK (last_generation >= 0),
    current_event_id UUID,
    current_generation BIGINT,
    -- Bounded source episodes preserve contradictions between owner reads;
    -- accepted facts belong to the current ordinary event generation.
    evidence JSONB,
    accepted_incident JSONB,
    CONSTRAINT source_occurrences_evidence_check CHECK (
        evidence IS NULL OR (
            jsonb_typeof(evidence)='object' AND evidence->'version'='1'::jsonb
            AND jsonb_typeof(evidence->'evidence')='object'
            AND octet_length(evidence::text)<=16384
        ) IS TRUE
    ),
    CONSTRAINT source_occurrences_accepted_incident_check CHECK (
        accepted_incident IS NULL OR (
            current_event_id IS NOT NULL AND jsonb_typeof(accepted_incident)='object'
            AND accepted_incident->'version'='1'::jsonb
            AND jsonb_typeof(accepted_incident->'incident')='object'
            AND octet_length(accepted_incident::text)<=16384
        ) IS TRUE
    ),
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
    ADD CONSTRAINT events_native_identity_unique UNIQUE (source_occurrence_id, source_generation),
    ADD CONSTRAINT events_source_binding_unique UNIQUE (id, fixture_id, source_occurrence_id, source_generation),
    ADD CONSTRAINT events_source_identity_check CHECK (
        (natural_key IS NOT NULL AND source_occurrence_id IS NULL AND source_generation IS NULL)
        OR (natural_key IS NULL AND source_occurrence_id IS NOT NULL
            AND source_generation IS NOT NULL AND source_generation > 0)
    ),
    ADD CONSTRAINT events_source_occurrence_fkey
        FOREIGN KEY (source_occurrence_id, fixture_id)
        REFERENCES source_occurrences (id, fixture_id)
        DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE source_occurrences
    ADD CONSTRAINT source_occurrences_current_event_fkey
        FOREIGN KEY (current_event_id, fixture_id, id, current_generation)
        REFERENCES events (id, fixture_id, source_occurrence_id, source_generation)
        DEFERRABLE INITIALLY DEFERRED;

-- Database guards keep historical bindings immutable even when callers use
-- raw SQL. Current aliases, reader state and occurrence-generation pointers
-- remain mutable only through their separate guarded repository operations.
CREATE FUNCTION guard_football_source_identity() RETURNS trigger AS $$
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

CREATE TRIGGER trg_fixture_source_refs_identity
    BEFORE UPDATE ON fixture_source_refs
    FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
CREATE TRIGGER trg_fixture_source_authorities_identity
    BEFORE UPDATE ON fixture_source_authorities
    FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
CREATE TRIGGER trg_source_occurrences_identity
    BEFORE UPDATE ON source_occurrences
    FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();
CREATE TRIGGER trg_events_source_identity
    BEFORE UPDATE ON events
    FOR EACH ROW EXECUTE FUNCTION guard_football_source_identity();

-- Add typed canonical entity namespaces; no legacy runtime is switched to local allocation.
CREATE SEQUENCE IF NOT EXISTS football_team_ids AS INTEGER NO CYCLE;
-- Fixture allocation is local only after raw vendor-ID creation has retired.
CREATE SEQUENCE IF NOT EXISTS football_fixture_ids AS BIGINT NO CYCLE;
SELECT setval('football_fixture_ids',GREATEST(COALESCE((SELECT max(id) FROM fixtures),1),(SELECT last_value FROM football_fixture_ids)),true);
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

-- Native clocks retain unknown precision; legacy rows keep their concrete minute.
ALTER TABLE events
    ALTER COLUMN minute DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS event_period TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD CONSTRAINT events_native_clock_check CHECK (
    (minute IS NOT NULL OR source_occurrence_id IS NOT NULL)
    AND (minute IS NULL OR minute >= 0)
    AND (extra IS NULL OR (extra >= 0 AND minute IS NOT NULL))
    AND event_period IN ('', 'first_half', 'second_half', 'extra_first', 'extra_second', 'shootout')
    AND (extra IS NULL OR extra = 0 OR event_period = '' OR
        minute = CASE event_period WHEN 'first_half' THEN 45 WHEN 'second_half' THEN 90
            WHEN 'extra_first' THEN 105 WHEN 'extra_second' THEN 120 ELSE -1 END)
);
