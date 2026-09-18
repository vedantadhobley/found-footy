-- Retain complete, ordered before/after rows for the exact two-event repair scope.
BEGIN READ ONLY;
SET LOCAL statement_timeout='15s';
WITH targets AS (
    SELECT unnest(ARRAY['96a507f2-ad12-48cb-bac4-044e63a6ef38',
                       'c1499da3-81a4-4c9b-9a8d-72ca551d3bce']::uuid[]) AS id
)
SELECT jsonb_build_object(
    'fixture',(SELECT to_jsonb(t) FROM fixtures t WHERE id=1570385),
    'events',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM events t WHERE id IN (SELECT id FROM targets)),
    'assets',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM video_assets t WHERE event_id IN (SELECT id FROM targets)),
    'shares',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM video_shares t WHERE event_id IN (SELECT id FROM targets)),
    'candidates',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM event_search_candidates t WHERE event_id IN (SELECT id FROM targets)),
    'downstream',(SELECT jsonb_agg(to_jsonb(t) ORDER BY event_id,workflow_type,workflow_id) FROM event_downstream_workflows t WHERE event_id IN (SELECT id FROM targets)),
    'validations',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM video_asset_validations t WHERE event_id IN (SELECT id FROM targets)),
    'selection',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM video_selection_commits t WHERE event_id IN (SELECT id FROM targets))
);
COMMIT;
