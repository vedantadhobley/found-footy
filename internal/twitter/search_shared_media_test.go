// Guarded attachment scans use synthetic responses, never a live account.
package twitter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

const (
	sharedSource = "1790000000000000013"
	sharedMedia  = "1790000000000000014"
	sharedFields = `"source_status_id_str":"` + sharedSource + `","id_str":"` + sharedMedia + `",`
)

// attributedBrowser replaces only the media's owner, never the enclosing tweet.
func attributedBrowser(fields string) *attachmentBrowser {
	r := newAttachmentResponse()
	r.payload = strings.Replace(r.payload, `"source_status_id_str":"`+attachmentID+`",`, fields, 1)
	return newAttachmentBrowser(r)
}

// attributedSearch also validates the privacy boundary and the worker contract.
func attributedSearch(t *testing.T, b *attachmentBrowser, recheck bool) SearchResponse {
	t.Helper()
	s := guardedService(t, syntheticPermit(t), b, true)
	req := SearchRequest{Query: "fixture", AllowSharedMedia: true, Window: &twittercontract.SearchWindow{EarliestTweetAt: time.Unix(1, 0)}}
	if recheck {
		req.ExcludeURLs, req.RecheckURLs = []string{mediaTweet}, []string{mediaTweet}
	}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	s.handleSearch(w, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(raw)))
	require.Equal(t, http.StatusOK, w.Code)
	require.NotContains(t, w.Body.String(), "private")
	var result SearchResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	for _, v := range result.Videos {
		require.NotNil(t, v.Media)
		require.Equal(t, mediaTweet, v.TweetURL)
		evidence := discovery.CandidateEvidence{TweetURL: v.TweetURL, VideoPageURL: v.VideoPageURL, BrowserMedia: v.Media}
		require.NoError(t, evidence.ValidateBrowserMedia())
	}
	return result
}

// TestSharedMediaProof requires an exact decimal identity, even when two
// different IDs round to the same float. No path in the MP4 supplies an ID.
func TestSharedMediaProof(t *testing.T) {
	for _, tc := range []struct{ name, fields, decision, source, media string }{
		{"strings", sharedFields, "shared", sharedSource, sharedMedia},
		{"numbers", `"source_status_id":` + sharedSource + `,"id":` + sharedMedia + `,`, "shared", sharedSource, sharedMedia},
		{"both", sharedFields + `"source_status_id":` + sharedSource + `,"id":` + sharedMedia + `,`, "shared", sharedSource, sharedMedia},
		{"source conflict", sharedFields + `"source_status_id":1790000000000000012,`, "conflicting_attribution", "", ""},
		{"media conflict", sharedFields + `"id":1790000000000000015,`, "conflicting_attribution", "", ""},
		{"empty source", `"source_status_id_str":"",`, "invalid_attribution", "", ""},
		{"null source", `"source_status_id":null,`, "invalid_attribution", "", ""},
		{"bad media", `"id_str":"private",`, "invalid_attribution", "", ""},
		{"float", `"source_status_id":1.79e18,`, "invalid_attribution", "", ""},
		{"missing media", `"source_status_id_str":"` + sharedSource + `",`, "missing_media_id", sharedSource, ""},
		{"original", `"source_status_id_str":"` + attachmentID + `",`, "matched", attachmentID, ""},
		{"no source", `"id_str":"` + sharedMedia + `",`, "matched", "", sharedMedia},
		{"no IDs", "", "matched", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := attributedSearch(t, attributedBrowser(tc.fields), false)
			require.Len(t, out.Videos, 1)
			v := out.Videos[0]
			require.Equal(t, tc.source, v.Media.SourceStatusID)
			require.Equal(t, tc.media, v.Media.MediaID)
			require.Equal(t, tc.decision, v.Media.Decision)
			require.Equal(t, map[string]int{tc.decision: 1}, out.Media.Outcomes)
			if tc.decision != "matched" && tc.decision != "shared" {
				require.Equal(t, mediaPage, v.VideoPageURL)
				require.Empty(t, v.Media.Variants)
				return
			}
			require.Equal(t, mediaMP4, v.VideoPageURL)
			require.Equal(t, 12.5, v.DurationSeconds)
			require.Equal(t, []discovery.BrowserVariant{
				{Width: 1280, Height: 720, Bitrate: 50},
				{Width: 1280, Height: 720, Bitrate: 200},
			}, v.Media.Variants)
		})
	}
}

// TestSharedMediaRecheck proves a later scan can resolve an existing post
// only after opt-in; it never returns another unresolved copy.
func TestSharedMediaRecheck(t *testing.T) {
	legacy, n := attributedBrowser(sharedFields).search(t)
	require.Zero(t, n)
	require.Nil(t, legacy.Videos[0].Media)
	require.Equal(t, 1, legacy.Media.Outcomes["foreign_owner"])
	out := attributedSearch(t, attributedBrowser(sharedFields), true)
	require.Len(t, out.Videos, 1)
	require.Equal(t, "shared", out.Videos[0].Media.Decision)
	require.Equal(t, 1, out.Media.Rechecked)
	require.Equal(t, 1, out.Media.Resolved)

	b := attributedBrowser(sharedFields)
	b.responses[0].payload = strings.ReplaceAll(b.responses[0].payload, mediaMP4, mediaMP4+"&signature=private")
	out = attributedSearch(t, b, true)
	require.Empty(t, out.Videos)
	require.Equal(t, 1, out.Media.Outcomes["unsupported_url"])
	require.Zero(t, out.Media.Resolved)
}

// TestSharedMediaInvalidation ensures provisional attribution cannot escape a
// failed page set or a late source stop.
func TestSharedMediaInvalidation(t *testing.T) {
	for _, want := range []string{"duplicate", "decode_error", "interrupted", "quote", "repost", "multiple_media", "placeholder"} {
		t.Run(want, func(t *testing.T) {
			b := attributedBrowser(sharedFields)
			r := b.responses[0]
			switch want {
			case "duplicate":
				b.responses = append(b.responses, newAttachmentResponse())
			case "decode_error":
				bad := newAttachmentResponse()
				bad.payload = "private"
				b.responses = append(b.responses, bad)
			case "interrupted":
				r.onRead = func() { b.page.respond(429) }
			case "quote":
				r.payload = strings.Replace(r.payload, `"legacy"`, `"quoted_status_result":{},"legacy"`, 1)
			case "repost":
				r.payload = strings.Replace(r.payload, `"extended_entities"`, `"retweeted_status_result":{},"extended_entities"`, 1)
			case "multiple_media":
				r.payload = strings.Replace(r.payload, `"media":[`, `"media":[{},`, 1)
			case "placeholder":
				for i := range b.page.Batches[0].Tweets {
					b.page.Batches[0].Tweets[i].AttachmentKind = "no_video"
				}
			}
			out := attributedSearch(t, b, false)
			require.Len(t, out.Videos, 1)
			require.Equal(t, mediaPage, out.Videos[0].VideoPageURL)
			require.Equal(t, &discovery.BrowserMedia{Decision: want}, out.Videos[0].Media)
		})
	}
}

// TestSharedVariantBound keeps the best file even after filling the evidence budget.
func TestSharedVariantBound(t *testing.T) {
	b := attributedBrowser(sharedFields)
	r := b.responses[0]
	variant := fmt.Sprintf(`{"content_type":"video/mp4","bitrate":1,"url":"%s3"},`, mediaMP4)
	r.payload = strings.Replace(r.payload, `"variants":[`, `"variants":[`+strings.Repeat(variant, discovery.MaxBrowserVariants), 1)
	out := attributedSearch(t, b, false)
	require.Len(t, out.Videos, 1)
	v := out.Videos[0]
	require.Equal(t, mediaMP4, v.VideoPageURL)
	require.Len(t, v.Media.Variants, discovery.MaxBrowserVariants)
	require.Equal(t, int64(200), v.Media.Variants[discovery.MaxBrowserVariants-1].Bitrate)
}
