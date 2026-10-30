// Test-only quota transitions explore FF-038 conservation; they select no scarce-request fairness policy.
package admissionprobe

import (
	"time"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// researchPolicy deliberately omits queues, transport, persistence and history
// compaction. Callers supply an already-selected useful request and simulated
// time. Receipt/lease caps fail closed; this is not a runtime implementation.
type researchPolicy struct {
	parameters researchParameters
	state      string
	remaining  int64
	reset      time.Time
	retryAt    time.Time
	backoff    time.Duration
	epoch      int
	sequence   int
	probe      researchRequest
	leases     map[string]researchLease
	receipts   map[researchRequest]researchReceipt
}

// researchParameters makes application fallback assumptions explicit, not X guarantees.
type researchParameters struct {
	initialBackoff time.Duration
	maximumBackoff time.Duration
	resetPadding   time.Duration
	maximumReset   time.Duration
	permitTTL      time.Duration
	maximumRecords int
}

// researchLease bounds one caller without serializing independent healthy scans.
type researchLease struct {
	expires time.Time
	closed  bool
}

// researchRequest joins one retry-stable physical request to its lease, never its URL.
type researchRequest struct{ lease, request string }

// researchReceipt retains uncertain sends in the debit ledger after expiry or cancellation.
type researchReceipt struct {
	decision string
	sequence int
	epoch    int
	expires  time.Time
	probe    bool
	observed bool
}

// newResearchPolicy starts with no invented quota and one possible useful probe.
func newResearchPolicy(parameters researchParameters) *researchPolicy {
	return &researchPolicy{parameters: parameters, state: "unknown", backoff: parameters.initialBackoff,
		leases: make(map[string]researchLease), receipts: make(map[researchRequest]researchReceipt)}
}

// openLease grants no request credit and leaves event selection outside this experiment.
func (p *researchPolicy) openLease(id string, expires time.Time) bool {
	if _, exists := p.leases[id]; exists || len(p.leases) >= p.parameters.maximumRecords {
		return false
	}
	p.leases[id] = researchLease{expires: expires}
	return true
}

// reserve atomically debits before a hypothetical send; retries reuse the same receipt.
func (p *researchPolicy) reserve(now time.Time, request researchRequest) researchReceipt {
	p.advance(now)
	lease, exists := p.leases[request.lease]
	if !exists || lease.closed || !now.Before(lease.expires) {
		return researchReceipt{decision: "stale"}
	}
	if receipt, exists := p.receipts[request]; exists {
		if !now.Before(receipt.expires) {
			return researchReceipt{decision: "stale"}
		}
		return receipt
	}
	if len(p.receipts) >= p.parameters.maximumRecords {
		return researchReceipt{decision: "deferred"}
	}
	receipt := researchReceipt{decision: "deferred", expires: minTime(lease.expires, now.Add(p.parameters.permitTTL))}
	if p.state == "available" && p.remaining > 0 {
		p.remaining--
		receipt.decision = "granted"
	} else if (p.state == "unknown" || p.state == "cooldown") && !now.Before(p.retryAt) {
		p.epoch++
		p.state = "probe"
		p.probe = request
		receipt.decision, receipt.probe = "granted", true
	}
	if receipt.decision == "granted" {
		p.sequence++
		receipt.sequence, receipt.epoch = p.sequence, p.epoch
	}
	p.receipts[request] = receipt
	return receipt
}

// advance expires measured allowance and lost probes without replenishing a bucket.
func (p *researchPolicy) advance(now time.Time) {
	if p.state == "available" && !now.Before(p.reset) {
		p.state, p.remaining = "cooldown", 0
		p.retryAt = p.reset.Add(p.parameters.resetPadding)
	}
	if p.state == "probe" {
		if receipt := p.receipts[p.probe]; !now.Before(receipt.expires) {
			p.cooldown(receipt.expires, time.Time{})
		}
	}
}

// cancel rejects stale grants without pretending that an issued send was never transmitted.
func (p *researchPolicy) cancel(now time.Time, leaseID string) {
	p.advance(now)
	lease, exists := p.leases[leaseID]
	if !exists {
		return
	}
	lease.closed = true
	p.leases[leaseID] = lease
	if p.state == "probe" && p.probe.lease == leaseID {
		p.cooldown(now, time.Time{})
	}
}

// observe reuses passive accounting fields but joins them with coordinator-assigned
// ordering: TimelineRequestRecord.Sequence alone is only scan-local. A known
// late 429 still closes the shared bucket; late success cannot resurrect a probe.
func (p *researchPolicy) observe(now time.Time, request researchRequest, record twittercontract.TimelineRequestRecord) {
	p.advance(now)
	receipt, exists := p.receipts[request]
	if !exists || receipt.decision != "granted" || receipt.observed {
		return
	}
	receipt.observed = true
	p.receipts[request] = receipt
	reset, valid := p.quota(now, record)
	if record.Status == 429 || (record.RateLimitRemain != nil && *record.RateLimitRemain == 0) {
		if !valid {
			reset = time.Time{}
		}
		p.cooldown(now, reset)
		return
	}
	if receipt.epoch != p.epoch {
		return
	}
	if p.state == "probe" && p.probe == request {
		if !valid || record.Failed || record.Status < 200 || record.Status >= 300 || !reset.After(p.reset) {
			p.cooldown(now, time.Time{})
			return
		}
		p.state, p.reset, p.retryAt = "available", reset, time.Time{}
		p.remaining, p.backoff = *record.RateLimitRemain, p.parameters.initialBackoff
		p.probe = researchRequest{}
		return
	}
	if p.state != "available" || !valid || !reset.Equal(p.reset) {
		return
	}
	// Every later reservation may already have reached X even when its response,
	// cancellation or expiry arrived first. Never return those uncertain credits.
	bound := *record.RateLimitRemain
	for _, later := range p.receipts {
		if later.decision == "granted" && later.epoch == receipt.epoch && later.sequence > receipt.sequence {
			bound--
		}
	}
	p.remaining = min(p.remaining, max(int64(0), bound))
}

// quota accepts a complete, plausible observation, not a reset-only refill instruction.
func (p *researchPolicy) quota(now time.Time, record twittercontract.TimelineRequestRecord) (time.Time, bool) {
	if record.RateLimitLimit == nil || record.RateLimitRemain == nil || record.RateLimitReset == nil ||
		*record.RateLimitLimit <= 0 || *record.RateLimitRemain < 0 || *record.RateLimitRemain > *record.RateLimitLimit {
		return time.Time{}, false
	}
	reset := time.Unix(*record.RateLimitReset, 0).UTC()
	return reset, reset.After(now) && !reset.After(now.Add(p.parameters.maximumReset))
}

// cooldown never shortens an existing shared pause; failure backoff is capped.
func (p *researchPolicy) cooldown(now, reset time.Time) {
	retryAt := now.Add(p.backoff)
	if !reset.IsZero() {
		p.reset = maxTime(p.reset, reset)
		retryAt = p.reset.Add(p.parameters.resetPadding)
	} else if p.reset.After(now) {
		// An incomplete later header must not erase a still-plausible known
		// window and bring recovery forward to the shorter fallback interval.
		retryAt = maxTime(retryAt, p.reset.Add(p.parameters.resetPadding))
	}
	p.state, p.remaining, p.probe = "cooldown", 0, researchRequest{}
	p.retryAt = maxTime(p.retryAt, retryAt)
	p.backoff = min(p.backoff*2, p.parameters.maximumBackoff)
}

// minTime bounds request permission by both its lease and short permit lifetime.
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// maxTime prevents delayed observations from moving recovery earlier.
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
