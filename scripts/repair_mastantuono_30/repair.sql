-- One-event FF-092 repair; no schema, object, workflow, or NATS mutation.
-- Requires an explicit transaction and SET LOCAL found_footy.repair_approval
-- = 'ff092-mastantuono-30'. This token is an accident guard, not authorization.
DO $repair$
DECLARE
    target CONSTANT uuid := 'd7db1660-1055-4651-b3ef-75d4e6dc3ad3';
    keeper CONSTANT uuid := '86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf';
    restored CONSTANT uuid := '3da095d5-23eb-5c83-ac6f-90b9037e17ad';
    descendant CONSTANT uuid := 'b170b61c-38a9-545f-9a2d-29477869d886';
    promoter CONSTANT uuid := 'af6f79b0-2d5a-45f1-afc2-979cd2597514';
    -- Exact accepted-variant inventory and immutable observation counts.
    assets CONSTANT jsonb := '[
      {"id":"d9295388-0c7a-5ab0-a949-52213f65d770","md5":"95f1240a933fc9f79a611e8134ea34a7","parent":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","pop":2,"observations":3},
      {"id":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","md5":"731621c93d168bdfac320d60a77482c6","parent":null,"pop":36,"observations":14},
      {"id":"3da095d5-23eb-5c83-ac6f-90b9037e17ad","md5":"6e1003b5a45f3c44f012f29b2eecd213","parent":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","pop":6,"observations":9},
      {"id":"b170b61c-38a9-545f-9a2d-29477869d886","md5":"2095f0fb68f61376f7bd52c70226bd0c","parent":"3da095d5-23eb-5c83-ac6f-90b9037e17ad","pop":1,"observations":5},
      {"id":"f46097f2-e624-5fb9-98fa-5a9a02b9b958","md5":"bf1f217e900aba00b75d0575b2235ad4","parent":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","pop":1,"observations":1},
      {"id":"256e9d65-b9f6-50d5-b74d-0cbbfa814af9","md5":"a0e4901d96d4f05aa3de0f2995888596","parent":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","pop":1,"observations":2},
      {"id":"cdd20be9-1b1f-598b-b315-ebda731f0c01","md5":"d746f8b03512ea36faeaa90fe5ec6060","parent":null,"pop":1,"observations":1},
      {"id":"8abc3c1f-edc1-5dce-a0c9-4005cd845272","md5":"31a0b9fd52f08cfaa94399701bc258b5","parent":"86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf","pop":1,"observations":2}
    ]';
    -- Only these candidate IDs can move credit; nine B observations, five D.
    candidates CONSTANT jsonb := '[
      ["01c77fb2-3350-4a64-a1c4-cb3acc48cdf4","b170b61c-38a9-545f-9a2d-29477869d886"],
      ["0943f7bb-0608-4934-ad8f-f659ffd8fc4c","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["1a7722f7-96b8-4e2a-9751-f4b5f6f7f847","b170b61c-38a9-545f-9a2d-29477869d886"],
      ["26a2039f-11a6-4a56-96a9-52ce98811bb1","b170b61c-38a9-545f-9a2d-29477869d886"],
      ["73cb9af5-8977-4ae9-b755-68a3dfb69264","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["79875090-4271-490a-a3c4-c8d97c5b8d1b","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["7ff3b6f9-9a97-4474-8443-38b144ae7434","b170b61c-38a9-545f-9a2d-29477869d886"],
      ["a2cc179e-4f47-4f0f-b649-8b17ee523791","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["af6f79b0-2d5a-45f1-afc2-979cd2597514","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["b937110b-1471-4671-8040-e0211d19585d","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["c42072cf-e0ef-44b6-a93a-aa1103fe6013","b170b61c-38a9-545f-9a2d-29477869d886"],
      ["c9f02298-8fa3-4fda-b14b-feb7132c5ec7","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["d504df68-231d-4651-916c-82f5886fd429","3da095d5-23eb-5c83-ac6f-90b9037e17ad"],
      ["d881e27a-87de-4b91-b823-42383ff8a90f","3da095d5-23eb-5c83-ac6f-90b9037e17ad"]
    ]';
    selected_ids uuid[];
    current_state jsonb;
    expected_state jsonb;
    before_image jsonb;
    repaired boolean;
    repair_time timestamptz := clock_timestamp();
    affected integer;
    pass integer;
BEGIN
    IF current_setting('found_footy.repair_approval', true) IS DISTINCT FROM 'ff092-mastantuono-30' THEN
        RAISE EXCEPTION 'FF092 repair disabled: explicit operation token required';
    END IF;
    PERFORM set_config('lock_timeout', '5s', true);
    SELECT array_agg((v->>0)::uuid) INTO selected_ids FROM jsonb_array_elements(candidates) v;

    -- Same event-first lock order as accepted placement and event removal.
    PERFORM 1 FROM events WHERE id = target AND fixture_id = 1550126 FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'FF092 event identity missing'; END IF;
    PERFORM 1 FROM event_downstream_workflows WHERE event_id = target ORDER BY workflow_id FOR UPDATE;
    PERFORM 1 FROM video_assets WHERE event_id = target ORDER BY id FOR UPDATE;
    PERFORM 1 FROM video_shares WHERE event_id = target ORDER BY id FOR UPDATE;
    PERFORM 1 FROM event_search_candidates WHERE event_id = target ORDER BY id FOR UPDATE;

    IF NOT EXISTS (SELECT 1 FROM events e JOIN fixtures f ON f.id = e.fixture_id
        WHERE e.id = target AND NOT e.removed AND e.minute = 30 AND e.extra IS NULL
          AND e.updated_at = '2026-09-11T21:43:30.300933Z' AND f.state = 'completed') THEN
        RAISE EXCEPTION 'FF092 event changed, removed, or fixture not completed';
    END IF;
    IF (SELECT count(*) FROM event_downstream_workflows WHERE event_id = target) <> 1
       OR NOT EXISTS (SELECT 1 FROM event_downstream_workflows WHERE event_id = target
           AND workflow_id = 'event-' || target::text AND completed_at IS NOT NULL
           AND outcome_class = 'assets_surfaced') THEN
        RAISE EXCEPTION 'FF092 downstream state changed';
    END IF;

    SELECT superseded_by IS NULL INTO repaired FROM video_assets WHERE id = restored AND event_id = target;
    IF repaired IS NULL THEN RAISE EXCEPTION 'FF092 restored asset missing'; END IF;

    -- Both the initial state and a complete prior repair must match this shape.
    IF (SELECT count(*) FROM video_assets WHERE event_id = target) <> 8 OR EXISTS (
        SELECT 1 FROM jsonb_to_recordset(assets) AS x(id uuid, md5 text, parent uuid, pop int, observations int)
        LEFT JOIN video_assets a ON a.id = x.id AND a.event_id = target
        WHERE a.id IS NULL OR a.fixture_id <> 1550126 OR encode(a.md5,'hex') <> x.md5
          OR a.superseded_by IS DISTINCT FROM CASE WHEN repaired AND x.id = restored THEN NULL::uuid ELSE x.parent END
          OR a.popularity <> CASE WHEN repaired AND x.id = restored THEN 14 WHEN repaired AND x.id = keeper THEN 22 ELSE x.pop END
          OR a.object_reclaimed_at IS NOT NULL OR a.s3_bucket <> 'found-footy'
          OR a.s3_key <> 'assets/1550126/' || target::text || '/' || a.id::text || '.mp4'
          OR (SELECT count(*) FROM event_search_candidates c WHERE c.observed_asset_id = a.id) <> x.observations
    ) OR NOT EXISTS (SELECT 1 FROM video_assets WHERE id = restored
                     AND file_size_bytes = 2148500 AND width = 1280 AND height = 720 AND duration_ms = 12757) THEN
        RAISE EXCEPTION 'FF092 asset inventory, lineage, media, or popularity changed';
    END IF;
    IF (SELECT count(*) FROM video_shares WHERE event_id = target) <> 4 OR EXISTS (
        SELECT 1 FROM (VALUES
          ('s_a49bdc388253','d9295388-0c7a-5ab0-a949-52213f65d770'::uuid,'superseded',1,true,28),
          ('s_a1029d0a2013',keeper,'active',2,true,28),
          ('s_1b640c847760',restored,CASE WHEN repaired THEN 'active' ELSE 'superseded' END,CASE WHEN repaired THEN 4 ELSE 3 END,true,29),
          ('s_85ad8960787c','cdd20be9-1b1f-598b-b315-ebda731f0c01'::uuid,'active',3,false,NULL::int)
        ) AS x(id, asset_id, state, rank, verified, minute)
        LEFT JOIN video_shares s ON s.id = x.id AND s.event_id = target
        WHERE s.id IS NULL OR s.asset_id <> x.asset_id OR s.state::text <> x.state
          OR s.rank <> x.rank OR s.timestamp_verified <> x.verified
          OR s.extracted_minute IS DISTINCT FROM x.minute OR s.removed_reason IS NOT NULL OR s.removed_at IS NOT NULL
    ) THEN RAISE EXCEPTION 'FF092 share inventory, rank, or clock changed'; END IF;

    IF (SELECT count(*) FROM event_search_candidates WHERE event_id = target) <> 124 OR EXISTS (
        SELECT 1 FROM (VALUES ('duplicate',33),('promoted',CASE WHEN repaired THEN 3 ELSE 2 END),
          ('superseded',CASE WHEN repaired THEN 1 ELSE 2 END),('rejected',25),('failed',62)) x(class,n)
        WHERE (SELECT count(*) FROM event_search_candidates c WHERE c.event_id = target AND c.outcome_class = x.class) <> x.n
    ) OR EXISTS (
        SELECT 1 FROM event_search_candidates c LEFT JOIN video_assets a ON a.id = c.observed_asset_id
        WHERE c.event_id = target AND (
          (c.outcome_class IN ('promoted','duplicate','superseded') AND
            (a.id IS NULL OR c.credited_asset_id IS DISTINCT FROM CASE
              WHEN a.id = 'cdd20be9-1b1f-598b-b315-ebda731f0c01'::uuid THEN a.id
              WHEN repaired AND a.id IN (restored,descendant) THEN restored ELSE keeper END))
          OR (c.outcome_class IN ('failed','rejected') AND (c.observed_asset_id IS NOT NULL OR c.credited_asset_id IS NOT NULL))
        )
    ) OR EXISTS (
        SELECT 1 FROM jsonb_array_elements(candidates) x
        LEFT JOIN event_search_candidates c ON c.id = (x->>0)::uuid AND c.event_id = target
        WHERE c.id IS NULL OR c.observed_asset_id IS DISTINCT FROM (x->>1)::uuid
          OR c.outcome_class <> CASE WHEN c.id = promoter THEN CASE WHEN repaired THEN 'promoted' ELSE 'superseded' END ELSE 'duplicate' END
          OR c.reject_reason IS NOT NULL OR c.outcome_at IS NULL
          OR CASE WHEN repaired AND c.id = promoter
             THEN NOT (COALESCE(c.outcome_detail,'{}') @> jsonb_build_object('asset_id',restored,'verified',true)) OR c.outcome_detail ? 'winner_asset_id'
             ELSE c.outcome_detail->>'winner_asset_id' IS DISTINCT FROM (CASE WHEN repaired THEN restored ELSE keeper END)::text END
    ) OR NOT EXISTS (SELECT 1 FROM event_search_candidates WHERE id = promoter AND event_id = target
        AND tweet_url = 'https://x.com/GoalsXtra/status/2098491069528785033') THEN
        RAISE EXCEPTION 'FF092 candidate identity, outcomes, or credit changed';
    END IF;
    IF repaired THEN
        RAISE NOTICE 'FF092_REPAIR_ALREADY_APPLIED: no rows changed; notification is a separate step';
        RETURN;
    END IF;

    FOR pass IN 0..1 LOOP
        -- Compare full rows, not just counts. Unspecified columns, the other
        -- fixture events, and all immutable evidence must survive unchanged.
        SELECT jsonb_build_object(
          'fixture',(SELECT to_jsonb(f) FROM fixtures f WHERE id=1550126),
          'events',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM events e WHERE fixture_id=1550126),
          'downstream',(SELECT jsonb_agg(to_jsonb(d) ORDER BY event_id,workflow_type,workflow_id) FROM event_downstream_workflows d WHERE event_id IN (SELECT id FROM events WHERE fixture_id=1550126)),
          'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM video_assets a WHERE fixture_id=1550126),
          'shares',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM video_shares s WHERE event_id IN (SELECT id FROM events WHERE fixture_id=1550126)),
          'candidates',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM event_search_candidates c WHERE fixture_id=1550126)
        ) INTO current_state;
        IF pass = 1 THEN
            IF current_state IS DISTINCT FROM expected_state THEN
                RAISE EXCEPTION 'FF092 postcondition failed: unexpected row or column change';
            END IF;
            EXIT;
        END IF;
        -- Emit only bounded mutable-field before-images, never tweet text,
        -- media URLs, credentials, or the full forensic row snapshots.
        SELECT jsonb_build_object(
          'assets',(SELECT jsonb_agg(jsonb_build_object('id',v->'id','popularity',v->'popularity','superseded_by',v->'superseded_by')) FROM jsonb_array_elements(current_state->'assets') v WHERE (v->>'id')::uuid IN (keeper,restored)),
          'share',(SELECT jsonb_build_object('id',id,'state',state,'rank',rank) FROM video_shares WHERE id='s_1b640c847760'),
          'candidates',(SELECT jsonb_agg(jsonb_build_object('id',id,'credited_asset_id',credited_asset_id,'outcome_class',outcome_class,'outcome_detail',outcome_detail,'outcome_at',outcome_at) ORDER BY id) FROM event_search_candidates WHERE id=ANY(selected_ids))
        ) INTO before_image;
        expected_state := current_state;
        SELECT jsonb_set(expected_state,'{assets}',jsonb_agg(CASE
            WHEN (v->>'id')::uuid = keeper THEN v || jsonb_build_object('popularity',22)
            WHEN (v->>'id')::uuid = restored THEN v || jsonb_build_object('popularity',14,'superseded_by',NULL)
            ELSE v END ORDER BY v->>'id')) INTO expected_state FROM jsonb_array_elements(current_state->'assets') v;
        SELECT jsonb_set(expected_state,'{shares}',jsonb_agg(CASE
            WHEN v->>'id' = 's_1b640c847760' THEN v || jsonb_build_object('state','active','rank',4)
            ELSE v END ORDER BY v->>'id')) INTO expected_state FROM jsonb_array_elements(current_state->'shares') v;
        SELECT jsonb_set(expected_state,'{candidates}',jsonb_agg(CASE
            WHEN (v->>'id')::uuid = ANY(selected_ids) THEN v || jsonb_build_object(
              'credited_asset_id',restored,
              'outcome_class',CASE WHEN (v->>'id')::uuid = promoter THEN 'promoted' ELSE 'duplicate' END,
              'outcome_at',CASE WHEN (v->>'id')::uuid = promoter THEN to_jsonb(repair_time) ELSE v->'outcome_at' END,
              'outcome_detail',CASE WHEN (v->>'id')::uuid = promoter
                THEN ((v->'outcome_detail') - 'winner_asset_id') || jsonb_build_object('asset_id',restored,'verified',true)
                ELSE v->'outcome_detail' || jsonb_build_object('winner_asset_id',restored) END)
            ELSE v END ORDER BY v->>'id')) INTO expected_state FROM jsonb_array_elements(current_state->'candidates') v;

        UPDATE event_search_candidates SET credited_asset_id = restored,
            outcome_class = CASE WHEN id = promoter THEN 'promoted' ELSE outcome_class END,
            outcome_detail = CASE WHEN id = promoter THEN (outcome_detail - 'winner_asset_id') || jsonb_build_object('asset_id',restored,'verified',true)
                                  ELSE outcome_detail || jsonb_build_object('winner_asset_id',restored) END,
            outcome_at = CASE WHEN id = promoter THEN repair_time ELSE outcome_at END
        WHERE event_id = target AND id = ANY(selected_ids) AND credited_asset_id = keeper;
        GET DIAGNOSTICS affected = ROW_COUNT;
        IF affected <> 14 THEN RAISE EXCEPTION 'FF092 expected fourteen candidate updates'; END IF;
        UPDATE video_assets a SET popularity = (SELECT count(*) FROM event_search_candidates c WHERE c.credited_asset_id = a.id),
            superseded_by = CASE WHEN a.id = restored THEN NULL::uuid ELSE a.superseded_by END
        WHERE a.event_id = target AND a.id IN (keeper,restored);
        GET DIAGNOSTICS affected = ROW_COUNT;
        IF affected <> 2 THEN RAISE EXCEPTION 'FF092 expected two asset updates'; END IF;
        UPDATE video_shares SET state = 'active', rank = 4
        WHERE event_id = target AND id = 's_1b640c847760' AND state = 'superseded';
        GET DIAGNOSTICS affected = ROW_COUNT;
        IF affected <> 1 THEN RAISE EXCEPTION 'FF092 expected one share update'; END IF;
    END LOOP;
    RAISE NOTICE 'FF092_REPAIR_VALIDATED %', jsonb_build_object('event_id',target,'repair_time',repair_time,
        'before',before_image,'keeper_popularity',22,'restored_popularity',14,'notification_sent',false);
    -- The caller must still COMMIT and independently read back the post-state.
END
$repair$;
