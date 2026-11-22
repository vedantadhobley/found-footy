// Native incident metadata is a resolver gate, never a replacement for normal media validation.
package video

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// TestESPNWrongPlayCannotReachDownload rejects Valiente's 53rd-minute footage
// when the target is his distinct 55th-minute incident, regardless of names.
func TestESPNWrongPlayCannotReachDownload(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		resolveErr   error
	}{
		{"native_resolver", "espn_wrong_play", &espn.MediaError{Reason: espn.MediaFailureWrongPlay}},
		{"defensive_activity_check", "invalid_media_reference", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeESPNMedia{clip: espn.MediaClip{ID: "123", MatchID: "401884736", PlayIDs: []football.PlayID{"55509650"}}, resolveErr: tc.resolveErr, body: []byte("must-not-download")}
			probe, storage := &sourceProbe{}, &fakeS3{}
			acts := newActs(t, nil, &fakeFFmpeg{}, storage)
			acts.ESPN, acts.FFmpeg = client, probe
			in := espnInput()
			in.Reference.PlayID = "55509729"
			out, err := acts.DownloadAndStage(context.Background(), in)
			require.NoError(t, err)
			require.Equal(t, OutcomeRejected, out.Outcome)
			require.Equal(t, tc.reason, out.RejectReason)
			require.Equal(t, football.PlayID("55509729"), client.play)
			require.Zero(t, client.downloadCalls)
			require.Empty(t, probe.paths)
			require.Empty(t, storage.uploaded)
			require.Empty(t, out.StagingKey)
		})
	}
}

// TestESPNUnboundMetadataCannotReachBytes never reinterprets an unbound clip as
// the goal just because its headline or apparent clock looks plausible.
func TestESPNUnboundMetadataCannotReachBytes(t *testing.T) {
	client := &fakeESPNMedia{resolveErr: &espn.MediaError{Reason: espn.MediaFailureUnboundPlay}}
	acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
	acts.ESPN = client
	out, err := acts.DownloadAndStage(context.Background(), espnInput())
	require.NoError(t, err)
	require.Equal(t, OutcomeRejected, out.Outcome)
	require.Equal(t, "espn_unbound_play", out.RejectReason)
	require.Zero(t, client.downloadCalls)
}

// TestESPNPremiumPolicyIsTerminal never retries an explicit subscription gate.
func TestESPNPremiumPolicyIsTerminal(t *testing.T) {
	client := &fakeESPNMedia{resolveErr: &espn.MediaError{Reason: espn.MediaFailurePolicy, Eligibility: espn.MediaPremiumRestricted}}
	acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
	acts.ESPN = client
	out, err := acts.DownloadAndStage(context.Background(), espnInput())
	require.NoError(t, err)
	require.Equal(t, OutcomeRejected, out.Outcome)
	require.Equal(t, "espn_premium_restricted", out.RejectReason)
	require.Zero(t, client.downloadCalls)
}
