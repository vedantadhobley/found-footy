// Synthetic SocialData tests protect provider translation without retaining live payloads.
package twitterapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// validSocialDataTweet uses only stable provider fields and invented content.
const validSocialDataTweet = `{"id_str":"1790000000000000001","full_text":"goal","tweet_created_at":"2026-11-22T20:00:00.000000Z"}`

// socialDataPage builds explicit pagination evidence without provider fixtures.
func socialDataPage(tweets, cursor string) string {
	return `{"tweets":[` + tweets + `],"next_cursor":` + cursor + `}`
}

// TestSocialDataRequestUsesExplicitLatest preserves query bytes and opaque
// cursor characters without sending credentials in the URL or another header.
func TestSocialDataRequestUsesExplicitLatest(t *testing.T) {
	const query = "PRIVATE_QUERY & player filter:native_video since_time:123"
	for _, cursor := range []string{"", "PRIVATE_CURSOR/+="} {
		req, err := socialDataRequest(context.Background(), fixtureKey, query, cursor)
		require.NoError(t, err)
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, "https", req.URL.Scheme)
		require.Equal(t, "api.socialdata.tools", req.URL.Host)
		require.Equal(t, "/twitter/search", req.URL.Path)
		require.Empty(t, req.URL.User)
		require.Empty(t, req.URL.Fragment)
		require.Len(t, req.URL.Query(), 3)
		require.Equal(t, query, req.URL.Query().Get("query"))
		require.Equal(t, "Latest", req.URL.Query().Get("type"))
		require.True(t, req.URL.Query().Has("cursor"))
		require.Equal(t, cursor, req.URL.Query().Get("cursor"))
		require.Equal(t, "Bearer "+fixtureKey, req.Header.Get("Authorization"))
		require.Equal(t, "application/json", req.Header.Get("Accept"))
		require.Empty(t, req.Header.Get("X-API-Key"))
		require.NotContains(t, req.URL.String(), fixtureKey)
		require.Nil(t, req.Body)
	}
}

// TestSocialDataRequestInvalidContextIsSanitized prevents request creation
// diagnostics from exposing credentials, queries or opaque cursor state.
func TestSocialDataRequestInvalidContextIsSanitized(t *testing.T) {
	req, err := socialDataRequest(nil, fixtureKey, "PRIVATE_QUERY", "PRIVATE_CURSOR") //nolint:staticcheck // Intentional invalid input verifies sanitized failure.
	require.Nil(t, req)
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassInvalidRequest, failure.Class)
	for _, private := range []string{fixtureKey, "PRIVATE_QUERY", "PRIVATE_CURSOR"} {
		require.NotContains(t, err.Error(), private)
	}
}

// TestDecodeSocialDataPagePagination distinguishes explicit exhaustion from
// a continuation while retaining nonvideo posts and exact creation instants.
func TestDecodeSocialDataPagePagination(t *testing.T) {
	for _, cursor := range []string{`null`, `""`, `"NEXT_CURSOR/+="`} {
		page, err := decodeSocialDataPage([]byte(socialDataPage(validSocialDataTweet, cursor)), "CURRENT_CURSOR")
		require.NoError(t, err)
		require.Len(t, page.Tweets, 1)
		require.Equal(t, 1, page.RawReturnedCount)
		require.Equal(t, "1790000000000000001", page.Tweets[0].ID)
		require.Equal(t, "goal", page.Tweets[0].Text)
		require.Equal(t, time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC), page.Tweets[0].CreatedAt)
		require.False(t, page.Tweets[0].HasVideo)
		if cursor == `"NEXT_CURSOR/+="` {
			require.True(t, page.HasNextPage)
			require.Equal(t, "NEXT_CURSOR/+=", page.NextCursor)
		} else {
			require.False(t, page.HasNextPage)
			require.Empty(t, page.NextCursor)
		}
	}
	for _, cursor := range []string{`null`, `""`} {
		page, err := decodeSocialDataPage([]byte(socialDataPage("", cursor)), "")
		require.NoError(t, err)
		require.Empty(t, page.Tweets)
		require.Zero(t, page.RawReturnedCount)
		require.False(t, page.HasNextPage)
	}
}

// TestDecodeSocialDataPageRootMediaOnly ignores nested or foreign-provider
// video fields while retaining native root media from the observed entities path.
func TestDecodeSocialDataPageRootMediaOnly(t *testing.T) {
	const media = `{"media":[{"type":"video","video_info":{"duration_millis":12500,"variants":[{"content_type":"video/mp4"}]}}]}`
	for _, field := range []string{"quoted_status", "retweeted_status"} {
		tweet := strings.TrimSuffix(validSocialDataTweet, "}") + `,"` + field + `":{"entities":` + media + `}}`
		page, err := decodeSocialDataPage([]byte(socialDataPage(tweet, `null`)), "")
		require.NoError(t, err)
		require.False(t, page.Tweets[0].HasVideo)
	}
	for _, field := range []string{"extended_entities", "extendedEntities"} {
		tweet := strings.TrimSuffix(validSocialDataTweet, "}") + `,"` + field + `":` + media + `}`
		page, err := decodeSocialDataPage([]byte(socialDataPage(tweet, `null`)), "")
		require.NoError(t, err)
		require.False(t, page.Tweets[0].HasVideo)
	}
	tweet := strings.TrimSuffix(validSocialDataTweet, "}") + `,"entities":` + media + `}`
	page, err := decodeSocialDataPage([]byte(socialDataPage(tweet, `null`)), "")
	require.NoError(t, err)
	require.True(t, page.Tweets[0].HasVideo)
	require.Equal(t, 12.5, page.Tweets[0].DurationSeconds)
}

// TestDecodeSocialDataPagePublicRendition keeps the best allowlisted MP4 and
// its own duration while preventing unsafe locators from surviving translation.
func TestDecodeSocialDataPagePublicRendition(t *testing.T) {
	const best = "https://video.twimg.com/ext_tw_video/123/pu/vid/avc1/1920x1080/Best.mp4?tag=12"
	const low = "https://video.twimg.com/amplify_video/123/vid/avc1/640x360/Low.mp4"
	base := strings.TrimSuffix(validSocialDataTweet, "}") + `,"entities":{"media":[`
	first := base + `{"type":"video","video_info":{"duration_millis":35000,"variants":[
		{"content_type":"video/mp4","url":"` + low + `","bitrate":200000}]}}]}}`
	second := base + `{"type":"video","video_info":{"duration_millis":9130,"variants":[
		{"content_type":"video/mp4","url":"` + best + `","bitrate":3000000},
		{"content_type":"video/mp4","url":"` + low + `","bitrate":200000},
		{"content_type":"video/mp4","url":"` + low + `?signature=PRIVATE_SIGNATURE","bitrate":5000000},
		{"content_type":"video/mp4","url":"https://unapproved.invalid/PRIVATE_LOCATOR.mp4","bitrate":6000000},
		{"content_type":"video/mp4","url":{},"bitrate":"bad"},
		{"content_type":"application/x-mpegURL","url":"https://unapproved.invalid/PRIVATE_STREAM"}]}},
		{"type":"animated_gif","video_info":{"duration_millis":60000,"variants":[
		{"content_type":"video/mp4","url":"` + low + `","bitrate":9000000}]}}]}}`
	for _, tweets := range []string{first + "," + second, second + "," + first} {
		page, err := decodeSocialDataPage([]byte(socialDataPage(tweets, `null`)), "")
		require.NoError(t, err)
		require.Len(t, page.Tweets, 1)
		require.Equal(t, 2, page.RawReturnedCount)
		require.True(t, page.Tweets[0].HasVideo)
		require.Equal(t, best, page.Tweets[0].MP4)
		require.Equal(t, 9.13, page.Tweets[0].DurationSeconds)
		encoded, err := json.Marshal(page)
		require.NoError(t, err)
		for _, private := range []string{"PRIVATE_SIGNATURE", "PRIVATE_LOCATOR", "PRIVATE_STREAM"} {
			require.NotContains(t, string(encoded), private)
		}
	}
}

// TestDecodeSocialDataPageMalformedEnvelope rejects semantic failures and
// ambiguous cursor inventory instead of reporting a successful empty search.
func TestDecodeSocialDataPageMalformedEnvelope(t *testing.T) {
	for name, body := range map[string]string{
		"invalid_json":       `{"tweets":[`,
		"null_envelope":      `null`,
		"missing_tweets":     `{"next_cursor":null}`,
		"null_tweets":        `{"tweets":null,"next_cursor":null}`,
		"object_tweets":      `{"tweets":{},"next_cursor":null}`,
		"missing_cursor":     `{"tweets":[]}`,
		"numeric_cursor":     `{"tweets":[],"next_cursor":123}`,
		"boolean_cursor":     `{"tweets":[],"next_cursor":false}`,
		"array_cursor":       `{"tweets":[],"next_cursor":[]}`,
		"object_cursor":      `{"tweets":[],"next_cursor":{}}`,
		"semantic_status":    `{"tweets":[],"next_cursor":null,"status":"error","message":"PRIVATE_BODY"}`,
		"semantic_success":   `{"tweets":[],"next_cursor":null,"success":false}`,
		"semantic_error":     `{"tweets":[],"next_cursor":null,"error":"PRIVATE_BODY"}`,
		"semantic_errors":    `{"tweets":[],"next_cursor":null,"errors":[{"message":"PRIVATE_BODY"}]}`,
		"trailing_json":      `{"tweets":[],"next_cursor":null}{}`,
		"empty_continuation": socialDataPage("", `"next"`),
		"loop_cursor":        socialDataPage(validSocialDataTweet, `"current"`),
		"space_cursor":       socialDataPage(validSocialDataTweet, `" next "`),
		"control_cursor":     socialDataPage(validSocialDataTweet, `"next\n"`),
		"oversize_cursor":    socialDataPage(validSocialDataTweet, `"`+strings.Repeat("c", maxCursorBytes+1)+`"`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := decodeSocialDataPage([]byte(body), "current")
			require.ErrorIs(t, err, errInvalidPage)
			require.NotContains(t, err.Error(), "PRIVATE_BODY")
		})
	}
}

// TestDecodeSocialDataPageStrictIdentityAndTime refuses numeric fallback,
// missing stable fields and malformed native metadata before candidate admission.
func TestDecodeSocialDataPageStrictIdentityAndTime(t *testing.T) {
	for name, tweet := range map[string]string{
		"numeric_id":        strings.Replace(validSocialDataTweet, `"1790000000000000001"`, `1790000000000000001`, 1),
		"numeric_fallback":  `{"id":1790000000000000001,"full_text":"goal","tweet_created_at":"2026-11-22T20:00:00Z"}`,
		"short_id":          strings.Replace(validSocialDataTweet, "1790000000000000001", "12345", 1),
		"leading_zero":      strings.Replace(validSocialDataTweet, "1790000000000000001", "0790000000000000001", 1),
		"missing_date":      `{"id_str":"1790000000000000001","full_text":"goal"}`,
		"numeric_date":      strings.Replace(validSocialDataTweet, `"2026-11-22T20:00:00.000000Z"`, `1790000000`, 1),
		"invalid_date":      strings.Replace(validSocialDataTweet, "2026-11-22T20:00:00.000000Z", "2026-02-30T20:00:00Z", 1),
		"missing_text":      `{"id_str":"1790000000000000001","text":"fallback","tweet_created_at":"2026-11-22T20:00:00Z"}`,
		"null_text":         strings.Replace(validSocialDataTweet, `"full_text":"goal"`, `"full_text":null`, 1),
		"invalid_entities":  strings.TrimSuffix(validSocialDataTweet, "}") + `,"entities":[]}`,
		"negative_duration": strings.TrimSuffix(validSocialDataTweet, "}") + `,"entities":{"media":[{"type":"video","video_info":{"duration_millis":-1}}]}}`,
		"conflicting_dates": validSocialDataTweet + "," + strings.Replace(validSocialDataTweet, "20:00:00.000000Z", "20:00:01.000000Z", 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := decodeSocialDataPage([]byte(socialDataPage(tweet, `null`)), "")
			require.ErrorIs(t, err, errInvalidPage)
		})
	}
}
