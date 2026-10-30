// Offline invariants and synthetic October 20-shaped traces challenge the FF-038 research model.
package admissionprobe

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// researchTime gives every scenario a reproducible clock without sleeping.
func researchTime(hour, minute, second int) time.Time {
	return time.Date(2026, time.October, 20, hour, minute, second, 0, time.UTC)
}

// researchSettings injects candidate fallback values; none is adopted by runtime code.
func researchSettings() researchParameters {
	return researchParameters{initialBackoff: time.Minute, maximumBackoff: 15 * time.Minute,
		resetPadding: 5 * time.Second, maximumReset: time.Hour, permitTTL: 2 * time.Second, maximumRecords: 128}
}

// researchRecord reuses the safe passive evidence shape, with no URL, cursor or account data.
func researchRecord(status int, limit, remaining int64, reset time.Time) twittercontract.TimelineRequestRecord {
	resetUnix := reset.Unix()
	return twittercontract.TimelineRequestRecord{Sequence: 1, Status: status,
		RateLimitLimit: &limit, RateLimitRemain: &remaining, RateLimitReset: &resetUnix}
}

// seededResearchPolicy learns a finite allowance through a useful cold-start request.
func seededResearchPolicy(t *testing.T, remaining int64) (*researchPolicy, time.Time, time.Time) {
	t.Helper()
	now := researchTime(20, 0, 0)
	reset := now.Add(15 * time.Minute)
	p := newResearchPolicy(researchSettings())
	for _, lease := range []string{"a", "b", "c"} {
		require.True(t, p.openLease(lease, now.Add(time.Hour)))
	}
	request := researchRequest{"a", "useful-cold-probe"}
	require.Equal(t, "granted", p.reserve(now, request).decision)
	p.observe(now.Add(time.Millisecond), request, researchRecord(200, remaining+1, remaining, reset))
	return p, now.Add(time.Second), reset
}

// TestResearchPolicyColdStart admits useful work once, not an invented fifty-credit burst.
func TestResearchPolicyColdStart(t *testing.T) {
	now := researchTime(20, 0, 0)
	p := newResearchPolicy(researchSettings())
	require.True(t, p.openLease("a", now.Add(time.Hour)))
	require.True(t, p.openLease("b", now.Add(time.Hour)))
	first := researchRequest{"a", "initial"}
	grant := p.reserve(now, first)
	require.Equal(t, "granted", grant.decision)
	require.True(t, grant.probe)
	for i := range 10 {
		require.Equal(t, "deferred", p.reserve(now, researchRequest{"b", fmt.Sprint(i)}).decision)
	}
	require.Zero(t, p.remaining)
	require.Equal(t, grant, p.reserve(now, first), "lost RPC acknowledgment must not create another send debit")
}

// TestResearchPolicyFiniteReservations checks an independent arithmetic bound across healthy concurrent leases.
func TestResearchPolicyFiniteReservations(t *testing.T) {
	for allowance := int64(1); allowance <= 9; allowance++ {
		t.Run(fmt.Sprint(allowance), func(t *testing.T) {
			p, now, _ := seededResearchPolicy(t, allowance)
			granted := int64(0)
			for i := int64(0); i < allowance+5; i++ {
				request := researchRequest{[]string{"a", "b", "c"}[i%3], fmt.Sprint(i)}
				receipt := p.reserve(now, request)
				for range 3 {
					require.Equal(t, receipt, p.reserve(now, request), "a retry is not another physical request")
				}
				if receipt.decision == "granted" {
					granted++
				}
				require.Equal(t, allowance-granted, p.remaining)
			}
			require.Equal(t, allowance, granted)
			require.Zero(t, p.remaining)
		})
	}
}

// TestResearchPolicyResponsePermutations proves every response order preserves outstanding/uncertain debits.
func TestResearchPolicyResponsePermutations(t *testing.T) {
	orders := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, order := range orders {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			p, now, reset := seededResearchPolicy(t, 8)
			requests := []researchRequest{{"a", "initial"}, {"b", "pagination"}, {"c", "pagination"}}
			for _, request := range requests {
				require.Equal(t, "granted", p.reserve(now, request).decision)
			}
			// Four externally consumed credits make authoritative headers 3,2,1.
			// Whichever response arrives first, only one credit can safely remain:
			// 8 learned - 3 own reservations - 4 external debits = 1.
			for _, index := range order {
				before := p.remaining
				p.observe(now, requests[index], researchRecord(200, 9, int64(3-index), reset))
				require.LessOrEqual(t, p.remaining, before, "same-window evidence must never mint credits")
				require.EqualValues(t, 1, p.remaining)
			}
			require.Equal(t, "granted", p.reserve(now, researchRequest{"a", "last-credit"}).decision)
			require.Equal(t, "deferred", p.reserve(now, researchRequest{"b", "excess"}).decision)
		})
	}
}

// TestResearchPolicyChangedOrHigherHeadersCannotRefill rejects reset-only and higher-remaining refill stories.
func TestResearchPolicyChangedOrHigherHeadersCannotRefill(t *testing.T) {
	p, now, reset := seededResearchPolicy(t, 8)
	for i, observedReset := range []time.Time{reset, reset.Add(15 * time.Minute), reset.Add(-time.Minute)} {
		request := researchRequest{"a", fmt.Sprint(i)}
		require.Equal(t, "granted", p.reserve(now, request).decision)
		before := p.remaining
		p.observe(now, request, researchRecord(200, 100, 99, observedReset))
		require.Equal(t, before, p.remaining)
		require.Equal(t, reset, p.reset, "an ordinary response cannot extend the trusted window")
	}
	before := p.remaining
	p.observe(now, researchRequest{"b", "not-reserved"}, researchRecord(200, 100, 99, reset))
	require.Equal(t, before, p.remaining, "uncorrelated evidence is not a grant")
}

// TestResearchPolicyShared429AndSingleRecoveryProbe blocks every caller and distrusts later successful headers.
func TestResearchPolicyShared429AndSingleRecoveryProbe(t *testing.T) {
	p, now, reset := seededResearchPolicy(t, 8)
	requests := []researchRequest{{"a", "rate-limited"}, {"b", "late-success"}, {"c", "changed-reset"}}
	for _, request := range requests {
		require.Equal(t, "granted", p.reserve(now, request).decision)
	}
	p.observe(now, requests[0], researchRecord(429, 50, 0, reset))
	p.observe(now, requests[1], researchRecord(200, 50, 49, reset))
	p.observe(now, requests[2], researchRecord(200, 50, 49, reset.Add(15*time.Minute)))
	require.Equal(t, "cooldown", p.state)
	require.Zero(t, p.remaining)
	for _, lease := range []string{"a", "b", "c"} {
		require.Equal(t, "deferred", p.reserve(now, researchRequest{lease, "shared-block"}).decision)
	}
	p.advance(reset)
	require.Zero(t, p.remaining, "timer expiry does not refill the measured bucket")
	require.Equal(t, "deferred", p.reserve(reset, researchRequest{"a", "padding"}).decision)
	due := reset.Add(p.parameters.resetPadding)
	probe := researchRequest{"b", "useful-recovery"}
	require.Equal(t, "granted", p.reserve(due, probe).decision)
	require.Equal(t, "deferred", p.reserve(due, researchRequest{"c", "no-fleet-release"}).decision)
	require.Zero(t, p.remaining)
	p.observe(due.Add(time.Millisecond), probe, researchRecord(200, 7, 6, due.Add(15*time.Minute)))
	require.Equal(t, "available", p.state)
	require.EqualValues(t, 6, p.remaining, "fresh successful probe establishes measured, not assumed, allowance")
}

// TestResearchPolicy429AfterReportedReset requires bounded fallback instead of an immediate fleet retry.
func TestResearchPolicy429AfterReportedReset(t *testing.T) {
	p, now, reset := seededResearchPolicy(t, 2)
	first := researchRequest{"a", "first-429"}
	require.Equal(t, "granted", p.reserve(now, first).decision)
	p.observe(now, first, researchRecord(429, 50, 0, reset))
	due := reset.Add(p.parameters.resetPadding)
	probe := researchRequest{"b", "still-exhausted"}
	require.Equal(t, "granted", p.reserve(due, probe).decision)
	// The reported reset is already past. This does not prove recovery or
	// authorize using the same expired timestamp for immediate retries.
	p.observe(due, probe, researchRecord(429, 50, 0, reset))
	require.Equal(t, "cooldown", p.state)
	require.Zero(t, p.remaining)
	require.True(t, p.retryAt.After(due))
	require.LessOrEqual(t, p.retryAt.Sub(due), p.parameters.maximumBackoff)
	require.Equal(t, "deferred", p.reserve(due, researchRequest{"c", "no-reset-loop"}).decision)
	require.Equal(t, "granted", p.reserve(p.retryAt, researchRequest{"a", "one-next-probe"}).decision)
	require.Equal(t, "deferred", p.reserve(p.retryAt, researchRequest{"b", "no-fleet-release"}).decision)
}

// TestResearchPolicyMissing429HeadersCannotShortenKnownWindow keeps earlier measured reset evidence conservative.
func TestResearchPolicyMissing429HeadersCannotShortenKnownWindow(t *testing.T) {
	p, now, reset := seededResearchPolicy(t, 2)
	request := researchRequest{"a", "missing-reset-429"}
	require.Equal(t, "granted", p.reserve(now, request).decision)
	p.observe(now, request, twittercontract.TimelineRequestRecord{Status: 429})
	require.Equal(t, reset.Add(p.parameters.resetPadding), p.retryAt)
	require.Equal(t, "deferred", p.reserve(now.Add(time.Minute), researchRequest{"b", "not-earlier-fallback"}).decision)
}

// TestResearchPolicyMissingLaterHeadersRetainOnlyAlreadyMeasuredCredits prevents absent headers from refilling.
func TestResearchPolicyMissingLaterHeadersRetainOnlyAlreadyMeasuredCredits(t *testing.T) {
	p, now, _ := seededResearchPolicy(t, 2)
	for i := range 2 {
		request := researchRequest{"a", fmt.Sprint(i)}
		require.Equal(t, "granted", p.reserve(now, request).decision)
		before := p.remaining
		p.observe(now, request, twittercontract.TimelineRequestRecord{Status: 200})
		require.Equal(t, before, p.remaining)
	}
	require.Equal(t, "deferred", p.reserve(now, researchRequest{"b", "no-invented-credit"}).decision)
}

// TestResearchPolicyUntrustedProbeEvidence never turns missing/malformed evidence into unlimited sending.
func TestResearchPolicyUntrustedProbeEvidence(t *testing.T) {
	now := researchTime(20, 0, 0)
	for _, name := range []string{"missing-limit", "missing-remaining", "missing-reset", "zero-limit", "negative", "above-limit", "expired-reset", "far-reset", "server-error", "transport-failure"} {
		t.Run(name, func(t *testing.T) {
			p := newResearchPolicy(researchSettings())
			require.True(t, p.openLease("a", now.Add(time.Hour)))
			request := researchRequest{"a", "useful"}
			require.Equal(t, "granted", p.reserve(now, request).decision)
			record := researchRecord(200, 50, 49, now.Add(15*time.Minute))
			zero, negative, tooMany := int64(0), int64(-1), int64(51)
			switch name {
			case "missing-limit":
				record.RateLimitLimit = nil
			case "missing-remaining":
				record.RateLimitRemain = nil
			case "missing-reset":
				record.RateLimitReset = nil
			case "zero-limit":
				record.RateLimitLimit = &zero
			case "negative":
				record.RateLimitRemain = &negative
			case "above-limit":
				record.RateLimitRemain = &tooMany
			case "expired-reset":
				record = researchRecord(200, 50, 49, now.Add(-time.Second))
			case "far-reset":
				record = researchRecord(200, 50, 49, now.Add(2*time.Hour))
			case "server-error":
				record.Status = 503
			case "transport-failure":
				record.Failed = true
			}
			p.observe(now, request, record)
			require.Equal(t, "cooldown", p.state)
			require.Zero(t, p.remaining)
			require.Equal(t, now.Add(time.Minute), p.retryAt)
			require.Equal(t, "deferred", p.reserve(now, researchRequest{"a", "not-unlimited"}).decision)
		})
	}
}

// TestResearchPolicyRepeatedIndeterminateProbes bounds retries without turning a reset timestamp into recovery.
func TestResearchPolicyRepeatedIndeterminateProbes(t *testing.T) {
	now := researchTime(20, 0, 0)
	p := newResearchPolicy(researchSettings())
	require.True(t, p.openLease("a", now.Add(4*time.Hour)))
	waits := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, wait := range waits {
		request := researchRequest{"a", fmt.Sprint(i)}
		require.Equal(t, "granted", p.reserve(now, request).decision)
		p.observe(now, request, twittercontract.TimelineRequestRecord{Status: 200})
		require.Equal(t, now.Add(wait), p.retryAt)
		require.Zero(t, p.remaining)
		require.Equal(t, "deferred", p.reserve(p.retryAt.Add(-time.Nanosecond), researchRequest{"a", fmt.Sprint(i, "-early")}).decision)
		now = p.retryAt
	}
}

// TestResearchPolicyLeaseClosureRetainsUncertainDebits distinguishes ownership cleanup from quota refunds.
func TestResearchPolicyLeaseClosureRetainsUncertainDebits(t *testing.T) {
	for _, closeBy := range []string{"cancel", "expiry"} {
		t.Run(closeBy, func(t *testing.T) {
			p, now, reset := seededResearchPolicy(t, 2)
			require.True(t, p.openLease("short", now.Add(time.Second)))
			uncertain := researchRequest{"short", "ack-lost-or-send-unknown"}
			require.Equal(t, "granted", p.reserve(now, uncertain).decision)
			if closeBy == "cancel" {
				p.cancel(now, "short")
				p.cancel(now, "short")
			} else {
				now = now.Add(time.Second)
				p.advance(now)
			}
			require.EqualValues(t, 1, p.remaining)
			require.Equal(t, "stale", p.reserve(now, uncertain).decision)
			require.Equal(t, "stale", p.reserve(now, researchRequest{"short", "late-new-request"}).decision)
			p.observe(now, uncertain, researchRecord(200, 50, 49, reset))
			require.EqualValues(t, 1, p.remaining)
			require.Equal(t, "granted", p.reserve(now, researchRequest{"b", "last"}).decision)
			require.Equal(t, "deferred", p.reserve(now, researchRequest{"c", "no-refund"}).decision)
		})
	}
}

// TestResearchPolicyLostProbeAndCancellationCannotImmediatelyReprobe covers uncertain cold-start sends.
func TestResearchPolicyLostProbeAndCancellationCannotImmediatelyReprobe(t *testing.T) {
	for _, closeBy := range []string{"cancel", "permit-expiry"} {
		t.Run(closeBy, func(t *testing.T) {
			now := researchTime(20, 0, 0)
			p := newResearchPolicy(researchSettings())
			require.True(t, p.openLease("a", now.Add(time.Hour)))
			require.True(t, p.openLease("b", now.Add(time.Hour)))
			request := researchRequest{"a", "lost-probe"}
			require.Equal(t, "granted", p.reserve(now, request).decision)
			if closeBy == "cancel" {
				p.cancel(now, "a")
			} else {
				now = now.Add(p.parameters.permitTTL)
				p.advance(now)
			}
			p.observe(now, request, researchRecord(200, 50, 49, now.Add(15*time.Minute)))
			require.Zero(t, p.remaining, "a late successful canceled/expired probe cannot resurrect authority")
			require.Equal(t, "deferred", p.reserve(now, researchRequest{"b", "not-refunded"}).decision)
			require.Equal(t, "granted", p.reserve(p.retryAt, researchRequest{"b", "bounded-recovery"}).decision)
		})
	}
}

// TestResearchPolicyReceiptCapacityFailsClosed bounds this experiment without inventing compaction semantics.
func TestResearchPolicyReceiptCapacityFailsClosed(t *testing.T) {
	p, now, _ := seededResearchPolicy(t, 1000)
	for i := range 300 {
		p.reserve(now, researchRequest{"b", fmt.Sprint(i)})
	}
	require.Len(t, p.receipts, p.parameters.maximumRecords)
	require.Equal(t, "deferred", p.reserve(now, researchRequest{"c", "after-cap"}).decision)
	require.Positive(t, p.remaining, "capacity pressure fails closed even while measured credits remain")
}

// TestResearchPolicyOctober20ShapedSharedExhaustion uses synthetic IDs and quota
// values around the observed two-browser/shared-reset/repeated-429/recovery shape.
// It is not raw production replay and cannot predict missing candidates or fair
// allocation after deferral. Baseline denied rows are not hypothetical sends.
func TestResearchPolicyOctober20ShapedSharedExhaustion(t *testing.T) {
	firstReset, secondReset := researchTime(20, 52, 38), researchTime(21, 7, 57)
	rows := []struct {
		at        time.Time
		browser   string
		status    int
		remaining int64
		reset     time.Time
		grant     bool
	}{
		{researchTime(20, 51, 59), "a", 429, 0, firstReset, true},
		{researchTime(20, 51, 59), "b", 429, 0, firstReset, false},
		{researchTime(20, 53, 5), "a", 200, 48, secondReset, true},
		{researchTime(20, 53, 31), "b", 200, 47, secondReset, true},
		{researchTime(20, 59, 50), "a", 429, 0, secondReset, true},
		{researchTime(21, 0, 20), "b", 429, 0, secondReset, false},
		{researchTime(21, 7, 5), "a", 429, 0, secondReset, false},
		{researchTime(21, 8, 12), "b", 200, 48, researchTime(21, 23, 12), true},
	}
	p := newResearchPolicy(researchSettings())
	require.True(t, p.openLease("a", researchTime(22, 0, 0)))
	require.True(t, p.openLease("b", researchTime(22, 0, 0)))
	prevented429 := 0
	for i, row := range rows {
		request := researchRequest{row.browser, fmt.Sprint("synthetic-scan-", i)}
		receipt := p.reserve(row.at, request)
		require.Equal(t, row.grant, receipt.decision == "granted", "synthetic row %d", i)
		if receipt.decision != "granted" {
			if row.status == 429 {
				prevented429++
			}
			continue
		}
		p.observe(row.at.Add(time.Millisecond), request, researchRecord(row.status, 50, row.remaining, row.reset))
	}
	require.Equal(t, 3, prevented429)
	require.Equal(t, "available", p.state)
	require.EqualValues(t, 48, p.remaining)
}
