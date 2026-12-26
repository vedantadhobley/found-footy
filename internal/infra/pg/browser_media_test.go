// Firefox media attribution follows candidate identity, never mutable terminal receipts.
package pg_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestBrowserMediaUpgrade verifies immutable known IDs, first sighting facts and exact retry recovery.
func TestBrowserMediaUpgrade(t *testing.T) {
	ctx, pool, _, owner := setupPendingBrowser(t)
	store := pg.NewCandidateRepo(pool)
	acts := &discoveryactivity.Activities{Pool: pool}
	load := func() discoveryactivity.RecoveryCandidate {
		t.Helper()
		state, err := acts.LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
			EventID: owner.EventID, WorkflowType: "discovery", WorkflowID: owner.WorkflowID,
		})
		require.NoError(t, err)
		require.Len(t, state.Candidates, 1)
		return state.Candidates[0]
	}
	first := browserSighting(owner, "1790000000000000001")
	first.BrowserMedia = &discovery.BrowserMedia{
		Decision: "placeholder", MediaID: "1790000000000000002", SourceStatusID: "1790000000000000003",
	}
	inserted, err := store.Observe(ctx, first)
	require.NoError(t, err)
	require.True(t, inserted)
	require.Equal(t, first.BrowserMedia, load().Evidence.BrowserMedia)

	file := first
	file.VideoPageURL, file.DurationSeconds = browserFile, 15
	file.BrowserMedia = &discovery.BrowserMedia{
		Decision: "shared", MediaID: first.BrowserMedia.MediaID, SourceStatusID: first.BrowserMedia.SourceStatusID,
		Variants: []discovery.BrowserVariant{{Width: 1280, Height: 720, Bitrate: 2100000}},
	}
	for _, conflict := range []*discovery.BrowserMedia{
		nil,
		{Decision: "direct"},
		{Decision: "shared", MediaID: "1790000000000000004", SourceStatusID: file.BrowserMedia.SourceStatusID},
		{Decision: "shared", MediaID: file.BrowserMedia.MediaID, SourceStatusID: "1790000000000000004"},
	} {
		bad := file
		bad.BrowserMedia = conflict
		_, err := store.Observe(ctx, bad)
		require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	}
	resolution := file
	resolution.SearchAttempt, resolution.TweetText = 2, "later text"
	for _, evidence := range []discovery.CandidateEvidence{resolution, resolution, first} {
		inserted, err = store.Observe(ctx, evidence)
		require.NoError(t, err)
		require.False(t, inserted)
	}
	modified := *file.BrowserMedia
	modified.Variants = nil
	resolution.BrowserMedia = &modified
	_, err = store.Observe(ctx, resolution)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	file.BrowserWorkflowID = ""
	require.Equal(t, file, load().Evidence)
	require.NoError(t, store.Complete(ctx, file, discovery.OutcomeRejected, "test", nil))
	legacy := file
	legacy.BrowserMedia = nil
	require.NoError(t, store.Complete(ctx, legacy, discovery.OutcomeRejected, "test", nil))
	restored := load()
	require.False(t, restored.Pending)
	require.Equal(t, file, restored.Evidence)
}

// TestBrowserMediaMigration upgrades a legacy row and checks both the SQL and adapter boundaries.
func TestBrowserMediaMigration(t *testing.T) {
	ctx, pool, _, owner := setupPendingBrowser(t)
	store := pg.NewCandidateRepo(pool)
	legacy := browserSighting(owner, "1790000000000000001")
	legacy.BrowserWorkflowID, legacy.VideoPageURL = "", browserFile
	_, err := store.Observe(ctx, legacy)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `ALTER TABLE event_search_candidates DROP COLUMN browser_media CASCADE`)
	require.NoError(t, err)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	var unchanged bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT browser_media IS NULL FROM event_search_candidates
		WHERE event_id=$1 AND tweet_url=$2`, owner.EventID, legacy.TweetURL).Scan(&unchanged))
	require.True(t, unchanged)
	direct := legacy
	direct.TweetURL = discovery.TwitterTweetURL("1790000000000000002")
	direct.BrowserMedia = &discovery.BrowserMedia{Decision: "direct"}
	inserted, err := store.Observe(ctx, direct)
	require.NoError(t, err)
	require.True(t, inserted)
	bad := direct
	bad.BrowserMedia = &discovery.BrowserMedia{Decision: "shared"}
	_, err = store.Observe(ctx, bad)
	require.Error(t, err)
	for _, invalid := range []string{
		`{}`,
		`{"decision":"direct","raw":"body"}`,
		`{"decision":"direct","media_id":"bad"}`,
		`{"decision":"shared","variants":[{"width":1,"height":2,"bitrate":3,"url":"private"}]}`,
		`{"decision":"direct","variants":[{"width":1,"height":2,"bitrate":"secret"}]}`,
	} {
		_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET browser_media=$3::jsonb
			WHERE event_id=$1 AND tweet_url=$2`, owner.EventID, direct.TweetURL, invalid)
		var pgError *pgconn.PgError
		require.ErrorAs(t, err, &pgError, invalid)
		require.Equal(t, "event_search_candidates_browser_media", pgError.ConstraintName)
	}
	_, err = pool.Exec(ctx, `ALTER TABLE event_search_candidates DROP CONSTRAINT event_search_candidates_browser_media`)
	require.NoError(t, err)
	require.ErrorContains(t, pool.VerifyMigrations(ctx, migrations.FS), "event_search_candidates_browser_media")
}
