// Firefox fleet admission serializes Docker capacity decisions across workers.
package pg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// firefoxAdmissionDB accepts either the worker pool or a dedicated connection.
type firefoxAdmissionDB interface {
	Begin(context.Context) (pgx.Tx, error)
}

// FirefoxAdmission binds a nonblocking admission attempt to a shared database.
// False with no error means another worker holds the network lock. The caller
// must keep the Docker check and start inside admit and honor cancellation.
func FirefoxAdmission(db firefoxAdmissionDB) func(context.Context, string, func() error) (bool, error) {
	return func(ctx context.Context, scope string, admit func() error) (acquired bool, err error) {
		if db == nil || scope == "" || admit == nil {
			return false, errors.New("pg.FirefoxAdmission: database, network scope and callback are required")
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		tx, err := db.Begin(ctx)
		if err != nil {
			return false, fmt.Errorf("pg.FirefoxAdmission: begin: %w", err)
		}
		// The transaction owns only the lock. Roll it back even on success,
		// without letting an already canceled caller strand the connection.
		defer func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if rollbackErr := tx.Rollback(cleanup); rollbackErr != nil {
				err = errors.Join(err, fmt.Errorf("pg.FirefoxAdmission: rollback: %w", rollbackErr))
			}
		}()

		// The two-int key space is disjoint from the application's bigint
		// locks. A scope hash collision can only serialize unrelated fleets.
		err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(
			hashtext('found-footy.firefox-fleet'), hashtext($1))`, scope).Scan(&acquired)
		if err != nil {
			return false, fmt.Errorf("pg.FirefoxAdmission: try lock: %w", err)
		}
		if err := ctx.Err(); err != nil || !acquired {
			return acquired, err
		}
		return true, admit()
	}
}
