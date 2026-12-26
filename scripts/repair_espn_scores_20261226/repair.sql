-- Two reviewed VAR withdrawals only. Rehearse off production; apply needs explicit approval.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='8s';
SET LOCAL idle_in_transaction_session_timeout='15s';
SET LOCAL timezone='UTC';
SET LOCAL application_name='found-footy-espn-var-20261226';

DO $repair$
DECLARE
    p record;
    f fixtures%ROWTYPE;
    h jsonb;
    incident jsonb;
    cancelled events%ROWTYPE;
    before_score jsonb;
    after_score jsonb;
    proof jsonb;
    reviewed_at timestamptz;
    op CONSTANT text := 'ff-espn-var-20261226';
BEGIN
    -- Normal reconciliation order. Never wait for ESPN while holding locks.
    PERFORM pg_advisory_xact_lock(7381240941004933444::bigint);
    PERFORM 1 FROM football_source_health WHERE source='espn' AND policy='trusted' AND generation=2 FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'source health changed'; END IF;
    FOR p IN SELECT * FROM (VALUES
        (1650215::bigint,'401915497','uefa.europa',94,28427,3,1,2,1,'56291852','332862','169',84,
         '745f2764-7298-46e3-b5db-3d45b43bef8b'::uuid,ARRAY['56272655','56285811','56290903']),
        (1650325,'401879203','eng.1',55,34,1,5,1,4,'56582753','224077','361',85,
         'fd938223-6e06-419d-adaa-de9749cbf7b0'::uuid,ARRAY['56571416','56574979','56577977','56578328','56579026'])
    ) AS targets(fid,mid,league,home_id,away_id,old_h,old_a,new_h,new_a,play,actor,team,minute,eid,goals)
    ORDER BY fid LOOP
        PERFORM pg_advisory_xact_lock(p.fid);
        SELECT * INTO STRICT f FROM fixtures WHERE id=p.fid AND origin_source='espn'
            AND api_status_short='ft' AND home_team_id=p.home_id AND away_team_id=p.away_id
            AND home_penalty IS NULL AND away_penalty IS NULL
            AND home_winner=(p.new_h>p.new_a) AND away_winner=(p.new_a>p.new_h)
            AND terminal_observed_at < now()-interval '1 day' FOR UPDATE;
        SELECT s.health_evidence->'state' INTO STRICT h FROM fixture_source_state s
            JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
            JOIN fixture_source_refs r USING(fixture_id,source,external_id)
            WHERE s.fixture_id=p.fid AND s.authority_epoch=1 AND a.source='espn' AND a.external_id=p.mid
              AND r.is_current AND r.reader_league=p.league FOR UPDATE OF s;
        SELECT o.accepted_incident->'incident' INTO STRICT incident FROM source_occurrences o
            WHERE o.fixture_id=p.fid AND o.source='espn' AND o.external_match_id=p.mid
              AND o.play_id=p.play AND o.current_event_id=p.eid AND o.current_generation=1 FOR UPDATE;
        PERFORM 1 FROM events WHERE fixture_id=p.fid ORDER BY id FOR UPDATE;
        SELECT * INTO STRICT cancelled FROM events WHERE id=p.eid AND fixture_id=p.fid
            AND source_generation=1 AND event_type='goal' AND detail='normal goal' AND minute=p.minute
            AND team_id=CASE WHEN p.old_h>p.new_h THEN p.home_id ELSE p.away_id END
            AND NOT downstream_triggered;
        before_score := jsonb_build_object('home',p.old_h,'away',p.old_a);
        after_score := jsonb_build_object('home',p.new_h,'away',p.new_a);
        IF (incident @> jsonb_build_object('kind','goal','team_id',p.team,'score_after',before_score,
                'actor',jsonb_build_object('id',p.actor),'clock',jsonb_build_object('minute',p.minute,'period','second_half'),
                'ref',jsonb_build_object('play_id',p.play,'match',jsonb_build_object('id',p.mid,'source','espn')))) IS NOT TRUE
           OR EXISTS (SELECT 1 FROM event_downstream_workflows WHERE event_id=p.eid)
           OR EXISTS (SELECT 1 FROM event_search_candidates WHERE event_id=p.eid)
           OR EXISTS (SELECT 1 FROM video_assets WHERE event_id=p.eid)
           OR EXISTS (SELECT 1 FROM video_shares WHERE event_id=p.eid) THEN
            RAISE EXCEPTION 'incident or downstream history changed for %',p.fid;
        END IF;
        -- Check surviving IDs as well as the totals on each side.
        IF NOT EXISTS (
            SELECT 1 FROM events e LEFT JOIN source_occurrences o ON o.current_event_id=e.id
            WHERE e.fixture_id=p.fid AND NOT e.removed AND e.event_type='goal' AND e.id<>p.eid
            HAVING array_agg(o.play_id ORDER BY o.play_id)=p.goals
               AND count(*) FILTER (WHERE e.team_id=p.home_id)=p.new_h
               AND count(*) FILTER (WHERE e.team_id=p.away_id)=p.new_a
        ) THEN RAISE EXCEPTION 'surviving goals changed for %',p.fid; END IF;
        IF cancelled.removed AND cancelled.removed_reason='var'
           AND (f.home_score,f.away_score)=(p.new_h,p.new_a)
           AND EXISTS (SELECT 1 FROM event_log WHERE event_id=p.eid AND event_type='event.removed'
               AND fixture_id=p.fid AND payload->>'operation'=op) THEN
            RAISE NOTICE 'already repaired %',p.fid;
            CONTINUE;
        END IF;
        IF f.state<>'active' OR cancelled.removed OR (f.home_score,f.away_score) IS DISTINCT FROM (p.old_h,p.old_a)
           OR EXISTS (SELECT 1 FROM event_log WHERE event_id=p.eid AND event_type='event.removed')
           OR NOT EXISTS (SELECT 1 FROM fixture_source_state WHERE fixture_id=p.fid
               AND readiness='unavailable' AND NOT destructive_allowed AND NOT access_refused
               AND normalized_observation IS NULL AND lease_until<clock_timestamp() AND last_failure='protocol'
               AND health_evidence->>'version'='1' AND health_evidence->>'source_generation'='2')
           OR h#>>'{Match,ref,id}' IS DISTINCT FROM p.mid OR h#>'{Match,score}' IS DISTINCT FROM before_score
           OR h#>>'{Match,phase}' IS DISTINCT FROM 'finished'
           OR h->'Corrections' IS DISTINCT FROM 'null'::jsonb
           OR h#>>'{Causes,0,Kind}' IS DISTINCT FROM 'score_regressed'
           OR h#>'{Causes,0,Baseline,score}' IS DISTINCT FROM before_score
           OR h#>>'{Causes,1,Kind}' IS DISTINCT FROM 'unavailable'
           OR jsonb_array_length(h->'Causes')<>2 THEN
            RAISE EXCEPTION 'fixture, reader or health changed for %',p.fid;
        END IF;
        -- Keep the causal baseline. The next real summary must consume this
        -- evidence via footballhealth.Observe. No delivery or vote is invented.
        reviewed_at := clock_timestamp();
        proof := jsonb_build_object('At',reviewed_at,'Applied',false,'Play',jsonb_build_object(
            'ID',p.play,'TeamID',p.team,'Kind','goal','Clock',incident->'clock'));
        UPDATE fixture_source_state SET health_evidence=jsonb_set(
            jsonb_set(health_evidence,'{state,Corrections}',jsonb_build_array(proof)),
            '{state,LastAt}',to_jsonb(reviewed_at))
            WHERE fixture_id=p.fid AND (h->>'LastAt')::timestamptz<=reviewed_at;
        IF NOT FOUND THEN RAISE EXCEPTION 'invalid review time'; END IF;
        UPDATE events SET removed=true,removed_reason='var',removed_at=reviewed_at WHERE id=p.eid;
        UPDATE fixtures SET home_score=p.new_h,away_score=p.new_a WHERE id=p.fid;
        INSERT INTO event_log(event_type,fixture_id,event_id,payload)
        VALUES ('event.removed',p.fid,p.eid,jsonb_build_object('operation',op,
            'reason','reviewed_espn_var','source_occurrence_id',cancelled.source_occurrence_id,
            'generation',1,'removed_at',reviewed_at,'match_id',p.mid,'play_id',p.play,
            'core_type','175','score_before',before_score,'score_after',after_score,
            'previous_health_at',h->'LastAt'));
        RAISE NOTICE 'corrected %: % -> %',p.fid,before_score,after_score;
    END LOOP;
END
$repair$;
\if :apply
COMMIT;
\else
ROLLBACK;
\endif
