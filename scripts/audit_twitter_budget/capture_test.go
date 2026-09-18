// Research tests pin budget safety and ensure captured artifacts cannot include raw tweet or auth payloads.
package main

import (
	"encoding/json"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestBudgetConcurrentCap prevents parallel page requests from overspending the research allowance.
func TestBudgetConcurrentCap(t *testing.T) {
	b := &captureBudget{}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); b.admit() }()
	}
	wg.Wait()
	if b.count() != 20 || !b.stopped() {
		t.Fatalf("count=%d stop=%v", b.count(), b.stopped())
	}
}

// TestBudgetHeaders never retries a quota denial or consumes a known small balance.
func TestBudgetHeaders(t *testing.T) {
	for _, tc := range []struct {
		status    int
		remaining string
		stop      bool
	}{{200, "49", false}, {429, "", true}, {200, "10", true}, {200, "0", true}, {200, "", false}} {
		b := &captureBudget{}
		b.observe(tc.status, tc.remaining)
		if b.stopped() != tc.stop {
			t.Fatalf("%+v", tc)
		}
	}
}

// TestSanitizeTweets verifies that extra raw fields never enter the evidence format.
func TestSanitizeTweets(t *testing.T) {
	raw := []map[string]any{{"tweet_url": "https://x.com/example/status/1234567890123456789?s=46", "datetime": "2026-09-15T22:00:00Z", "has_video": true, "text": "PRIVATE_SENTINEL", "cookie": "SECRET_SENTINEL"}}
	rows, err := sanitizeTweets(raw)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rows)
	if len(rows) != 1 || rows[0].ID != "1234567890123456789" || strings.Contains(string(b), "SENTINEL") || strings.Contains(string(b), "example") {
		t.Fatalf("unexpected capture: %s", b)
	}
}

// TestSanitizeIgnoresNonfiniteUnrelatedFields keeps research observation from creating a new failure.
func TestSanitizeIgnoresNonfiniteUnrelatedFields(t *testing.T) {
	raw := []any{map[string]any{"tweet_url": "https://x.com/u/status/1234567890123456789", "has_video": true, "duration_seconds": math.Inf(1)}}
	rows, err := sanitizeTweets(raw)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
}

// TestSpecBounds rejects unbounded wall time, pagination, and scan counts before browser startup.
func TestSpecBounds(t *testing.T) {
	good := captureSpec{Label: "test", Query: "football filter:videos", EarliestTweetAt: time.Now(), MaxScrolls: 10}
	if err := validateSpecs([]captureSpec{good}); err != nil {
		t.Fatal(err)
	}
	bad := good
	bad.OffsetSeconds = 601
	if validateSpecs([]captureSpec{bad}) == nil {
		t.Fatal("accepted long capture")
	}
	bad = good
	bad.MaxScrolls = 41
	if validateSpecs([]captureSpec{bad}) == nil {
		t.Fatal("accepted deep capture")
	}
	if validateSpecs(make([]captureSpec, 9)) == nil {
		t.Fatal("accepted many scans")
	}
}
