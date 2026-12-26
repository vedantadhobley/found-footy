// Later Firefox scans can credit new posts without downloading an already observed file.
package workflow

import (
	"encoding/json"

	"go.temporal.io/sdk/workflow"

	discovery "github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// browserFile stores byte identity, never a staging key or a stale winner.
// Only a successful download seeds it. Access failures are not content verdicts.
type browserFile struct {
	md5, fingerprint string
	rejection        string
	detail           json.RawMessage
	queued           []string
}

// queueBrowserReuse batches a scan's new sightings behind the single placement
// consumer. The producer must not read selection state during a placement.
func (p *pipeline) queueBrowserReuse(e discovery.CandidateEvidence) bool {
	key, ok := e.BrowserFileKey()
	file := p.browserFiles[key]
	if !ok || file == nil {
		return false
	}
	file.queued = append(file.queued, e.TweetURL)
	if len(file.queued) == 1 {
		f, ready := workflow.NewFuture(p.ctx)
		ready.Set(nil, nil)
		p.inFlight++
		p.selector.AddFuture(f, func(workflow.Future) {
			p.inFlight--
			urls := file.queued
			file.queued = nil
			if !p.canceled() {
				p.reuseBrowserFile(key, urls)
			}
		})
	}
	return true
}

// reuseBrowserFile checks the live exact-media owner after earlier callbacks
// have completed. A failed claimant leaves no usable owner: download afresh.
func (p *pipeline) reuseBrowserFile(key discovery.BrowserFileKey, urls []string) {
	file := p.browserFiles[key]
	if file != nil {
		c := clip{tweetURL: urls[0], exactFollowers: urls[1:], popularity: len(urls),
			md5: file.md5, mediaFingerprint: file.fingerprint, reusedRendition: true}
		idx, asset, matched := p.matchExact(c)
		claim := p.hashing[c.exactKey()]
		if matched || claim != nil || file.rejection != "" {
			for _, url := range urls {
				owner := p.candidates[url]
				owner.rawMD5 = c.md5
				p.candidates[url] = owner
				p.logCandidatePhase(url, "download", "reused", p.timings[url].observedAt)
			}
			switch {
			case matched:
				p.collapseExact(c, idx, asset)
			case claim != nil:
				claim.primary.popularity += len(urls)
				claim.primary.exactFollowers = append(claim.primary.exactFollowers, urls...)
			default:
				p.rejectExactCluster(c, file.rejection, file.detail)
			}
			return
		}
		delete(p.browserFiles, key)
	}
	for _, url := range urls {
		p.startDownload(p.candidates[url].evidence, true)
	}
}
