-- Revoke only the two reviewed wrong Barcelona shares; retain bytes and history.
-- Execute inside one explicit transaction after the separate live-work check.
DO $repair$
DECLARE
    targets uuid[] := ARRAY['96a507f2-ad12-48cb-bac4-044e63a6ef38',
                            'c1499da3-81a4-4c9b-9a8d-72ca551d3bce']::uuid[];
    bad_shares text[] := ARRAY['s_80a1d7ebe2e8','s_f1fab5939d08'];
    x record;
    removed_count int;
    changed_count int;
BEGIN
    IF current_setting('found_footy.repair_approval', true)
        IS DISTINCT FROM 'barcelona-two-clips-20260917' THEN
        RAISE EXCEPTION 'explicit Barcelona clip repair approval required';
    END IF;

    PERFORM id FROM fixtures WHERE id=1570385 FOR UPDATE;
    PERFORM id FROM events WHERE id=ANY(targets) ORDER BY id FOR UPDATE;
    PERFORM id FROM video_assets WHERE event_id=ANY(targets) ORDER BY id FOR UPDATE;
    PERFORM id FROM video_shares WHERE event_id=ANY(targets) ORDER BY id FOR UPDATE;
    PERFORM id FROM event_search_candidates WHERE event_id=ANY(targets) ORDER BY id FOR UPDATE;
    PERFORM workflow_id FROM event_downstream_workflows WHERE event_id=ANY(targets)
        ORDER BY event_id,workflow_type,workflow_id FOR UPDATE;

    IF NOT EXISTS (SELECT 1 FROM fixtures WHERE id=1570385 AND state='completed'
        AND api_status_short='ft' AND home_score=7 AND away_score=2) THEN
        RAISE EXCEPTION 'fixture state changed';
    END IF;
    IF (SELECT count(*) FROM events WHERE id=ANY(targets) AND fixture_id=1570385
        AND event_type='goal' AND NOT removed AND extra IS NULL AND
        ((id=targets[1] AND player_name='Gabriel Jesus' AND minute=79) OR
         (id=targets[2] AND player_name='Lamine Yamal' AND minute=89))) <> 2 THEN
        RAISE EXCEPTION 'event identity changed';
    END IF;
    IF (SELECT count(*) FROM event_downstream_workflows WHERE event_id=ANY(targets)) <> 2
        OR EXISTS (SELECT 1 FROM event_downstream_workflows WHERE event_id=ANY(targets)
            AND (completed_at IS NULL OR workflow_type<>'discovery'
                OR workflow_id<>'event-' || event_id::text
                OR outcome_class IS DISTINCT FROM 'assets_surfaced'))
        OR EXISTS (SELECT 1 FROM event_search_candidates WHERE event_id=ANY(targets)
            AND outcome_class='pending') THEN
        RAISE EXCEPTION 'downstream work is not settled';
    END IF;
    IF (SELECT count(*) FROM video_assets WHERE event_id=ANY(targets)) <> 4
        OR (SELECT count(*) FROM video_shares WHERE event_id=ANY(targets)) <> 4
        OR (SELECT count(*) FROM event_search_candidates WHERE event_id=ANY(targets)
            AND outcome_class IN ('promoted','duplicate','superseded')) <> 4 THEN
        RAISE EXCEPTION 'graph or accepted source count changed';
    END IF;

    FOR x IN SELECT * FROM (VALUES
        ('s_80a1d7ebe2e8','19c8e7b7-3a29-540d-b64e-6faa5c31b17e'::uuid,targets[1],
         '424d241004711401d295788292cd6bbf',1,true,77),
        ('s_a584fb5c0d3e','326d603c-6553-5784-af3c-3c13e8904be6'::uuid,targets[1],
         'd25c89f111e76b3c3f6cd1509816517b',2,true,78),
        ('s_aa728bed82cd','a88516a5-8744-5e4b-9e10-561a43a243dc'::uuid,targets[2],
         'fad970b61ae474b7e30296f3704f04d1',1,true,88),
        ('s_f1fab5939d08','63638a1c-0328-5da8-a971-4259317cf6b4'::uuid,targets[2],
         '985dd768021f39ac1c0689f8cba0bce4',2,false,NULL::int)
    ) v(share_id,asset_id,event_id,md5,rank,verified,minute)
    LOOP
        IF NOT EXISTS (SELECT 1 FROM video_shares s JOIN video_assets a ON a.id=s.asset_id
            WHERE s.id=x.share_id AND s.asset_id=x.asset_id AND s.event_id=x.event_id
                AND s.rank=x.rank AND s.timestamp_verified=x.verified
                AND s.extracted_minute IS NOT DISTINCT FROM x.minute
                AND a.event_id=x.event_id AND a.fixture_id=1570385
                AND encode(a.md5,'hex')=x.md5 AND a.popularity=1
                AND a.superseded_by IS NULL AND a.object_reclaimed_at IS NULL
                AND (s.state='active' OR (s.id=ANY(bad_shares)
                    AND s.state='removed' AND s.removed_reason='policy')))
            OR (SELECT count(*) FROM event_search_candidates WHERE event_id=x.event_id
                AND observed_asset_id=x.asset_id AND credited_asset_id=x.asset_id
                AND outcome_class='promoted') <> 1 THEN
            RAISE EXCEPTION 'share, asset or attribution changed: %',x.share_id;
        END IF;
    END LOOP;

    SELECT count(*) INTO removed_count FROM video_shares
        WHERE id=ANY(bad_shares) AND state='removed';
    IF removed_count=2 THEN
        RAISE NOTICE 'BARCELONA_CLIPS_ALREADY_REMOVED';
        RETURN;
    ELSIF removed_count<>0 THEN
        RAISE EXCEPTION 'partial previous repair; refuse to guess';
    END IF;

    UPDATE video_shares SET state='removed',removed_reason='policy',removed_at=now()
        WHERE id=ANY(bad_shares) AND event_id=ANY(targets) AND state='active';
    GET DIAGNOSTICS changed_count=ROW_COUNT;
    IF changed_count<>2 THEN
        RAISE EXCEPTION 'expected exactly two revocations';
    END IF;
    -- Public ranks are read-derived. Do not rewrite compatibility ranks,
    -- accepted evaluations, source attribution, topology or event timestamps.
    RAISE NOTICE 'BARCELONA_CLIPS_REMOVAL_READY: two shares; caller must commit';
END
$repair$;
