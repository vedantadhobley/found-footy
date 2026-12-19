// Decoder tests reject false-empty searches, malformed identities and unsafe pagination.
package twitterapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// oneTweetPage avoids provider payload fixtures while exercising real JSON
// decoding of the required stable fields and pagination envelope.
func oneTweetPage(tweet, suffix string) string {
	return `{"tweets":[` + tweet + `],"has_next_page":false` + suffix + `}`
}

// validWireTweet is the smallest observed nonvideo tweet shape. Its presence
// must remain visible even though no media metadata is available.
const validWireTweet = `{"id":"1790000000000000001","text":"goal","createdAt":"2026-11-22T20:00:00Z"}`

// TestDecodePagePublicRendition keeps the best native variant and its own
// duration even when a duplicate tweet or another attachment is longer.
func TestDecodePagePublicRendition(t *testing.T) {
	const best = "https://video.twimg.com/ext_tw_video/123/pu/vid/avc1/1920x1080/Hi_2-a.mp4?tag=12"
	const low = "https://video.twimg.com/amplify_video/123/vid/avc1/640x360/Lo.mp4"
	base := strings.TrimSuffix(validWireTweet, "}") + `,"extendedEntities":{"media":[`
	first := base + `{"type":"video","video_info":{"duration_millis":35000,"variants":[
		{"content_type":"video/mp4","url":"` + low + `","bitrate":200000}]}}]}}`
	second := base + `{"type":"video","video_info":{"duration_millis":9130,"variants":[
		{"content_type":"video/mp4","url":"` + best + `","bitrate":3000000},
		{"content_type":"video/mp4","url":"` + low + `","bitrate":200000}]}},
		{"type":"video","video_info":{"duration_millis":60000,"variants":[
		{"content_type":"video/mp4","url":"` + low + `?signature=PRIVATE","bitrate":5000000},
		{"content_type":"video/mp4","url":{},"bitrate":"bad"}]}},
		{"type":"animated_gif","video_info":{"variants":[
		{"content_type":"video/mp4","url":"` + low + `","bitrate":6000000}]}}]}}`
	for _, tweets := range []string{first + "," + second, second + "," + first} {
		page, err := decodePage([]byte(oneTweetPage(tweets, "")), "")
		require.NoError(t, err)
		require.Len(t, page.Tweets, 1)
		require.True(t, page.Tweets[0].HasVideo)
		require.Equal(t, best, page.Tweets[0].MP4)
		require.Equal(t, 9.13, page.Tweets[0].DurationSeconds)
	}
}

// TestDecodePageEmptyAndNonvideoKeepDifferentMeanings permits explicit empty
// pages and retains nonvideo evidence instead of substituting a video subset.
func TestDecodePageEmptyAndNonvideoKeepDifferentMeanings(t *testing.T) {
	page, err := decodePage([]byte(`{"tweets":[],"has_next_page":false}`), "")
	require.NoError(t, err)
	require.Empty(t, page.Tweets)
	require.Zero(t, page.RawReturnedCount)
	page, err = decodePage([]byte(oneTweetPage(validWireTweet, "")), "")
	require.NoError(t, err)
	require.Len(t, page.Tweets, 1)
	require.Equal(t, 1, page.RawReturnedCount)
	require.False(t, page.Tweets[0].HasVideo)
}

// TestDecodePageMalformedAndSemanticFailures prevents every known invalid
// envelope from becoming an apparently successful empty search.
func TestDecodePageMalformedAndSemanticFailures(t *testing.T) {
	for name, body := range map[string]string{
		"invalid_json":       `{"tweets":[`,
		"null_envelope":      `null`,
		"missing_tweets":     `{"has_next_page":false}`,
		"null_tweets":        `{"tweets":null,"has_next_page":false}`,
		"object_tweets":      `{"tweets":{},"has_next_page":false}`,
		"missing_flag":       `{"tweets":[]}`,
		"null_flag":          `{"tweets":[],"has_next_page":null}`,
		"string_flag":        `{"tweets":[],"has_next_page":"false"}`,
		"semantic_status":    `{"tweets":[],"has_next_page":false,"status":"error","message":"PRIVATE_BODY"}`,
		"semantic_success":   `{"tweets":[],"has_next_page":false,"success":false}`,
		"semantic_error":     `{"tweets":[],"has_next_page":false,"error":"PRIVATE_BODY"}`,
		"semantic_errors":    `{"tweets":[],"has_next_page":false,"errors":[{"message":"PRIVATE_BODY"}]}`,
		"trailing_json":      `{"tweets":[],"has_next_page":false}{}`,
		"empty_continuation": `{"tweets":[],"has_next_page":true,"next_cursor":"next"}`,
		"missing_cursor":     strings.Replace(oneTweetPage(validWireTweet, ""), `false`, `true`, 1),
		"empty_cursor":       strings.Replace(oneTweetPage(validWireTweet, `,"next_cursor":""`), `false`, `true`, 1),
		"loop_cursor":        strings.Replace(oneTweetPage(validWireTweet, `,"next_cursor":"current"`), `false`, `true`, 1),
		"space_cursor":       strings.Replace(oneTweetPage(validWireTweet, `,"next_cursor":" next "`), `false`, `true`, 1),
		"control_cursor":     strings.Replace(oneTweetPage(validWireTweet, `,"next_cursor":"next\n"`), `false`, `true`, 1),
		"oversize_cursor":    oneTweetPage(validWireTweet, `,"next_cursor":"`+strings.Repeat("c", maxCursorBytes+1)+`"`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := decodePage([]byte(body), "current")
			require.ErrorIs(t, err, errInvalidPage)
			require.NotContains(t, err.Error(), "PRIVATE_BODY")
		})
	}
}

// TestDecodePageIdentityAndTimestampStrictness rejects numeric-ID corruption,
// truncated identities, absent timestamps and unsupported date approximations.
func TestDecodePageIdentityAndTimestampStrictness(t *testing.T) {
	for name, tweet := range map[string]string{
		"number_id":        strings.Replace(validWireTweet, `"1790000000000000001"`, `1790000000000000001`, 1),
		"short_id":         strings.Replace(validWireTweet, "1790000000000000001", "12345", 1),
		"large_id":         strings.Replace(validWireTweet, "1790000000000000001", strings.Repeat("1", 23), 1),
		"leading_zero":     strings.Replace(validWireTweet, "1790000000000000001", "0790000000000000001", 1),
		"nondigit_id":      strings.Replace(validWireTweet, "1790000000000000001", "179000000000000000x", 1),
		"missing_date":     `{"id":"1790000000000000001","text":"goal"}`,
		"numeric_date":     strings.Replace(validWireTweet, `"2026-11-22T20:00:00Z"`, `1790000000`, 1),
		"invalid_date":     strings.Replace(validWireTweet, "2026-11-22T20:00:00Z", "2026-02-30T20:00:00Z", 1),
		"missing_timezone": strings.Replace(validWireTweet, "2026-11-22T20:00:00Z", "2026-11-22 20:00:00", 1),
		"missing_text":     `{"id":"1790000000000000001","createdAt":"2026-11-22T20:00:00Z"}`,
		"negative_duration": `{"id":"1790000000000000001","text":"goal","createdAt":"2026-11-22T20:00:00Z",
		"extendedEntities":{"media":[{"type":"video","video_info":{"duration_millis":-1}}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := decodePage([]byte(oneTweetPage(tweet, "")), "")
			require.ErrorIs(t, err, errInvalidPage)
		})
	}
}

// TestDecodePageDeduplicatesStableIDs keeps same-page duplication from adding
// another candidate even before the workflow's cross-page ownership check.
func TestDecodePageDeduplicatesStableIDs(t *testing.T) {
	page, err := decodePage([]byte(oneTweetPage(validWireTweet+","+validWireTweet, "")), "")
	require.NoError(t, err)
	require.Len(t, page.Tweets, 1)
}

// TestDecodePageDuplicateIDsMergeNativeMetadata retains later MP4 evidence
// without creating another candidate or losing the first nonempty text.
func TestDecodePageDuplicateIDsMergeNativeMetadata(t *testing.T) {
	first := strings.Replace(validWireTweet, `"text":"goal"`, `"text":""`, 1)
	later := strings.TrimSuffix(validWireTweet, "}") + `,"extendedEntities":{"media":[{"type":"video",
		"video_info":{"duration_millis":12500,"variants":[{"content_type":"video/mp4"}]}}]}}`
	longer := strings.Replace(later, `12500`, `18000`, 1)
	longer = strings.Replace(longer, `"text":"goal"`, `"text":""`, 1)
	page, err := decodePage([]byte(oneTweetPage(first+","+later+","+longer, "")), "")
	require.NoError(t, err)
	require.Len(t, page.Tweets, 1)
	require.Equal(t, 3, page.RawReturnedCount, "merged identities do not erase billable returned items")
	require.True(t, page.Tweets[0].HasVideo)
	require.Equal(t, 18.0, page.Tweets[0].DurationSeconds)
	require.Equal(t, "goal", page.Tweets[0].Text)
}

// TestDecodePageDuplicateIDsRejectConflictingTimestamps refuses inconsistent
// identity evidence instead of choosing a timestamp that could cross the floor.
func TestDecodePageDuplicateIDsRejectConflictingTimestamps(t *testing.T) {
	conflicting := strings.Replace(validWireTweet, "20:00:00Z", "20:00:01Z", 1)
	_, err := decodePage([]byte(oneTweetPage(validWireTweet+","+conflicting, "")), "")
	require.ErrorIs(t, err, errInvalidPage)
}

// TestSearchPageMalformedResultReturnsOnlyTypedFailure checks the public
// method, not just its decoder, for sanitized semantic/JSON failure handling.
func TestSearchPageMalformedResultReturnsOnlyTypedFailure(t *testing.T) {
	client, log := newFixtureClient(t, func(_ *http.Request) (*http.Response, error) {
		return fixtureResponse(200, `{"error":"PRIVATE_PROVIDER_BODY"}`), nil
	})
	_, err := client.SearchPage(context.Background(), "query", "")
	var failure *APIError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, ClassInvalidResponse, failure.Class)
	require.True(t, failure.Retryable)
	require.NotContains(t, err.Error(), "PRIVATE_PROVIDER_BODY")
	require.NotContains(t, log.Snapshot()[0].Msg, "PRIVATE_PROVIDER_BODY")
}
