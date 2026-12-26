// Twitter search can supply a public rendition without a second metadata request.
package discovery

import (
	"regexp"
	"strconv"
)

// Match the complete wire value, not just the hostname. Never persist a
// signature, arbitrary query, encoded path, userinfo or off-origin target.
var twitterMP4Pattern = regexp.MustCompile(`^https://video[.]twimg[.]com/(?:amplify_video/[1-9][0-9]{0,21}/vid|ext_tw_video/[1-9][0-9]{0,21}/pu/vid)/avc1/([1-9][0-9]{0,4})x([1-9][0-9]{0,4})/[A-Za-z0-9_-]{1,128}[.]mp4(?:[?]tag=[0-9]{1,8})?$`)

// A direct candidate may retain a browser's original author permalink or
// the API's /i/ spelling. Paid page receipts still require /i/ specifically.
var twitterPermalink = regexp.MustCompile(`^https://x[.]com/[A-Za-z0-9_]{1,15}/status/([1-9][0-9]{17,21})$`)

// TwitterRendition validates both durable URLs without rewriting the candidate
// identity. It does not infer ownership from the unrelated CDN asset ID.
func TwitterRendition(tweet, media string) (id string, width, height int, ok bool) {
	width, height, ok = TwitterMP4Dimensions(media)
	if !ok {
		return "", 0, 0, false
	}
	match := twitterPermalink.FindStringSubmatch(tweet)
	if match == nil {
		return "", 0, 0, false
	}
	return match[1], width, height, true
}

// BrowserVideoPage never forwards a browser-local or signed player URL.
// Unsupported players retain only a tweet permalink, not a download URL.
func BrowserVideoPage(tweet, media string) string {
	if _, _, _, ok := TwitterRendition(tweet, media); ok {
		return media
	}
	return TwitterTweetURL(TwitterTweetID(tweet))
}

// TwitterMP4Dimensions validates public MP4s and reads rendition hints only.
// The downloaded file must still pass the ordinary probe and content gates.
func TwitterMP4Dimensions(raw string) (width, height int, ok bool) {
	match := twitterMP4Pattern.FindStringSubmatch(raw)
	if match == nil {
		return 0, 0, false
	}
	width, _ = strconv.Atoi(match[1])
	height, _ = strconv.Atoi(match[2])
	return width, height, true
}

// ValidTwitterAPIItem checks both the immutable tweet identity and the
// historical video URL slot, which used to repeat that identity.
func (e CandidateEvidence) ValidTwitterAPIItem() bool {
	id := TwitterTweetID(e.TweetURL)
	if e.Reference != nil || id == "" || e.TweetURL != TwitterTweetURL(id) {
		return false
	}
	if e.VideoPageURL == e.TweetURL {
		return true
	}
	_, _, ok := TwitterMP4Dimensions(e.VideoPageURL)
	return ok
}
