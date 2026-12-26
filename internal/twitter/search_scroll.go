// Twitter search-feed scrolling and browser-side extraction script.
package twitter

import (
	"context"
	"fmt"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

type searchStats struct {
	tweetsParsed   int
	videoTweets    int
	media          []mediaObservation // indexed by returned video, not viewport
	attachmentMP4s int
	diagnostics    *twittercontract.MediaDiagnostics
}

// scrollAndExtract preserves the rendered prefix but stops paginating after an observed failure.
func (s *Service) scrollAndExtract(
	ctx context.Context,
	page playwright.Page,
	excludeIDs map[string]struct{},
	recheckURLs map[string]struct{},
	maxAgeMinutes int,
	window *twittercontract.SearchWindow,
	upstreamFailed func() bool,
) (videos []VideoRef, stopReason string, scrolls int, stats searchStats, err error) {
	processed := make(map[string]struct{}) // tweet IDs seen in this scroll session
	// A player can hydrate after the first viewport. Upgrade only the same
	// pending result, never a previously emitted candidate or its identity.
	waiting := make(map[string]int)
	consecutiveSeen := 0

	for scrollCount := 0; scrollCount < s.maxScrolls; scrollCount++ {
		if err := ctx.Err(); err != nil {
			return videos, stopReason, scrollCount, stats, err
		}
		// Always collect the initial rendered batch, even if its timeline has
		// already failed. Later iterations must not keep paginating a failed scan.
		if scrollCount > 0 && upstreamFailed != nil && upstreamFailed() {
			return videos, stopUpstreamError, scrollCount, stats, nil
		}

		raw, extractErr := page.Evaluate(extractTweetsJS)
		if extractErr != nil {
			return videos, stopReason, scrollCount, stats, fmt.Errorf("evaluate: %w", extractErr)
		}
		tweets, parseErr := decodeExtractResult(raw)
		if parseErr != nil {
			return videos, stopReason, scrollCount, stats, fmt.Errorf("decode extract: %w", parseErr)
		}

		for _, t := range tweets {
			tid := extractTweetIDFromURL(t.TweetURL)
			if tid == "" || tid == "unknown" {
				continue
			}
			if _, dup := processed[tid]; dup {
				if idx, ok := waiting[tid]; ok && !t.IsPromoted && videos[idx].TweetURL == t.TweetURL {
					_, _, _, valid := discovery.TwitterRendition(t.TweetURL, t.VideoSrc)
					if t.HasVideo || valid {
						stats.media[idx].observe(t.mediaObservation(valid))
					}
					if valid {
						videos[idx].VideoPageURL = t.VideoSrc
						videos[idx].DurationSeconds = t.DurationSeconds
						delete(waiting, tid)
					}
				}
				continue
			}
			processed[tid] = struct{}{}
			stats.tweetsParsed++
			if t.HasVideo {
				stats.videoTweets++
			}

			// Promoted entries are inserted independently of chronological order.
			// Ignore them before the age stop so one stale ad cannot hide newer
			// organic results below it.
			if t.IsPromoted {
				continue
			}

			// Fixed event boundaries never advance with extraction/retry time.
			// Missing timestamps still cannot prove that the floor was reached.
			if shouldStopAtTime(t, maxAgeMinutes, window) {
				return videos, stopAge, scrollCount, stats, nil
			}

			// Filters (silent skips — not stop conditions).
			if !t.HasVideo {
				continue
			}
			if isTruncatedSnowflake(tid) {
				continue
			}

			// Three known video IDs save work only when prior scan evidence
			// permits it. Legacy relative-window callers retain their old rule.
			_, excluded := excludeIDs[tid]
			stopSeen := false
			if excluded {
				consecutiveSeen++
				stopSeen = consecutiveSeen >= s.consecutiveSeenStop && (window == nil || window.AllowSeenStop)
				if _, recheck := recheckURLs[t.TweetURL]; !recheck {
					if stopSeen {
						return videos, stopConsecutiveSeen, scrollCount, stats, nil
					}
					continue
				}
			} else {
				consecutiveSeen = 0
			}

			videoPage := discovery.BrowserVideoPage(t.TweetURL, t.VideoSrc)
			direct := videoPage == t.VideoSrc && t.VideoSrc != ""
			media := t.mediaObservation(direct)
			media.recheck = excluded
			stats.media = append(stats.media, media)
			if !direct {
				waiting[tid] = len(videos)
			}
			videos = append(videos, VideoRef{
				TweetURL:        t.TweetURL,
				TweetText:       truncate(t.Text, 200),
				VideoPageURL:    videoPage,
				DurationSeconds: t.DurationSeconds,
				Username:        extractUsernameFromURL(t.TweetURL),
				AgeMinutes:      t.AgeMinutes,
			})
			if stopSeen {
				return videos, stopConsecutiveSeen, scrollCount, stats, nil
			}
		}

		if upstreamFailed != nil && upstreamFailed() {
			return videos, stopUpstreamError, scrollCount, stats, nil
		}

		// Stop #3: empty page after >= 1 scroll. First-load emptiness
		// is handled upstream (WaitForSelector timeout before this
		// loop starts), so an empty page here means the feed has
		// exhausted mid-scroll.
		if len(tweets) == 0 && scrollCount >= 1 {
			return videos, stopFeedExhausted, scrollCount, stats, nil
		}

		// Scroll one viewport height. Playwright's evaluate is fire-
		// and-forget for the scroll effect — return value ignored.
		if _, err := page.Evaluate(`() => window.scrollBy(0, window.innerHeight)`); err != nil {
			return videos, stopReason, scrollCount, stats, fmt.Errorf("scroll: %w", err)
		}
		if upstreamFailed != nil && upstreamFailed() {
			return videos, stopUpstreamError, scrollCount + 1, stats, nil
		}

		if err := waitForScroll(ctx, s.scrollWait); err != nil {
			return videos, stopReason, scrollCount, stats, err
		}
	}

	// Stop #2: max_scrolls exhausted (loop counter fell off the top).
	return videos, stopMaxScrolls, s.maxScrolls, stats, nil
}

// shouldStopAtTime applies exactly one bound. Unknown times preserve legacy
// eligibility; promoted placement never establishes chronological coverage.
func shouldStopAtTime(tweet extractedTweet, maxAgeMinutes int, window *twittercontract.SearchWindow) bool {
	if window == nil {
		return shouldStopAtAge(tweet, maxAgeMinutes)
	}
	published, err := time.Parse(time.RFC3339, tweet.Datetime)
	return err == nil && !tweet.IsPromoted && published.Before(window.EarliestTweetAt)
}

func shouldStopAtAge(tweet extractedTweet, maxAgeMinutes int) bool {
	return !tweet.IsPromoted &&
		tweet.AgeMinutes > 0 &&
		tweet.AgeMinutes > float64(maxAgeMinutes)
}

// waitForScroll stops waiting for the feed when its request is canceled.
func waitForScroll(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// extractTweetsJS is the single JS evaluate that pulls every visible
// tweet's fields in one IPC round-trip. Mirrors scrape.py's helpers
// (extract_status_link, extract_tweet_age_minutes, is_promoted_tweet,
// extract_tweet_text, extract_video_duration) but returns raw values
// — age calculation stays in Go where time.Parse is less footgun-y
// than new Date() timezone math.
const extractTweetsJS = `() => {
	// Trust only one explicit root attachment. Never infer a file from a
	// poster, a nested post, an opaque player handle or another request.
	function attachment(article, status, time, video) {
		if (article.parentElement?.closest("article") ||
			article.querySelector("article, [data-testid='quoteTweet'], [data-testid='card.wrapper'], [data-testid='socialContext']")) return "context";
		if (article.querySelectorAll("time[datetime]").length !== 1 ||
			time?.closest("a")?.href !== status.href) return "time";
		if (video.closest("[role='link']") || video.closest("a:not([href*='/status/'])")) return "wrapper";
		for (const link of article.querySelectorAll("a[href*='/status/']")) {
			if (link.href !== status.href && !link.href.startsWith(status.href + "/")) return "foreign_status";
		}
		return "root";
	}
	// Source visibility and ownership are independent. Report only categories
	// for ambiguous players, never their URLs.
	function rootSource(article, status, time) {
		const videos = article.querySelectorAll("video");
		if (videos.length === 0) return {attachment_kind:"no_video", source_kind:"missing"};
		if (videos.length > 1) return {attachment_kind:"multiple", source_kind:"ambiguous"};
		const video = videos[0];
		const owner = attachment(article, status, time, video);
		const children = video.querySelectorAll("source[src]");
		const src = video.getAttribute("src");
		if ((src && children.length) || children.length > 1) return {attachment_kind:owner, source_kind:"multiple"};
		const raw = src || children[0]?.getAttribute("src") || "";
		const current = video.currentSrc;
		const visible = raw || current;
		const cdn = raw.length <= 256 && raw.startsWith("https://video.twimg.com/");
		const mismatch = current && current !== raw;
		let kind = "other";
		if (!visible) kind = video.srcObject ? "object" : "missing";
		else if (visible.startsWith("blob:")) kind = "blob";
		else if (mismatch) kind = "mismatch";
		else if (/\.(m3u8|mpd)([?#]|$)/i.test(visible)) kind = "playlist";
		else if (cdn) kind = "cdn";
		return {attachment_kind:owner, source_kind:kind,
			video_src:owner === "root" && cdn && !mismatch ? raw : ""};
	}
	const out = [];
	const nodes = document.querySelectorAll("article[data-testid='tweet']");
	for (const n of nodes) {
		// Tweet URL — first /status/ href.
		const statusLink = n.querySelector("a[href*='/status/']");
		if (!statusLink) continue;

		// Text (may be absent — tweet is only a video, no caption).
		const textEl = n.querySelector("[data-testid='tweetText']");
		const text = textEl ? textEl.innerText : "";

		// Age — raw ISO datetime from the <time> element. Go parses.
		const timeEl = n.querySelector("time[datetime]");
		const datetime = timeEl ? timeEl.getAttribute("datetime") : "";

		// Promoted / Ad label — text search on the tweet's content.
		const bodyText = n.textContent || "";
		const isPromoted = /\bPromoted\b|\bAd\b/.test(bodyText);

		// Video presence + duration — walk multiple selectors like
		// scrape.py's extract_video_duration, then try to pull the
		// duration attribute or an M:SS overlay.
		let hasVideo = false;
		let durationSeconds = 0;
		for (const sel of ["video", "[data-testid='videoPlayer']", "[data-testid='videoComponent']"]) {
			const el = n.querySelector(sel);
			if (!el) continue;
			hasVideo = true;

			// Try duration attribute first (Playwright's video element).
			const attrDur = el.duration || parseFloat(el.getAttribute("duration") || "0");
			if (Number.isFinite(attrDur) && attrDur > 0) {
				durationSeconds = attrDur;
				break;
			}

			// Fallback: parse M:SS overlay text.
			for (const durSel of [
				"[aria-label*='Duration']",
				"[data-testid='videoPlayerDuration']",
			]) {
				const durEl = n.querySelector(durSel);
				if (!durEl) continue;
				const t = (durEl.textContent || "").trim();
				const m = t.match(/^(\d+):(\d{2})$/);
				if (m) {
					durationSeconds = parseInt(m[1]) * 60 + parseInt(m[2]);
					break;
				}
			}
			break;
		}

		out.push({
			tweet_url: statusLink.href,
			text: text,
			datetime: datetime,
			is_promoted: isPromoted,
			has_video: hasVideo,
			...(hasVideo ? rootSource(n, statusLink, timeEl) : {}),
			duration_seconds: durationSeconds,
		});
	}
	return out;
}`

// extractedTweet is the Go-side shape mirroring the JS output. Ages
// computed from datetime in Go.
