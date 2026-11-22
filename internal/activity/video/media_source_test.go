// Source-aware download regressions preserve legacy histories and one common media pipeline.
package video

import (
	"context"
	"crypto/md5" //nolint:gosec // Mirrors the existing non-security storage fingerprint.
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/infra/syndication"
)

// fakeESPNMedia records stable identity resolution and supplies no external URLs.
type fakeESPNMedia struct {
	clip          espn.MediaClip
	resolveErr    error
	downloadErr   error
	body          []byte
	resolveCalls  int
	downloadCalls int
	match         football.MatchID
	id            string
	play          football.PlayID
}

// ResolveMedia records the pinned identity, observing cancellation before resolution.
func (f *fakeESPNMedia) ResolveMedia(ctx context.Context, match football.MatchID, id string, play football.PlayID) (espn.MediaClip, error) {
	f.resolveCalls++
	f.match, f.id = match, id
	f.play = play
	if err := ctx.Err(); err != nil {
		return espn.MediaClip{}, err
	}
	return f.clip, f.resolveErr
}

// DownloadMedia writes only fake bytes and records whether policy allowed delivery.
func (f *fakeESPNMedia) DownloadMedia(ctx context.Context, _ espn.MediaClip, w io.Writer) (int64, error) {
	f.downloadCalls++
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if f.downloadErr != nil {
		return 0, f.downloadErr
	}
	n, err := w.Write(f.body)
	return int64(n), err
}

// sourceProbe records isolated scratch paths without invoking a real media binary.
type sourceProbe struct {
	fakeFFmpeg
	paths []string
}

// ProbeMetadata records the path before returning definitive synthetic probe metadata.
func (p *sourceProbe) ProbeMetadata(ctx context.Context, path string) (*ffmpeg.VideoMetadata, error) {
	p.paths = append(p.paths, path)
	return p.fakeFFmpeg.ProbeMetadata(ctx, path)
}

// espnInput produces the canonical public page plus a durable native source reference.
func espnInput() DownloadAndStageInput {
	in := input()
	in.TweetURL = discoverycontract.ESPNPageURL("123")
	in.Reference = &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: "123", MatchID: "401884736", PlayID: "55509650"}
	return in
}

// TestESPNDownloadUsesCommonPipeline verifies source-prefixes, measured stats and exact bytes.
func TestESPNDownloadUsesCommonPipeline(t *testing.T) {
	body := []byte("synthetic-espn-mp4")
	// Deliberately inaccurate source duration cannot reject the probed clip.
	client := &fakeESPNMedia{clip: espn.MediaClip{ID: "123", MatchID: "401884736", PlayIDs: []football.PlayID{"55509650"}, DurationSeconds: 900}, body: body}
	probe := &sourceProbe{fakeFFmpeg: fakeFFmpeg{md: &ffmpeg.VideoMetadata{Width: 1280, Height: 720, DurationSecs: 11.5, Bitrate: 2_000_000, FrameRate: 25}}}
	storage := &fakeS3{}
	acts := newActs(t, nil, &fakeFFmpeg{}, storage)
	acts.ESPN, acts.FFmpeg = client, probe
	in := espnInput()
	for range 2 {
		out, err := acts.DownloadAndStage(context.Background(), in)
		require.NoError(t, err)
		require.Equal(t, OutcomePassed, out.Outcome)
		require.Equal(t, fmt.Sprintf("%x", md5.Sum(body)), out.MD5)
		require.Equal(t, int64(len(body)), out.SizeBytes)
		require.Equal(t, 1280, out.Width)
		require.Equal(t, 720, out.Height)
		require.Equal(t, 25.0, out.FrameRate)
		require.True(t, strings.HasSuffix(out.StagingKey, "/espn-123.mp4"))
		require.Equal(t, body, storage.uploaded[out.StagingKey])
	}
	require.Equal(t, football.MatchID("401884736"), client.match)
	require.Equal(t, "123", client.id)
	require.Equal(t, football.PlayID("55509650"), client.play)
	require.Equal(t, 2, client.resolveCalls)
	require.Equal(t, 2, client.downloadCalls)
	require.Len(t, probe.paths, 2)
	require.NotEqual(t, probe.paths[0], probe.paths[1], "ESPN activity attempts must not share source.mp4")
}

// TestESPNReferenceValidationOccursBeforeResolution rejects forged locators and sources.
func TestESPNReferenceValidationOccursBeforeResolution(t *testing.T) {
	for _, mutate := range []func(*DownloadAndStageInput){
		func(in *DownloadAndStageInput) {
			in.TweetURL = "https://espnmedia-cdn.akamaized.net/espn/media/forged.mp4?secret=private"
		},
		func(in *DownloadAndStageInput) { in.TweetURL += "?signature=private" },
		func(in *DownloadAndStageInput) { in.Reference.MatchID = "../private" },
		func(in *DownloadAndStageInput) { in.Reference.ID = "124" },
		func(in *DownloadAndStageInput) { in.Reference.Source = "unreviewed" },
	} {
		client := &fakeESPNMedia{}
		acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
		acts.ESPN = client
		in := espnInput()
		mutate(&in)
		out, err := acts.DownloadAndStage(context.Background(), in)
		require.NoError(t, err)
		require.Equal(t, OutcomeRejected, out.Outcome)
		require.Equal(t, "invalid_media_reference", out.RejectReason)
		require.Zero(t, client.resolveCalls)
		require.Zero(t, client.downloadCalls)
	}
}

// TestESPNPolicyOutcomesNeverDownload preserves typed definitive reject reasons.
func TestESPNPolicyOutcomesNeverDownload(t *testing.T) {
	for _, eligibility := range []espn.MediaEligibility{espn.MediaUnknownContext, espn.MediaRegionRestricted, espn.MediaDeviceRestricted, espn.MediaEmbargoed, espn.MediaExpired, espn.MediaUnsupportedRestriction, espn.MediaNoDelivery} {
		t.Run(string(eligibility), func(t *testing.T) {
			client := &fakeESPNMedia{resolveErr: &espn.MediaError{Reason: espn.MediaFailurePolicy, Eligibility: eligibility}}
			acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
			acts.ESPN = client
			out, err := acts.DownloadAndStage(context.Background(), espnInput())
			require.NoError(t, err)
			require.Equal(t, OutcomeRejected, out.Outcome)
			require.Equal(t, "espn_"+string(eligibility), out.RejectReason)
			require.Zero(t, client.downloadCalls)
		})
	}
}

// TestESPNTransientErrorsStaySafeAndRetryable excludes signed locators from Temporal causes.
func TestESPNTransientErrorsStaySafeAndRetryable(t *testing.T) {
	for _, failure := range []error{
		fmt.Errorf("https://private.invalid/?signature=private: %w", &espn.MediaError{Reason: espn.MediaFailureForbidden, HTTPStatus: 403}),
		&url.Error{Op: "Get", URL: "https://private.invalid/?signature=private", Err: errors.New("private-token")},
	} {
		client := &fakeESPNMedia{clip: espn.MediaClip{ID: "123", MatchID: "401884736", PlayIDs: []football.PlayID{"55509650"}}, downloadErr: failure}
		acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
		acts.ESPN = client
		_, err := acts.DownloadAndStage(context.Background(), espnInput())
		require.Error(t, err)
		require.NotContains(t, fmt.Sprintf("%+v", err), "private")
		var media *espn.MediaError
		require.ErrorAs(t, err, &media)
		require.NotContains(t, media.Error(), "signature")
		want := DownloadFailureTransport
		if media.Reason == espn.MediaFailureForbidden {
			want = DownloadFailureForbidden
		}
		requireDownloadFailure(t, err, DownloadFailureCDNDownload, want)
	}
}

// TestESPNCancellationIsPreserved returns cancellation without downloading candidate bytes.
func TestESPNCancellationIsPreserved(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &fakeESPNMedia{}
	acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
	acts.ESPN = client
	_, err := acts.DownloadAndStage(ctx, espnInput())
	require.ErrorIs(t, err, context.Canceled)
	requireDownloadFailure(t, err, DownloadFailureResolve, DownloadFailureTransport)
	require.Zero(t, client.downloadCalls)
}

// TestESPNResolvedIdentityCannotSwitchMatch refuses a resolver returning another fixture's clip.
func TestESPNResolvedIdentityCannotSwitchMatch(t *testing.T) {
	client := &fakeESPNMedia{clip: espn.MediaClip{ID: "123", MatchID: "401884737"}}
	acts := newActs(t, nil, &fakeFFmpeg{}, &fakeS3{})
	acts.ESPN = client
	out, err := acts.DownloadAndStage(context.Background(), espnInput())
	require.NoError(t, err)
	require.Equal(t, "invalid_media_reference", out.RejectReason)
	require.Zero(t, client.downloadCalls)
}

// TestNilReferenceRemainsTwitterAndOmitsNewPayloadField pins old Temporal serialization/dispatch.
func TestNilReferenceRemainsTwitterAndOmitsNewPayloadField(t *testing.T) {
	in := input()
	encoded, err := json.Marshal(in)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "Reference")
	in.TweetURL = discoverycontract.ESPNPageURL("123")
	client := &fakeESPNMedia{}
	acts := newActs(t, &fakeSynd{rvErr: syndication.ErrMalformedTweetURL}, &fakeFFmpeg{}, &fakeS3{})
	acts.ESPN = client
	out, err := acts.DownloadAndStage(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, "malformed_url", out.RejectReason)
	require.Zero(t, client.resolveCalls)
}

// TestExplicitTwitterKeepsSourcePrefixedStorage verifies adapter selection without source inference.
func TestExplicitTwitterKeepsSourcePrefixedStorage(t *testing.T) {
	in := input()
	in.TweetURL = "https://x.com/example/status/123"
	in.Reference = &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceTwitter, ID: "123"}
	synd := &fakeSynd{rv: &syndication.ResolvedVideo{TweetID: "123", VariantURL: "https://video.twimg.com/example.mp4"}}
	acts := newActs(t, synd, &fakeFFmpeg{}, &fakeS3{})
	resolved, err := acts.resolveCandidate(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, "twitter-123", resolved.storageID)
	in.Reference.ID = "124"
	in.TweetURL = "https://x.com/example/status/124"
	_, err = acts.resolveCandidate(context.Background(), in)
	require.ErrorIs(t, err, errInvalidMediaReference)
}
