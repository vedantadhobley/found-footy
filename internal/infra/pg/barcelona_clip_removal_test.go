// Rehearse the two-share operator correction without changing accepted history.
package pg_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

const barcelonaRemovalApproval = `SET LOCAL found_footy.repair_approval='barcelona-two-clips-20260917'`

// TestBarcelonaClipRemoval executes the exact production script on an isolated database.
func TestBarcelonaClipRemoval(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	completedFixture(t, ctx, fixtures, 1570385, time.Date(2026, 9, 17, 6, 0, 0, 0, time.UTC))
	_, err := pool.Exec(ctx, `
		UPDATE fixtures SET api_status_short='ft',home_score=7,away_score=2 WHERE id=1570385;
		INSERT INTO events(id,fixture_id,natural_key,event_type,detail,team_id,team_name,player_name,minute)
		VALUES ('96a507f2-ad12-48cb-bac4-044e63a6ef38',1570385,'jesus-79','goal','normal goal',529,'Barcelona','Gabriel Jesus',79),
		       ('c1499da3-81a4-4c9b-9a8d-72ca551d3bce',1570385,'yamal-89','goal','normal goal',529,'Barcelona','Lamine Yamal',89),
		       ('00000000-0000-4000-8000-000000000001',1570385,'unrelated','goal','normal goal',529,'Barcelona','Unrelated',50);
		INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,completed_at,outcome_class)
		SELECT id,'discovery','event-'||id::text,now(),'assets_surfaced' FROM events;
		INSERT INTO video_assets(id,event_id,fixture_id,s3_bucket,s3_key,md5,frame_hashes,width,height,duration_ms,file_size_bytes)
		SELECT a::uuid,e::uuid,1570385,'test',a,decode(m,'hex'),decode('0000000000000001','hex'),1280,720,10000,1000000
		FROM (VALUES
		('19c8e7b7-3a29-540d-b64e-6faa5c31b17e','96a507f2-ad12-48cb-bac4-044e63a6ef38','424d241004711401d295788292cd6bbf'),
		('326d603c-6553-5784-af3c-3c13e8904be6','96a507f2-ad12-48cb-bac4-044e63a6ef38','d25c89f111e76b3c3f6cd1509816517b'),
		('a88516a5-8744-5e4b-9e10-561a43a243dc','c1499da3-81a4-4c9b-9a8d-72ca551d3bce','fad970b61ae474b7e30296f3704f04d1'),
		('63638a1c-0328-5da8-a971-4259317cf6b4','c1499da3-81a4-4c9b-9a8d-72ca551d3bce','985dd768021f39ac1c0689f8cba0bce4'),
		('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','00000000000000000000000000000001')) v(a,e,m);
		INSERT INTO video_shares(id,asset_id,event_id,rank,timestamp_verified,extracted_minute)
		SELECT s,a.id,a.event_id,r,verified,minute FROM (VALUES
		('s_80a1d7ebe2e8','19c8e7b7-3a29-540d-b64e-6faa5c31b17e',1,true,77),
		('s_a584fb5c0d3e','326d603c-6553-5784-af3c-3c13e8904be6',2,true,78),
		('s_aa728bed82cd','a88516a5-8744-5e4b-9e10-561a43a243dc',1,true,88),
		('s_f1fab5939d08','63638a1c-0328-5da8-a971-4259317cf6b4',2,false,NULL::int),
		('s_000000000001','00000000-0000-4000-8000-000000000002',1,true,49)) v(s,asset,r,verified,minute)
		JOIN video_assets a ON a.id=v.asset::uuid;
		INSERT INTO event_search_candidates(event_id,fixture_id,search_attempt,query,tweet_url,video_page_url,
		    outcome_class,outcome_at,observed_asset_id,credited_asset_id,outcome_detail)
		SELECT event_id,fixture_id,1,'test','https://x.com/example/status/'||id::text,'test','promoted',now(),id,id,
		    '{"historical_acceptance":true}'::jsonb FROM video_assets;
	`)
	require.NoError(t, err)
	script, err := os.ReadFile("../../../scripts/repair_barcelona_clips/repair.sql")
	require.NoError(t, err)

	// digest compares whole rows across the fixture and every video-history table.
	digest := func(ignoreRevocation bool) string {
		t.Helper()
		var combined string
		for _, table := range []string{"fixtures", "events", "video_assets", "video_shares", "event_search_candidates", "event_downstream_workflows", "video_asset_validations", "video_selection_commits"} {
			expr := "to_jsonb(t)"
			if ignoreRevocation && table == "video_shares" {
				expr = `CASE WHEN id IN ('s_80a1d7ebe2e8','s_f1fab5939d08') THEN to_jsonb(t)-'state'-'removed_reason'-'removed_at' ELSE to_jsonb(t) END`
			}
			var hash string
			require.NoError(t, pool.QueryRow(ctx, fmt.Sprintf("SELECT md5(COALESCE(jsonb_agg(v ORDER BY v)::text,'[]')) FROM (SELECT %s v FROM %s t) q", expr, table)).Scan(&hash))
			combined += hash
		}
		return combined
	}
	before := digest(false)
	immutable := digest(true)
	for _, tc := range []struct{ name, injection string }{
		{"approval missing", `SET LOCAL found_footy.repair_approval=''`},
		{"fixture changed", `UPDATE fixtures SET home_score=8 WHERE id=1570385`},
		{"event changed", `UPDATE events SET minute=80 WHERE player_name='Gabriel Jesus'`},
		{"workflow pending", `UPDATE event_downstream_workflows SET completed_at=NULL`},
		{"candidate pending", `UPDATE event_search_candidates SET outcome_class='pending' WHERE observed_asset_id='19c8e7b7-3a29-540d-b64e-6faa5c31b17e'`},
		{"credit changed", `UPDATE event_search_candidates SET credited_asset_id='326d603c-6553-5784-af3c-3c13e8904be6' WHERE observed_asset_id='19c8e7b7-3a29-540d-b64e-6faa5c31b17e'`},
		{"media reclaimed", `UPDATE video_assets SET object_reclaimed_at=now() WHERE id='63638a1c-0328-5da8-a971-4259317cf6b4'`},
		{"md5 changed", `UPDATE video_assets SET md5=decode(repeat('00',16),'hex') WHERE id='63638a1c-0328-5da8-a971-4259317cf6b4'`},
		{"partial repair", `UPDATE video_shares SET state='removed',removed_reason='policy',removed_at=now() WHERE id='s_f1fab5939d08'`},
		{"other removal", `UPDATE video_shares SET state='removed',removed_reason='var',removed_at=now() WHERE id='s_f1fab5939d08'`},
		{"failure during write", `CREATE FUNCTION reject_second_removal() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
		IF current_setting('test.revocation_seen',true)='yes' THEN RAISE EXCEPTION 'injected second-write failure'; END IF;
		PERFORM set_config('test.revocation_seen','yes',true); RETURN NEW;
		END $$;
		CREATE TRIGGER reject_second BEFORE UPDATE ON video_shares FOR EACH ROW EXECUTE FUNCTION reject_second_removal();`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback(ctx) }()
			_, err = tx.Exec(ctx, barcelonaRemovalApproval)
			require.NoError(t, err)
			_, err = tx.Exec(ctx, tc.injection)
			require.NoError(t, err)
			_, err = tx.Exec(ctx, string(script))
			require.Error(t, err)
			require.NoError(t, tx.Rollback(ctx))
			require.Equal(t, before, digest(false))
		})
	}
	// Both the first application and an explicit complete retry must succeed.
	for attempt := range 2 {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, barcelonaRemovalApproval)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, string(script))
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
		require.Equal(t, immutable, digest(true))
		if attempt == 0 {
			before = digest(false)
		} else {
			require.Equal(t, before, digest(false), "retry must not change removal timestamps")
		}
	}
	shares := pg.NewShareRepo(pool)
	events := []uuid.UUID{uuid.MustParse("96a507f2-ad12-48cb-bac4-044e63a6ef38"), uuid.MustParse("c1499da3-81a4-4c9b-9a8d-72ca551d3bce")}
	live, err := shares.ListLiveForEvents(ctx, events)
	require.NoError(t, err)
	for i, id := range events {
		require.Len(t, live[id], 1)
		require.Equal(t, []string{"s_a584fb5c0d3e", "s_aa728bed82cd"}[i], live[id][0].ShareID)
		require.Equal(t, 1, live[id][0].Rank)
		snapshot, err := pg.NewPlacementRepo(pool).LoadSelection(ctx, id)
		require.NoError(t, err)
		var prepared []uuid.UUID
		for _, n := range snapshot.Nodes {
			prepared = append(prepared, n.Asset.ID)
		}
		_, err = video.PlanSelection(snapshot, video.SelectionPolicy{MaxHamming: 12, MinRun: 30, MaxGaps: 3}, prepared)
		require.ErrorIs(t, err, video.ErrSelectionMedia, "a revoked root must never silently return")
	}
	for _, id := range []string{"s_80a1d7ebe2e8", "s_f1fab5939d08"} {
		resolved, err := shares.ResolveShare(ctx, id)
		require.NoError(t, err)
		require.Equal(t, video.ShareStateRemoved, resolved.State)
	}
}
