// Opt-in, network-free Firefox checks exercise the actual browser extraction JavaScript.
package twitter

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSearchDOMExtraction runs in the browser image with no network or credentials.
// Set TWITTER_DOM_TEST=1 explicitly; ordinary Go test containers have no Firefox.
func TestSearchDOMExtraction(t *testing.T) {
	if os.Getenv("TWITTER_DOM_TEST") != "1" {
		t.Skip("requires isolated Firefox image and TWITTER_DOM_TEST=1")
	}
	browser, err := NewBrowser(NewBrowserOptions{ProfileDir: t.TempDir(), Headless: true,
		FirefoxUserPrefs: map[string]any{"browser.cache.disk.enable": false, "browser.cache.memory.capacity": 51200, "image.mem.surface_cache.max_size_kb": 102400, "media.cache_size": 32768, "media.autoplay.default": 5}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, browser.Close()) })
	page, err := browser.ctx.NewPage()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, page.Close()) })

	// The metadata values are JavaScript values, not JSON approximations of
	// Infinity/NaN. No video src is set, so fixtures cannot fetch any media.
	_, err = page.Evaluate(`() => {
		const cases = [
			[12.5, null, "0:20"],
			[Infinity, null, "0:17"],
			[Infinity, "8.5", "0:17"],
			[Infinity, null, null],
			[NaN, null, "0:12"],
			[-1, null, "0:14"],
			[undefined, null, null],
			[0, null, "0:00"],
			[Infinity, null, "9".repeat(400) + ":59"],
			[-Infinity, "Infinity", "0:18"]
		];
		for (const [i, [duration, attr, overlay]] of cases.entries()) {
			const article = document.createElement("article");
			article.dataset.testid = "tweet";
			const link = document.createElement("a");
			link.href = "https://x.com/example/status/12345678901234567" + String(i).padStart(2,"0");
			article.append(link);
			const video = document.createElement("video");
			Object.defineProperty(video,"duration",{value:duration});
			if (attr !== null) video.setAttribute("duration",attr);
			if (overlay !== null) {
				const label = document.createElement("span");
				label.dataset.testid = "videoPlayerDuration";
				label.textContent = overlay;
				video.append(label);
			}
			article.append(video);
			document.body.append(article);
		}
	}`)
	require.NoError(t, err)
	raw, err := page.Evaluate(extractTweetsJS)
	require.NoError(t, err)
	// Assert the JavaScript itself is safe before the defensive Go sanitizer.
	_, err = json.Marshal(raw)
	require.NoError(t, err)
	tweets, err := decodeExtractResult(raw)
	require.NoError(t, err)
	want := []float64{12.5, 17, 8.5, 0, 12, 14, 0, 0, 0, 18}
	require.Len(t, tweets, len(want))
	for i, duration := range want {
		require.True(t, tweets[i].HasVideo)
		require.Equal(t, duration, tweets[i].DurationSeconds, "fixture %d", i)
	}

	require.NoError(t, page.SetContent(`<article data-testid="tweet"><a href="https://x.com/example/status/1234567890123456789"></a></article>`))
	raw, err = page.Evaluate(extractTweetsJS)
	require.NoError(t, err)
	tweets, err = decodeExtractResult(raw)
	require.NoError(t, err)
	require.Len(t, tweets, 1)
	require.False(t, tweets[0].HasVideo)
	_, err = page.Evaluate(`() => document.querySelector("article").append(document.createElement("video"))`)
	require.NoError(t, err)
	raw, err = page.Evaluate(extractTweetsJS)
	require.NoError(t, err)
	tweets, err = decodeExtractResult(raw)
	require.NoError(t, err)
	require.True(t, tweets[0].HasVideo)
	require.Zero(t, tweets[0].DurationSeconds)
	require.True(t, strings.HasSuffix(tweets[0].TweetURL, "1234567890123456789"))
}
