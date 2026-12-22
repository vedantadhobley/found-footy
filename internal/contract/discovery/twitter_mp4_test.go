// The allowlist protects both persisted receipts and download activity inputs.
package discovery

import (
	"strings"
	"testing"
)

// TestBrowserVideoPagePreservesIdentity separates the browser's permitted
// author permalink from the stricter canonical paid receipt identity.
func TestBrowserVideoPagePreservesIdentity(t *testing.T) {
	const id = "1790000000000000001"
	const tweet = "https://x.com/Reporter_1/status/" + id
	const file = "https://video.twimg.com/ext_tw_video/123/pu/vid/avc1/1920x1080/clip.mp4"
	if got, w, h, ok := TwitterRendition(tweet, file); !ok || got != id || w != 1920 || h != 1080 {
		t.Fatalf("unexpected rendition: %s %dx%d %v", got, w, h, ok)
	}
	e := CandidateEvidence{TweetURL: tweet, VideoPageURL: file}
	if e.ValidTwitterAPIItem() {
		t.Fatal("author URL incorrectly admitted to a paid receipt")
	}
	e.TweetURL = TwitterTweetURL(id)
	if !e.ValidTwitterAPIItem() || BrowserVideoPage(tweet, file+"?token=private") != e.TweetURL {
		t.Fatal("canonical paid URL or browser metadata fallback changed")
	}
	for _, bad := range []string{
		"http://x.com/u/status/" + id, "https://x.com.evil/u/status/" + id,
		"https://x.com/a%2fb/status/" + id, "https://x.com/u/status/1",
		tweet + "/video/1", tweet + "#fragment", tweet + "?tag=12",
	} {
		if _, _, _, ok := TwitterRendition(bad, file); ok {
			t.Fatalf("direct rendition accepted for invalid permalink %q", bad)
		}
	}
}

// TestTwitterMP4Boundary rejects untrusted targets rather than rewriting them.
func TestTwitterMP4Boundary(t *testing.T) {
	const raw = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/Test.mp4"
	if w, h, ok := TwitterMP4Dimensions(raw); !ok || w != 1280 || h != 720 {
		t.Fatalf("unexpected dimensions %dx%d, valid=%v", w, h, ok)
	}
	for _, bad := range []string{
		raw + "?tag=1&token=private", raw + "#foo", raw + "?tag=a", raw + "/..",
		strings.Replace(raw, "https:", "http:", 1),
		strings.Replace(raw, "com/", "com.example/", 1),
		strings.Replace(raw, "com/", "com@localhost/", 1),
		strings.Replace(raw, "Test", "%2e%2e%2fTest", 1),
		strings.Replace(raw, "1280", "0", 1),
	} {
		item := CandidateEvidence{TweetURL: TwitterTweetURL("1790000000000000001"), VideoPageURL: bad}
		if item.ValidTwitterAPIItem() {
			t.Fatal("unsafe video URL accepted")
		}
	}
}
