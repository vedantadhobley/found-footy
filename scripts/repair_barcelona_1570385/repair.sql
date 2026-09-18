-- Exact FF-075 Barcelona repair. The caller owns the transaction and authorization.
DO $repair$
DECLARE
    target CONSTANT bigint := 1570385;
    operation CONSTANT text := 'ff075-barcelona-1570385-20260917';
    before_fixture jsonb;
    before_events jsonb;
    after_existing jsonb;
    expected_keys CONSTANT text[] := ARRAY[
      '4665_334014_goal_1','4665_457101_goal_1','529_104853_goal_1',
      '529_1496_goal_1','529_1496_goal_2','529_386828_missed penalty_1',
      '529_855_goal_1','529_855_goal_2'];
    added CONSTANT uuid[] := ARRAY[
      'b71a0693-065c-431f-b31e-4290aefc9531'::uuid,
      '96a507f2-ad12-48cb-bac4-044e63a6ef38'::uuid,
      'c1499da3-81a4-4c9b-9a8d-72ca551d3bce'::uuid];
    repaired boolean;
    repair_time timestamptz := clock_timestamp();
BEGIN
    IF current_setting('found_footy.repair_approval', true) IS DISTINCT FROM operation THEN
        RAISE EXCEPTION 'Barcelona repair requires explicit operation token';
    END IF;
    PERFORM set_config('lock_timeout','5s',true);
    -- Follow provider writers' lock order; completed state invalidates in-flight active plans.
    PERFORM 1 FROM provider_health WHERE id=1 FOR SHARE;
    PERFORM pg_advisory_xact_lock(target);
    SELECT to_jsonb(f) INTO before_fixture FROM fixtures f WHERE id=target FOR UPDATE;
    IF before_fixture IS NULL THEN RAISE EXCEPTION 'fixture missing'; END IF;
    PERFORM 1 FROM events WHERE fixture_id=target ORDER BY id FOR UPDATE;
    SELECT EXISTS(SELECT 1 FROM event_log WHERE fixture_id=target
      AND event_type='operator.fixture_repaired' AND payload->>'operation'=operation) INTO repaired;

    IF repaired THEN
        IF NOT EXISTS (SELECT 1 FROM fixtures WHERE id=target AND state='completed'
          AND api_status_short='ft' AND home_score=7 AND away_score=2)
          OR (SELECT count(*) FROM events WHERE fixture_id=target AND id=ANY(added)
              AND NOT removed AND downstream_triggered AND debounce_count=3
              AND telemetry->>'operator_repair'=operation)<>3
          OR (SELECT count(*) FROM event_downstream_workflows WHERE event_id=ANY(added)
              AND workflow_type='discovery' AND workflow_id='event-'||event_id::text
              AND metadata->>'operator_repair'=operation
              AND (metadata#>>'{search_window,earliest_tweet_at}')::timestamptz='2026-09-16T19:30:00Z')<>3 THEN
            RAISE EXCEPTION 'previous repair no longer matches expected state';
        END IF;
        RAISE NOTICE 'BARCELONA_REPAIR_ALREADY_APPLIED';
        RETURN;
    END IF;

    IF NOT EXISTS(SELECT 1 FROM fixtures WHERE id=target AND state='active'
      AND api_status_short='2h' AND api_elapsed=65 AND api_extra IS NULL
      AND home_team_id=529 AND away_team_id=4665 AND league_id=140
      AND kickoff='2026-09-16T19:30:00Z' AND home_score=4 AND away_score=2
      AND terminal_observed_at IS NULL AND completed_at IS NULL)
      OR (SELECT array_agg(natural_key ORDER BY natural_key) FROM events WHERE fixture_id=target)
        IS DISTINCT FROM expected_keys
      OR EXISTS (SELECT 1 FROM events WHERE fixture_id=target AND
        (NOT downstream_triggered OR
          (natural_key='529_855_goal_2' AND (NOT removed OR debounce_count<>0)) OR
          (natural_key<>'529_855_goal_2' AND (removed OR debounce_count<>3))))
      OR EXISTS (SELECT 1 FROM events WHERE id=ANY(added)) THEN
        RAISE EXCEPTION 'fixture or event inventory changed; fresh review required';
    END IF;
    IF EXISTS(SELECT 1 FROM event_downstream_workflows d JOIN events e ON e.id=d.event_id
        WHERE e.fixture_id=target AND d.completed_at IS NULL)
      OR EXISTS(SELECT 1 FROM event_search_candidates WHERE fixture_id=target AND outcome_class='pending') THEN
        RAISE EXCEPTION 'existing fixture work still pending';
    END IF;
    SELECT jsonb_agg(to_jsonb(e) ORDER BY id) INTO before_events FROM events e WHERE fixture_id=target;

    -- Manual observation is recorded now, not backdated as a fabricated provider observation.
    -- Completion deliberately retires stale polling; new discovery owns separate checklist rows.
    UPDATE fixtures SET state='completed',api_status_short='ft',api_status_long='Match Finished',
      api_elapsed=90,api_extra=NULL,home_score=7,away_score=2,
      home_winner=true,away_winner=false,home_penalty=NULL,away_penalty=NULL,
      terminal_observed_at=repair_time,completed_at=repair_time
      WHERE id=target;
    INSERT INTO events(id,fixture_id,natural_key,event_type,detail,team_id,team_name,
      player_id,player_name,assist_id,assist_name,minute,first_seen_at,
      debounce_count,downstream_triggered,monitor_complete,telemetry)
    SELECT id,target,natural_key,'goal',detail,529,'Barcelona',player_id,player_name,
      assist_id,assist_name,minute,repair_time,3,true,true,
      jsonb_build_object('operator_repair',operation,'confirmation','independent_match_records',
        'provider_debounce_bypassed',true)
    FROM (VALUES
      (added[1],'529_1496_goal_3','penalty',1496,'Raphael Dias Belloli',NULL::int,NULL::text,67),
      (added[2],'529_643_goal_1','normal goal',643,'Gabriel Jesus',386828,'Lamine Yamal',79),
      (added[3],'529_386828_goal_1','normal goal',386828,'Lamine Yamal',7334,'Karim Adeyemi',89)
    ) AS v(id,natural_key,detail,player_id,player_name,assist_id,assist_name,minute);
    INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,started_at,metadata)
      SELECT id,'discovery','event-'||id::text,repair_time,
        jsonb_build_object('operator_repair',operation,'attempts_completed',0,'unavailable_attempts',0,
          'search_window',jsonb_build_object('earliest_tweet_at','2026-09-16T19:30:00Z','allow_seen_stop',false))
        FROM events WHERE id=ANY(added);
    SELECT jsonb_agg(to_jsonb(e) ORDER BY id) INTO after_existing
      FROM events e WHERE fixture_id=target AND NOT(id=ANY(added));
    IF before_events IS DISTINCT FROM after_existing THEN RAISE EXCEPTION 'existing events changed'; END IF;
    INSERT INTO event_log(event_type,fixture_id,payload) VALUES('operator.fixture_repaired',target,
      jsonb_build_object('operation',operation,'reason','provider_feed_stalled_at_65_minutes',
        'before_fixture',before_fixture,'before_events',before_events,
        'after_fixture',(SELECT to_jsonb(f) FROM fixtures f WHERE id=target),
        'added_event_ids',to_jsonb(added),'confirmed_at',repair_time,
        'actual_final_whistle_at',NULL,'discovery_policy','normal_workflows_sequential',
        'sources',jsonb_build_array(
          'https://www.fcbarcelona.es/es/partidos/138333/fc-barcelona-racing-de-santander-la-liga-2026-2027',
          'https://www.laliga.com/en-US/match/temporada-2026-2027-laliga-ea-sports-fc-barcelona-r-racing-club-6')));
    RAISE NOTICE 'BARCELONA_REPAIR_PREPARED: fixture complete, three confirmed goals and discovery registrations';
END
$repair$;
