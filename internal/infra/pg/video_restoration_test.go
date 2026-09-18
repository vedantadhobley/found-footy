// The bounded FF-092 repair is rehearsed against real Postgres and read models.
package pg_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

const (
	restoreEvent = "d7db1660-1055-4651-b3ef-75d4e6dc3ad3"
	restoreA     = "86fe5bb9-935f-5cbd-8bba-f7cdf873b6bf"
	restoreB     = "3da095d5-23eb-5c83-ac6f-90b9037e17ad"
	restoreD     = "b170b61c-38a9-545f-9a2d-29477869d886"
	restoreU     = "cdd20be9-1b1f-598b-b315-ebda731f0c01"
	restoreOwner = "af6f79b0-2d5a-45f1-afc2-979cd2597514"
)

// restorationFixture retains real identity/count evidence, not downloaded media.
type restorationFixture struct {
	Assets []struct {
		ID           string `json:"id"`
		MD5          string `json:"md5"`
		Observations int    `json:"observations"`
	} `json:"assets"`
	Candidates []struct {
		ID       string          `json:"candidate"`
		Observed string          `json:"observed"`
		Class    string          `json:"class"`
		Detail   json.RawMessage `json:"detail"`
		At       time.Time       `json:"outcome_at"`
	} `json:"candidates"`
}

// seedRestoration inserts the measured incident shape plus an unrelated event.
func seedRestoration(t *testing.T, pool *pg.Pool) restorationFixture {
	t.Helper()
	ctx := t.Context()
	data, err := os.ReadFile("testdata/mastantuono-restoration.json")
	require.NoError(t, err)
	var fixture restorationFixture
	require.NoError(t, json.Unmarshal(data, &fixture))
	completedFixture(t, ctx, pg.NewFixtureRepo(pool), 1550126, time.Date(2026, 9, 11, 18, 45, 0, 0, time.UTC))
	_, err = pool.Exec(ctx, `
		INSERT INTO events (id,fixture_id,natural_key,event_type,detail,team_id,team_name,player_name,minute,updated_at)
		VALUES ($1,1550126,'restoration-goal-2','goal','Normal Goal',502,'Fiorentina','F. Mastantuono',30,'2026-09-11T21:43:30.300933Z'),
		       ('d0a46df7-e3fc-4892-b748-ee584124f5de',1550126,'restoration-goal-1','goal','Normal Goal',502,'Fiorentina','F. Mastantuono',29,'2026-09-11T21:43:30.300933Z');
	`, restoreEvent)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows (event_id,workflow_type,workflow_id,completed_at,outcome_class)
		VALUES ($1::uuid,'discovery','event-' || $1::uuid::text,'2026-09-11T19:38:53Z','assets_surfaced')`, restoreEvent)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO video_assets (id,event_id,fixture_id,s3_bucket,s3_key,md5,hash_version,frame_hashes,
			width,height,duration_ms,file_size_bytes,frame_rate,popularity,superseded_by,first_seen_at)
		SELECT x.id,$2::uuid,1550126,'found-footy','assets/1550126/' || $2::uuid::text || '/' || x.id::text || '.mp4',
			decode(x.md5,'hex'),x.hash_version,decode('0000000000000001','hex'),1280,720,
			x.duration_ms,x.file_size_bytes,x.frame_rate,x.popularity,x.superseded_by,x.first_seen_at
		FROM jsonb_to_recordset($1::jsonb->'assets') AS x(id uuid,md5 text,hash_version text,duration_ms int,
			file_size_bytes bigint,frame_rate double precision,popularity int,superseded_by uuid,first_seen_at timestamptz)
	`, string(data), restoreEvent)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO video_shares (id,asset_id,event_id,state,rank,timestamp_verified,extracted_minute,created_at)
		SELECT x.share_id,x.id,$2,x.share_state::share_state,
			CASE x.share_id WHEN 's_a49bdc388253' THEN 1 WHEN 's_a1029d0a2013' THEN 2 ELSE 3 END,
			x.verified,x.extracted_minute,x.first_seen_at
		FROM jsonb_to_recordset($1::jsonb->'assets') AS x(id uuid,share_id text,share_state text,
			verified boolean,extracted_minute int,first_seen_at timestamptz) WHERE x.share_id IS NOT NULL
	`, string(data), restoreEvent)
	require.NoError(t, err)
	observed := map[string]int{}
	for _, c := range fixture.Candidates {
		observed[c.Observed]++
		url := "https://x.com/example/status/" + c.ID
		if c.ID == restoreOwner {
			url = "https://x.com/GoalsXtra/status/2098491069528785033"
		}
		seedRestorationCandidate(t, pool, c.ID, url, c.Class, c.Observed, restoreA, c.Detail, c.At)
	}
	for _, a := range fixture.Assets {
		for n := observed[a.ID]; n < a.Observations; n++ {
			id := uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "%s:%d", a.ID, n)).String()
			class, credit := "duplicate", restoreA
			if a.ID == restoreU {
				class, credit = "promoted", restoreU
			} else if a.ID == restoreA && n == 0 {
				class = "promoted"
			} else if a.ID == "d9295388-0c7a-5ab0-a949-52213f65d770" && n == 0 {
				class = "superseded"
			}
			detail := json.RawMessage(fmt.Sprintf(`{"winner_asset_id":%q}`, credit))
			seedRestorationCandidate(t, pool, id, "https://x.com/example/status/"+id, class, a.ID, credit, detail, time.Date(2026, 9, 11, 19, 20, 0, 0, time.UTC))
		}
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO event_search_candidates (event_id,fixture_id,search_attempt,query,tweet_url,video_page_url,outcome_class,outcome_at)
		SELECT $1,1550126,1,'test','https://x.com/example/status/rejected-' || n,'test',
			CASE WHEN n <= 25 THEN 'rejected' ELSE 'failed' END,'2026-09-11T19:30:00Z'
		FROM generate_series(1,87) n;
	`, restoreEvent)
	require.NoError(t, err)
	return fixture
}

// seedRestorationCandidate creates one vote without invoking the buggy policy.
func seedRestorationCandidate(t *testing.T, pool *pg.Pool, id, url, class, observed, credit string, detail json.RawMessage, at time.Time) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `INSERT INTO event_search_candidates
		(id,event_id,fixture_id,search_attempt,query,tweet_url,video_page_url,outcome_class,observed_asset_id,credited_asset_id,outcome_detail,outcome_at)
		VALUES ($1,$2,1550126,1,'test',$3,'test',$4,$5,$6,$7,$8)`, id, restoreEvent, url, class, observed, credit, []byte(detail), at)
	require.NoError(t, err)
}

// restorationSnapshot includes full rows so retries and failures cannot hide writes.
func restorationSnapshot(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) string {
	t.Helper()
	var state string
	require.NoError(t, db.QueryRow(t.Context(), `SELECT jsonb_build_object(
		'fixtures',(SELECT jsonb_agg(to_jsonb(f) ORDER BY id) FROM fixtures f),
		'events',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM events e),
		'downstream',(SELECT jsonb_agg(to_jsonb(d) ORDER BY workflow_id) FROM event_downstream_workflows d),
		'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM video_assets a),
		'shares',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM video_shares s),
		'candidates',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM event_search_candidates c)
	)::text`).Scan(&state))
	return state
}

// TestMastantuonoRestoration runs the actual repair SQL, never a test-side copy.
func TestMastantuonoRestoration(t *testing.T) {
	_, pool, _ := setupRepo(t)
	fixture := seedRestoration(t, pool)
	sql, err := os.ReadFile("../../../scripts/repair_mastantuono_30/repair.sql")
	require.NoError(t, err)
	ctx := t.Context()
	base := restorationSnapshot(t, pool)
	failures := []struct {
		name, mutation, message string
	}{
		{"missing_event", `DELETE FROM video_shares WHERE event_id='` + restoreEvent + `'; DELETE FROM event_search_candidates WHERE event_id='` + restoreEvent + `'; DELETE FROM events WHERE id='` + restoreEvent + `'`, "event identity missing"},
		{"changed_event", `UPDATE events SET minute=31 WHERE id='` + restoreEvent + `'`, "event changed"},
		{"removed_event", `UPDATE events SET removed=true,removed_reason='var',removed_at=now() WHERE id='` + restoreEvent + `'`, "event changed"},
		{"pending_downstream", `UPDATE event_downstream_workflows SET completed_at=NULL`, "downstream state changed"},
		{"extra_downstream", `INSERT INTO event_downstream_workflows (event_id,workflow_type,workflow_id,completed_at) VALUES ('` + restoreEvent + `','replay','test',now())`, "downstream state changed"},
		{"stale_count", `UPDATE video_assets SET popularity=37 WHERE id='` + restoreA + `'`, "asset inventory"},
		{"broken_subtree", `UPDATE video_assets SET superseded_by='` + restoreA + `' WHERE id='` + restoreD + `'`, "asset inventory"},
		{"cycle", `UPDATE video_assets SET superseded_by='` + restoreD + `' WHERE id='` + restoreB + `'`, "asset inventory"},
		{"reclaimed", `UPDATE video_assets SET object_reclaimed_at=now() WHERE id='` + restoreB + `'`, "asset inventory"},
		{"wrong_key", `UPDATE video_assets SET s3_key='wrong.mp4' WHERE id='` + restoreB + `'`, "asset inventory"},
		{"wrong_bucket", `UPDATE video_assets SET s3_bucket='wrong' WHERE id='` + restoreB + `'`, "asset inventory"},
		{"occupied_rank", `UPDATE video_shares SET rank=4 WHERE id='s_85ad8960787c'`, "share inventory"},
		{"wrong_clock", `UPDATE video_shares SET extracted_minute=28 WHERE id='s_1b640c847760'`, "share inventory"},
		{"partial_repair", `UPDATE video_assets SET superseded_by=NULL WHERE id='` + restoreB + `'`, "asset inventory"},
		{"pending_candidate", `UPDATE event_search_candidates SET outcome_class='pending' WHERE id='` + restoreOwner + `'`, "candidate identity"},
		{"wrong_promoter", `UPDATE event_search_candidates SET tweet_url='https://x.com/wrong' WHERE id='` + restoreOwner + `'`, "candidate identity"},
		{"changed_candidate_id", `UPDATE event_search_candidates SET id=gen_random_uuid() WHERE id='` + restoreOwner + `'`, "candidate identity"},
		{"missing_credit", `UPDATE event_search_candidates SET credited_asset_id=NULL WHERE id='` + restoreOwner + `'`, "candidate identity"},
		{"wrong_winner_detail", `UPDATE event_search_candidates SET outcome_detail='{}' WHERE id='` + restoreOwner + `'`, "candidate identity"},
		{"extra_observation", `UPDATE event_search_candidates SET observed_asset_id='` + restoreB + `' WHERE observed_asset_id='` + restoreD + `'`, "asset inventory"},
		{"swapped_observation", `UPDATE event_search_candidates SET observed_asset_id=CASE WHEN id='` + restoreOwner + `' THEN '` + restoreD + `'::uuid ELSE '` + restoreB + `'::uuid END WHERE id IN ('` + restoreOwner + `','01c77fb2-3350-4a64-a1c4-cb3acc48cdf4')`, "candidate identity"},
		{"expanded_subtree", `INSERT INTO video_assets (event_id,fixture_id,s3_bucket,s3_key,md5,frame_hashes,width,height,duration_ms,file_size_bytes,superseded_by)
			VALUES ('` + restoreEvent + `',1550126,'found-footy','extra.mp4',decode('00000000000000000000000000000000','hex'),decode('0000000000000001','hex'),1280,720,1000,1000,'` + restoreB + `')`, "asset inventory"},
		{"unexpected_column_write", `CREATE FUNCTION corrupt_restoration() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.width := NEW.width+1; RETURN NEW; END $$;
			CREATE TRIGGER corrupt_restoration BEFORE UPDATE ON video_assets FOR EACH ROW EXECUTE FUNCTION corrupt_restoration()`, "postcondition failed"},
		{"suppressed_write", `CREATE FUNCTION suppress_restoration() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
			CREATE TRIGGER suppress_restoration BEFORE UPDATE ON video_shares FOR EACH ROW EXECUTE FUNCTION suppress_restoration()`, "expected one share update"},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback(ctx) }()
			_, err = tx.Exec(ctx, tc.mutation)
			require.NoError(t, err)
			before := restorationSnapshot(t, tx)
			_, err = tx.Exec(ctx, `SET LOCAL found_footy.repair_approval='ff092-mastantuono-30'; SET LOCAL statement_timeout='20s'; SAVEPOINT repair_attempt`)
			require.NoError(t, err)
			_, err = tx.Exec(ctx, string(sql))
			require.ErrorContains(t, err, tc.message)
			_, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT repair_attempt`)
			require.NoError(t, err)
			require.JSONEq(t, before, restorationSnapshot(t, tx), "a failed repair must leave no partial changes")
		})
	}
	require.JSONEq(t, base, restorationSnapshot(t, pool))
	t.Run("disabled_by_default", func(t *testing.T) {
		_, err := pool.Exec(ctx, string(sql))
		require.ErrorContains(t, err, "repair disabled")
		require.JSONEq(t, base, restorationSnapshot(t, pool))
	})
	t.Run("waits_for_event_owner", func(t *testing.T) {
		owner, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = owner.Rollback(ctx) }()
		_, err = owner.Exec(ctx, `SELECT 1 FROM events WHERE id=$1 FOR UPDATE`, restoreEvent)
		require.NoError(t, err)
		repair, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = repair.Rollback(ctx) }()
		_, err = repair.Exec(ctx, `SET LOCAL found_footy.repair_approval='ff092-mastantuono-30'`)
		require.NoError(t, err)
		bounded, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		_, err = repair.Exec(bounded, string(sql))
		require.ErrorIs(t, err, context.DeadlineExceeded, "repair must wait for the event owner's lock")
		require.JSONEq(t, base, restorationSnapshot(t, pool))
	})

	// Synthetic replay detail proves repairs preserve existing forensic extras.
	_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_detail=outcome_detail || '{"replay":{"kind":"rehearsal"}}'::jsonb WHERE id=$1`, restoreOwner)
	require.NoError(t, err)
	beforeCommit := time.Now()
	apply := func() {
		t.Helper()
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, `SET LOCAL found_footy.repair_approval='ff092-mastantuono-30'; SET LOCAL statement_timeout='20s'`)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, string(sql))
		require.NoError(t, err)
		require.NoError(t, tx.Commit(ctx))
	}
	apply()
	after := restorationSnapshot(t, pool)
	// Lost commit acknowledgement or failed notification: rerun is an exact no-op.
	apply()
	require.JSONEq(t, after, restorationSnapshot(t, pool))
	t.Run("retry_rejects_changed_poststate", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, `UPDATE video_assets SET popularity=23 WHERE id=$1`, restoreA)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `SET LOCAL found_footy.repair_approval='ff092-mastantuono-30'`)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, string(sql))
		require.ErrorContains(t, err, "asset inventory")
	})
	assets, shares := pg.NewAssetRepo(pool), pg.NewShareRepo(pool)
	live, err := shares.ListLiveForEvent(ctx, uuid.MustParse(restoreEvent))
	require.NoError(t, err)
	require.Len(t, live, 2)
	require.Equal(t, "s_a1029d0a2013", live[0].ShareID)
	require.Equal(t, 22, live[0].Popularity)
	require.Equal(t, 1, live[0].Rank)
	require.Equal(t, "s_1b640c847760", live[1].ShareID)
	require.Equal(t, 14, live[1].Popularity)
	require.Equal(t, 2, live[1].Rank)
	resolved, err := shares.ResolveShare(ctx, "s_1b640c847760")
	require.NoError(t, err)
	require.Equal(t, "assets/1550126/"+restoreEvent+"/"+restoreB+".mp4", resolved.Key)
	activities := videoactivity.PersistActivities{Assets: assets, Shares: shares}
	recovered, err := activities.LoadEventAssets(ctx, videoactivity.LoadEventAssetsInput{EventID: uuid.MustParse(restoreEvent)})
	require.NoError(t, err)
	require.Len(t, recovered.Assets, 3, "hidden singleton is still active for recovery")
	require.Len(t, recovered.ExactAliases, 8)
	aliases := make(map[string]string)
	for _, alias := range recovered.ExactAliases {
		aliases[alias.MD5] = alias.AssetID.String()
	}
	for _, a := range fixture.Assets {
		root := restoreA
		switch a.ID {
		case restoreB, restoreD:
			root = restoreB
		case restoreU:
			root = restoreU
		}
		require.Equal(t, root, aliases[a.MD5])
	}
	var pop, credits, rank int
	require.NoError(t, pool.QueryRow(ctx, `SELECT sum(popularity) FROM video_assets WHERE event_id=$1 AND superseded_by IS NULL`, restoreEvent).Scan(&pop))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE event_id=$1 AND credited_asset_id IS NOT NULL`, restoreEvent).Scan(&credits))
	require.Equal(t, 37, pop)
	require.Equal(t, 37, credits)
	require.NoError(t, pool.QueryRow(ctx, `SELECT rank FROM video_shares WHERE id='s_1b640c847760'`).Scan(&rank))
	require.Equal(t, 4, rank)
	for _, c := range fixture.Candidates {
		var class, observed, credit, detail string
		var at time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class,observed_asset_id,credited_asset_id,outcome_detail::text,outcome_at FROM event_search_candidates WHERE id=$1`, c.ID).Scan(&class, &observed, &credit, &detail, &at))
		require.Equal(t, c.Observed, observed)
		require.Equal(t, restoreB, credit)
		if c.ID == restoreOwner {
			require.Equal(t, "promoted", class)
			require.False(t, at.Before(beforeCommit))
			require.JSONEq(t, `{"asset_id":"`+restoreB+`","verified":true,"replay":{"kind":"rehearsal"}}`, detail)
		} else {
			require.Equal(t, "duplicate", class)
			require.True(t, at.Equal(c.At), "duplicate verdict chronology must survive")
		}
	}
}
