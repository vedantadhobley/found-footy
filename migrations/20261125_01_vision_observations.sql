-- schema-hash: b1d34398bea420784053807296570a6f869106aa2165aaf8cc16eb3d127fb64c
-- Share bounded exact-media observations while protecting pending candidate generations.
-- Generic exact-input observations contain extraction facts, never event verdicts.
CREATE TABLE IF NOT EXISTS vision_observations (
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
CREATE INDEX IF NOT EXISTS vision_observations_expiry ON vision_observations(expires_at,id);


ALTER TABLE event_search_candidates ADD COLUMN IF NOT EXISTS vision_processing JSONB;
ALTER TABLE event_search_candidates ADD COLUMN IF NOT EXISTS vision_observation_id UUID REFERENCES vision_observations(id) ON DELETE RESTRICT;
ALTER TABLE event_search_candidates DROP CONSTRAINT IF EXISTS event_search_candidates_vision_binding_check;
ALTER TABLE event_search_candidates ADD CONSTRAINT event_search_candidates_vision_binding_check CHECK (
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
    );
CREATE INDEX IF NOT EXISTS event_search_candidates_vision_observation ON event_search_candidates(vision_observation_id) WHERE vision_observation_id IS NOT NULL;
-- All terminal paths, including placement and event removal, release references atomically.
CREATE OR REPLACE FUNCTION release_candidate_vision_observation() RETURNS trigger AS $$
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
DROP TRIGGER IF EXISTS trg_candidate_vision_observation ON event_search_candidates;
CREATE TRIGGER trg_candidate_vision_observation
    BEFORE INSERT OR UPDATE ON event_search_candidates
    FOR EACH ROW EXECUTE FUNCTION release_candidate_vision_observation();
ALTER TABLE video_asset_validations DROP CONSTRAINT IF EXISTS video_asset_validations_evidence;
ALTER TABLE video_asset_validations ADD CONSTRAINT video_asset_validations_evidence CHECK ((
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
    ) IS TRUE);
