// Search-health audit tests separate real feed recovery from login success.
package twitter

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// searchHealthAudit retains only the audit fields emitted by a classified search.
type searchHealthAudit struct {
	action string
	fields map[string]any
}

// TestSearchHealthTransitions pins one outage/recovery audit per observed episode.
func TestSearchHealthTransitions(t *testing.T) {
	var audits []searchHealthAudit
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, fields map[string]any) {
		audits = append(audits, searchHealthAudit{action: action, fields: fields})
	}})

	// First successful search establishes no recovery from an unobserved outage.
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Empty(t, audits)
	svc.RecordSearchObservation(twittercontract.ResultUpstreamError, 404)
	svc.RecordSearchObservation(twittercontract.ResultUnknownTimeout, 0)
	svc.RecordSearchObservation(twittercontract.ResultLogin, 200)
	require.Len(t, audits, 1)
	require.Equal(t, "twitter.search_unavailable", audits[0].action)
	require.Equal(t, "upstream_error", audits[0].fields["result_state"])
	require.Equal(t, 404, audits[0].fields["timeline_status"])
	firstFailure := audits[0].fields["unavailable_since"]
	_, err := time.Parse(time.RFC3339Nano, firstFailure.(string))
	require.NoError(t, err)

	svc.RecordSearchObservation(twittercontract.ResultExplicitEmpty, 200)
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Len(t, audits, 2)
	require.Equal(t, "twitter.search_recovered", audits[1].action)
	require.Equal(t, firstFailure, audits[1].fields["unavailable_since"])
	require.GreaterOrEqual(t, audits[1].fields["unavailable_ms"].(int64), int64(0))

	svc.RecordSearchObservation(twittercontract.ResultLogin, 200)
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Len(t, audits, 4)
	require.Equal(t, "twitter.search_unavailable", audits[2].action)
	require.Equal(t, "twitter.search_recovered", audits[3].action)
}

// TestSearchHealthAuthSuccessDoesNotRecover requires actual usable feed evidence.
func TestSearchHealthAuthSuccessDoesNotRecover(t *testing.T) {
	var audits []searchHealthAudit
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, fields map[string]any) {
		audits = append(audits, searchHealthAudit{action: action, fields: fields})
	}})
	svc.RecordSearchObservation(twittercontract.ResultUpstreamError, 404)
	svc.SetState(StateHealthy, "authentication passed")
	svc.SetState(StateLoading, "cookie reload")
	svc.SetState(StateHealthy, "authentication passed again")
	svc.RecordSearchObservation(twittercontract.ResultUpstreamError, 404)
	require.Len(t, audits, 1)
	require.True(t, svc.searchHealth.unavailable)
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Len(t, audits, 2)
	require.Equal(t, "twitter.search_recovered", audits[1].action)
}

// TestSearchHealthUnknownResultsCannotClearOutage rejects old or unbounded states.
func TestSearchHealthUnknownResultsCannotClearOutage(t *testing.T) {
	var audits []searchHealthAudit
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, fields map[string]any) {
		audits = append(audits, searchHealthAudit{action: action, fields: fields})
	}})
	svc.RecordSearchObservation("", 404)
	svc.RecordSearchObservation("private-query auth_token=secret", 9999)
	require.Empty(t, audits)
	svc.RecordSearchObservation(twittercontract.ResultUnknownTimeout, 9999)
	svc.RecordSearchObservation("", 200)
	svc.RecordSearchObservation("private-query auth_token=secret", 200)
	require.Len(t, audits, 1)
	require.NotContains(t, audits[0].fields, "timeline_status")
	svc.RecordSearchObservation(twittercontract.ResultExplicitEmpty, -1)
	require.Len(t, audits, 2)
	encoded, err := json.Marshal(audits[0].fields)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "secret")
	require.NotContains(t, string(encoded), "private-query")
	require.NotContains(t, audits[1].fields, "timeline_status")
}

// TestSearchHealthRejectStatusCannotRecover protects against contradictory inputs.
func TestSearchHealthRejectStatusCannotRecover(t *testing.T) {
	var actions []string
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, _ map[string]any) {
		actions = append(actions, action)
	}})
	svc.RecordSearchObservation(twittercontract.ResultRendered, 404)
	svc.RecordSearchObservation(twittercontract.ResultExplicitEmpty, 429)
	require.Equal(t, []string{"twitter.search_unavailable"}, actions)
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Equal(t, []string{"twitter.search_unavailable", "twitter.search_recovered"}, actions)
}

// TestSearchHealthConcurrentProbesDeduplicate exercises the existing service lock.
func TestSearchHealthConcurrentProbesDeduplicate(t *testing.T) {
	audits := make(chan string, 128)
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, _ map[string]any) {
		audits <- action
	}})
	for _, result := range []twittercontract.ResultState{twittercontract.ResultUpstreamError, twittercontract.ResultRendered} {
		var wg sync.WaitGroup
		for range 64 {
			wg.Go(func() { svc.RecordSearchObservation(result, 200) })
		}
		wg.Wait()
	}
	close(audits)
	var actions []string
	for action := range audits {
		actions = append(actions, action)
	}
	require.Equal(t, []string{"twitter.search_unavailable", "twitter.search_recovered"}, actions)
}

// TestSearchHealthNilEmitterStillTracksTransitions keeps standalone callers safe.
func TestSearchHealthNilEmitterStillTracksTransitions(t *testing.T) {
	svc := NewService(&fakeBrowser{}, ServiceOptions{})
	svc.RecordSearchObservation(twittercontract.ResultLogin, 200)
	require.True(t, svc.searchHealth.unavailable)
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.False(t, svc.searchHealth.unavailable)
}

// TestSearchHealthEmitterRunsUnlocked permits the emitter to inspect service state.
func TestSearchHealthEmitterRunsUnlocked(t *testing.T) {
	var svc *Service
	svc = NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(_ string, _ map[string]any) {
		_, _ = svc.State()
	}})
	done := make(chan struct{})
	go func() {
		svc.RecordSearchObservation(twittercontract.ResultUpstreamError, 503)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("search audit emitter ran while holding service state lock")
	}
}

// TestSearchHealthDeadBrowserCannotRecover ignores late page completions after exit.
func TestSearchHealthDeadBrowserCannotRecover(t *testing.T) {
	var actions []string
	svc := NewService(&fakeBrowser{}, ServiceOptions{AuditEmit: func(action string, _ map[string]any) {
		actions = append(actions, action)
	}})
	svc.RecordSearchObservation(twittercontract.ResultUpstreamError, 404)
	svc.MarkBrowserExited()
	svc.RecordSearchObservation(twittercontract.ResultRendered, 200)
	require.Equal(t, []string{"twitter.search_unavailable", "twitter.browser_failed"}, actions)
	require.True(t, svc.searchHealth.unavailable)
}
