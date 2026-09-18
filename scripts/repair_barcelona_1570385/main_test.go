// Operator repair regressions run only against an explicitly named disposable database.
package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// testDatabase isolates each case and refuses every database except the rehearsal target.
func testDatabase(t *testing.T) (context.Context, *pgx.Conn) {
	t.Helper()
	dsn := os.Getenv("BARCA_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("BARCA_TEST_PG_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	var name string
	if err := conn.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "ff_barca_rehearsal" {
		t.Fatal("refusing non-rehearsal database")
	}
	schema := "repair_" + uuid.New().String()[:8]
	if _, err := conn.Exec(ctx, `CREATE SCHEMA `+schema+`; SET search_path TO `+schema+`,public`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })
	sql, err := os.ReadFile("../../internal/infra/pg/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `INSERT INTO fixtures(id,state,api_status_short,api_status_long,api_elapsed,kickoff,
	 home_team_id,home_team_name,away_team_id,away_team_name,league_id,league_name,league_season,
	 home_score,away_score,activated_at,last_polled_at)
	 VALUES(1570385,'active','2h','Second Half',65,'2026-09-16T19:30:00Z',529,'Barcelona',4665,'Racing Santander',
	 140,'La Liga',2026,4,2,'2026-09-16T19:25:00Z',now());
	 INSERT INTO events(fixture_id,natural_key,event_type,detail,team_id,team_name,player_id,player_name,minute,
	 debounce_count,downstream_triggered,removed,removed_reason,removed_at)
	 SELECT 1570385,k,'goal','normal goal',529,'Barcelona',1496,'Test',m,
	 CASE WHEN gone THEN 0 ELSE 3 END,true,gone,CASE WHEN gone THEN 'var'::removal_reason ELSE NULL END,
	 CASE WHEN gone THEN now() ELSE NULL END FROM (VALUES
	 ('529_855_goal_1',8,false),('529_1496_goal_1',25,false),('4665_334014_goal_1',30,false),
	 ('529_855_goal_2',36,true),('529_104853_goal_1',36,false),('529_1496_goal_2',42,false),
	 ('529_386828_missed penalty_1',45,false),('4665_457101_goal_1',65,false)) AS v(k,m,gone);`)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, conn
}

// databaseDigest includes every table the repair is allowed to mutate.
func databaseDigest(t *testing.T, ctx context.Context, conn *pgx.Conn) string {
	t.Helper()
	var digest string
	err := conn.QueryRow(ctx, `SELECT md5(jsonb_build_object(
	 'f',(SELECT jsonb_agg(to_jsonb(f) ORDER BY id) FROM fixtures f),
	 'e',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM events e),
	 'd',(SELECT jsonb_agg(to_jsonb(d) ORDER BY event_id,workflow_id) FROM event_downstream_workflows d),
	 'a',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM event_log a))::text)`).Scan(&digest)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// TestPrepare checks one atomic repair, honest observation time and idempotent retry.
func TestPrepare(t *testing.T) {
	ctx, conn := testDatabase(t)
	start := time.Now().UTC()
	if err := prepare(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var state, status string
	var score, events, registered, audits int
	var observed time.Time
	err := conn.QueryRow(ctx, `SELECT state,api_status_short,home_score,terminal_observed_at,
	 (SELECT count(*) FROM events),(SELECT count(*) FROM event_downstream_workflows),
	 (SELECT count(*) FROM event_log) FROM fixtures WHERE id=1570385`).Scan(&state, &status, &score, &observed, &events, &registered, &audits)
	if err != nil {
		t.Fatal(err)
	}
	if state != "completed" || status != "ft" || score != 7 || events != 11 || registered != 3 || audits != 1 || observed.Before(start) {
		t.Fatalf("bad post-state: %s %s %d %d %d %d %s", state, status, score, events, registered, audits, observed)
	}
	var valid int
	err = conn.QueryRow(ctx, `SELECT count(*) FROM events e JOIN event_downstream_workflows d ON d.event_id=e.id
	 WHERE e.first_seen_at=$1 AND d.completed_at IS NULL
	 AND d.metadata#>>'{search_window,earliest_tweet_at}'='2026-09-16T19:30:00Z'
	 AND d.metadata#>>'{search_window,allow_seen_stop}'='false'
	 AND e.telemetry->>'provider_debounce_bypassed'='true'`, observed).Scan(&valid)
	if err != nil || valid != 3 {
		t.Fatalf("bad recovery metadata: %d %v", valid, err)
	}
	before := databaseDigest(t, ctx, conn)
	if err := prepare(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if databaseDigest(t, ctx, conn) != before {
		t.Fatal("retry changed state")
	}
}

// TestPrepareRejectsConflict fails closed without partially updating a reviewed fixture.
func TestPrepareRejectsConflict(t *testing.T) {
	cases := map[string]string{
		"score":            `UPDATE fixtures SET home_score=5`,
		"kickoff":          `UPDATE fixtures SET kickoff=kickoff+interval '1 day'`,
		"new event":        `INSERT INTO events(fixture_id,natural_key,event_type,detail,team_id,team_name,minute) VALUES(1570385,'new','goal','normal goal',529,'Barcelona',70)`,
		"pending workflow": `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id) SELECT id,'discovery','test' FROM events LIMIT 1`,
		"partial debounce": `UPDATE events SET debounce_count=2 WHERE NOT removed`,
		"existing removed": `UPDATE events SET removed=true,removed_reason='var',removed_at=now() WHERE NOT removed`,
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, conn := testDatabase(t)
			if _, err := conn.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
			before := databaseDigest(t, ctx, conn)
			if err := prepare(ctx, conn); err == nil {
				t.Fatal("conflicting repair succeeded")
			}
			if databaseDigest(t, ctx, conn) != before {
				t.Fatal("failed transaction changed state")
			}
		})
	}
}

// TestRepairRequiresToken protects against accidentally executing the SQL alone.
func TestRepairRequiresToken(t *testing.T) {
	ctx, conn := testDatabase(t)
	before := databaseDigest(t, ctx, conn)
	if _, err := conn.Exec(ctx, repairSQL); err == nil {
		t.Fatal("unapproved SQL succeeded")
	}
	if databaseDigest(t, ctx, conn) != before {
		t.Fatal("unapproved SQL changed state")
	}
}
