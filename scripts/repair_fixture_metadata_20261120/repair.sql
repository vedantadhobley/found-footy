-- One approved metadata-only repair; caller supplies the pinned 54-fixture input and its SHA-256.
-- No application lifecycle, event, source-authority or media mutation is permitted.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='15s';
SET LOCAL idle_in_transaction_session_timeout='30s';
SET LOCAL application_name='found-footy-metadata-repair-20261120';
CREATE TEMP TABLE metadata_repair_input ON COMMIT DROP AS
SELECT value AS patch FROM jsonb_array_elements(:'repair_input'::jsonb->'patches');
CREATE TEMP TABLE metadata_repair_meta ON COMMIT DROP AS
SELECT :'repair_input'::jsonb AS input, :'expected_input_sha256'::text AS expected_hash,
       encode(digest(:'repair_input','sha256'),'hex') AS actual_hash;

DO $validate$
DECLARE p jsonb; f fixtures%ROWTYPE; m record;
BEGIN
    SELECT * INTO STRICT m FROM metadata_repair_meta;
    IF m.input->>'operation' IS DISTINCT FROM 'ff-metadata-20261120'
       OR m.actual_hash IS DISTINCT FROM m.expected_hash
       OR (SELECT count(*) FROM metadata_repair_input)<>54
       OR (SELECT count(DISTINCT patch->>'fixture_id') FROM metadata_repair_input)<>54
       OR (SELECT count(*) FROM metadata_repair_input WHERE patch->>'field'='league_round')<>34
       OR (SELECT count(*) FROM metadata_repair_input WHERE patch->>'field'='league_country')<>20
       OR EXISTS(SELECT 1 FROM metadata_repair_input WHERE patch->>'field' NOT IN ('league_round','league_country')
           OR COALESCE(patch->>'value','')='' OR (patch->>'fixture_id')::bigint<=0) THEN
        RAISE EXCEPTION 'approved metadata repair identity/input differs';
    END IF;
    -- Use the normal sorted fixture advisory/row ordering; readers and schedules stay running.
    FOR p IN SELECT patch FROM metadata_repair_input ORDER BY (patch->>'fixture_id')::bigint LOOP
        PERFORM pg_advisory_xact_lock((p->>'fixture_id')::bigint);
        SELECT * INTO STRICT f FROM fixtures WHERE id=(p->>'fixture_id')::bigint FOR UPDATE;
        IF f.home_team_id IS DISTINCT FROM (p->>'home_team_id')::integer
           OR f.away_team_id IS DISTINCT FROM (p->>'away_team_id')::integer
           OR f.league_id IS DISTINCT FROM (p->>'league_id')::integer
           OR f.league_season IS DISTINCT FROM (p->>'league_season')::integer
           OR f.origin_source IS DISTINCT FROM p->>'origin_source'
           OR NOT EXISTS(SELECT 1 FROM fixture_source_refs r WHERE r.fixture_id=f.id
               AND r.source='espn' AND r.external_id=p->>'external_match_id'
               AND r.is_current AND r.reader_league=p->>'route')
           OR NOT EXISTS(SELECT 1 FROM competition_source_refs r WHERE r.competition_id=f.league_id
               AND r.source='espn' AND r.external_id=p->>'external_competition_id')
           OR (to_jsonb(f)->> (p->>'field')) NOT IN ('',p->>'value') THEN
            RAISE EXCEPTION 'metadata repair precondition changed for fixture %',f.id;
        END IF;
    END LOOP;
END
$validate$;

CREATE TEMP TABLE metadata_repair_before ON COMMIT DROP AS
SELECT f.id,to_jsonb(f) AS row FROM fixtures f JOIN metadata_repair_input i ON f.id=(i.patch->>'fixture_id')::bigint;

-- The view is re-evaluated after UPDATE; the table records the exact pre-write fingerprints.
CREATE TEMP VIEW metadata_repair_protected AS
SELECT jsonb_build_object(
    'other_fixtures',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(f)::text),'' ORDER BY f.id),'')) FROM fixtures f
        WHERE NOT EXISTS(SELECT 1 FROM metadata_repair_before b WHERE b.id=f.id)),
    'events',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(e)::text),'' ORDER BY e.id),'')) FROM events e
        WHERE e.fixture_id IN (SELECT id FROM metadata_repair_before)),
    'assets',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(a)::text),'' ORDER BY a.id),'')) FROM video_assets a
        WHERE a.event_id IN (SELECT id FROM events WHERE fixture_id IN (SELECT id FROM metadata_repair_before))),
    'shares',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(s)::text),'' ORDER BY s.id),'')) FROM video_shares s
        WHERE s.event_id IN (SELECT id FROM events WHERE fixture_id IN (SELECT id FROM metadata_repair_before))),
    'candidates',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(c)::text),'' ORDER BY c.id),'')) FROM event_search_candidates c
        WHERE c.fixture_id IN (SELECT id FROM metadata_repair_before)),
    'source_states',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(s)::text),'' ORDER BY s.fixture_id),'')) FROM fixture_source_state s
        WHERE s.fixture_id IN (SELECT id FROM metadata_repair_before)),
    'source_refs',(SELECT md5(COALESCE(string_agg(md5(to_jsonb(r)::text),'' ORDER BY r.fixture_id,r.source,r.external_id),'')) FROM fixture_source_refs r
        WHERE r.fixture_id IN (SELECT id FROM metadata_repair_before)),
    'audit_rows',(SELECT count(*) FROM event_log)
) AS proof;
CREATE TEMP TABLE metadata_repair_proof_before ON COMMIT DROP AS SELECT proof FROM metadata_repair_protected;
CREATE TEMP TABLE metadata_repair_changed (id bigint PRIMARY KEY) ON COMMIT DROP;
WITH changed AS (
    UPDATE fixtures f SET
        league_round=CASE WHEN i.patch->>'field'='league_round' THEN i.patch->>'value' ELSE f.league_round END,
        league_country=CASE WHEN i.patch->>'field'='league_country' THEN i.patch->>'value' ELSE f.league_country END
    FROM metadata_repair_input i WHERE f.id=(i.patch->>'fixture_id')::bigint
        AND to_jsonb(f)->>(i.patch->>'field')=''
    RETURNING f.id
) INSERT INTO metadata_repair_changed SELECT id FROM changed;

DO $verify$
BEGIN
    IF EXISTS(SELECT 1 FROM fixtures f JOIN metadata_repair_before b ON b.id=f.id
        JOIN metadata_repair_input i ON f.id=(i.patch->>'fixture_id')::bigint
        WHERE (to_jsonb(f)-'updated_at') IS DISTINCT FROM
            (jsonb_set(b.row,ARRAY[i.patch->>'field'],to_jsonb(i.patch->>'value'))-'updated_at'))
       OR (SELECT proof FROM metadata_repair_protected) IS DISTINCT FROM (SELECT proof FROM metadata_repair_proof_before) THEN
        RAISE EXCEPTION 'metadata repair modified protected data';
    END IF;
END
$verify$;

SELECT jsonb_build_object('operation','ff-metadata-20261120','input_sha256',(SELECT actual_hash FROM metadata_repair_meta),
    'changed_rows',(SELECT count(*) FROM metadata_repair_changed),
    'round_rows',(SELECT count(*) FROM metadata_repair_changed c JOIN metadata_repair_input i ON c.id=(i.patch->>'fixture_id')::bigint WHERE i.patch->>'field'='league_round'),
    'country_rows',(SELECT count(*) FROM metadata_repair_changed c JOIN metadata_repair_input i ON c.id=(i.patch->>'fixture_id')::bigint WHERE i.patch->>'field'='league_country'),
    'protected_data_unchanged',true,'proof',(SELECT proof FROM metadata_repair_proof_before),
    'before',(SELECT jsonb_agg(row ORDER BY id) FROM metadata_repair_before),
    'after',(SELECT jsonb_agg(to_jsonb(f) ORDER BY f.id) FROM fixtures f JOIN metadata_repair_before b ON b.id=f.id),
    'applied_at',clock_timestamp());
DROP VIEW metadata_repair_protected;
COMMIT;
