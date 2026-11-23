// TwitterAPI.io account gates share database-time admission and provider cooldowns across workers.
package pg

import (
	"context"
	"fmt"
	"time"
)

// TwitterAPIAdmission permits one immediate request, never a future reservation.
// NotBefore is the account's next admission time after this decision. Admission
// does not prove atomic spacing of network dispatch or provider receipt.
type TwitterAPIAdmission struct {
	Admitted  bool
	NotBefore time.Time
}

// AcquireTwitterAPIRequest consumes one account interval before a caller sends
// one physical request. Deferred callers must wait outside activity execution
// and acquire again; retries never reuse a previous admission. A failed or
// uncertain commit returns no admission and must not authorize a request.
func (p *Pool) AcquireTwitterAPIRequest(ctx context.Context, account string, interval time.Duration) (TwitterAPIAdmission, error) {
	if err := validateTwitterAPIGate(account, interval); err != nil {
		return TwitterAPIAdmission{}, err
	}
	if p == nil || p.Pool == nil {
		return TwitterAPIAdmission{}, fmt.Errorf("twitter API admission pool is required")
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return TwitterAPIAdmission{}, fmt.Errorf("begin twitter API admission: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO twitter_api_request_gates (account, next_allowed_at)
		VALUES ($1, clock_timestamp()) ON CONFLICT (account) DO NOTHING`, account); err != nil {
		return TwitterAPIAdmission{}, fmt.Errorf("initialize twitter API admission: %w", err)
	}
	var out TwitterAPIAdmission
	if err := tx.QueryRow(ctx, `SELECT next_allowed_at FROM twitter_api_request_gates
		WHERE account=$1 FOR UPDATE`, account).Scan(&out.NotBefore); err != nil {
		return TwitterAPIAdmission{}, fmt.Errorf("lock twitter API admission: %w", err)
	}
	// Read time after taking the row lock: a contended statement's earlier
	// timestamp must not decide whether a now-expired account hold is live.
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return TwitterAPIAdmission{}, fmt.Errorf("read twitter API admission time: %w", err)
	}
	if !now.Before(out.NotBefore) {
		if err := tx.QueryRow(ctx, `UPDATE twitter_api_request_gates
			SET next_allowed_at=clock_timestamp()+($2::bigint::text || ' microseconds')::interval
			WHERE account=$1 RETURNING next_allowed_at`, account, twitterAPIMicroseconds(interval)).Scan(&out.NotBefore); err != nil {
			return TwitterAPIAdmission{}, fmt.Errorf("consume twitter API admission: %w", err)
		}
		out.Admitted = true
	}
	if err := tx.Commit(ctx); err != nil {
		return TwitterAPIAdmission{}, fmt.Errorf("commit twitter API admission: %w", err)
	}
	return out, nil
}

// DelayTwitterAPIAccount extends a shared provider hold from database time.
// A shorter response hint cannot erase an existing hold, including one set by
// another worker. Neither credentials nor account fingerprints enter errors.
func (p *Pool) DelayTwitterAPIAccount(ctx context.Context, account string, delay time.Duration) error {
	if err := validateTwitterAPIGate(account, delay); err != nil {
		return err
	}
	if p == nil || p.Pool == nil {
		return fmt.Errorf("twitter API admission pool is required")
	}
	_, err := p.Exec(ctx, `INSERT INTO twitter_api_request_gates (account, next_allowed_at)
		VALUES ($1, clock_timestamp()+($2::bigint::text || ' microseconds')::interval)
		ON CONFLICT (account) DO UPDATE SET next_allowed_at=GREATEST(
			twitter_api_request_gates.next_allowed_at,
			clock_timestamp()+($2::bigint::text || ' microseconds')::interval)`, account, twitterAPIMicroseconds(delay))
	if err != nil {
		return fmt.Errorf("extend twitter API account hold: %w", err)
	}
	return nil
}

// validateTwitterAPIGate rejects aliases that could accidentally split one
// key's allowance; callers supply its canonical lowercase SHA-256 fingerprint.
func validateTwitterAPIGate(account string, duration time.Duration) error {
	if len(account) != 64 || duration <= 0 {
		return fmt.Errorf("twitter API admission requires a SHA-256 account and positive duration")
	}
	for _, char := range account {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return fmt.Errorf("twitter API admission requires a SHA-256 account and positive duration")
		}
	}
	return nil
}

// twitterAPIMicroseconds rounds upward without overflowing time.Duration or
// allowing PostgreSQL's timestamp precision to shorten a positive interval.
func twitterAPIMicroseconds(duration time.Duration) int64 {
	micros := duration.Microseconds()
	if duration%time.Microsecond != 0 {
		micros++
	}
	return micros
}
