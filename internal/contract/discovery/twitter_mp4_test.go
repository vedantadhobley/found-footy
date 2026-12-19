// The allowlist protects both persisted receipts and download activity inputs.
package discovery

import (
	"strings"
	"testing"
)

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
