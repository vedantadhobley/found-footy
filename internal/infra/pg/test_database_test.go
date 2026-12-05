// The pg integration suite shares a disposable server, never a test database.
package pg_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var testServer *tcpostgres.PostgresContainer
var testServerURL = sync.OnceValues(startTestServer)

// startTestServer initializes the untouched template on first use only. Unit
// tests and test enumeration must not require Docker.
func startTestServer() (*url.URL, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var err error
	testServer, err = tcpostgres.Run(ctx, "pgvector/pgvector:pg16",
		tcpostgres.WithDatabase("ff_template"),
		tcpostgres.WithUsername("ffuser"),
		tcpostgres.WithPassword("ffpass"),
		tcpostgres.WithInitScripts("schema.sql"),
		tcpostgres.BasicWaitStrategies(),
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) { h.Memory = 512 << 20 }),
		testcontainers.WithCmd("postgres", "-c", "shared_buffers=64MB", "-c", "work_mem=4MB", "-c", "maintenance_work_mem=64MB"),
	)
	if err != nil {
		return nil, err
	}
	dsn, err := testServer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, err
	}
	return url.Parse(dsn)
}

// TestMain releases the package-owned container even when an assertion fails.
func TestMain(m *testing.M) {
	code := m.Run()
	if testServer != nil {
		if err := testcontainers.TerminateContainer(testServer); err != nil {
			fmt.Fprintln(os.Stderr, "terminate test postgres:", err)
			code = 1
		}
	}
	os.Exit(code)
}

// runTestPostgres clones the schema, seed rows and extensions into a separate
// database. Tests can commit, roll back, migrate and drop tables independently.
func runTestPostgres(ctx context.Context, t *testing.T) string {
	t.Helper()
	base, err := testServerURL()
	if err != nil {
		t.Fatalf("start test postgres: %v", err)
	}
	u := *base
	u.Path = "/postgres" // Never hold an open session on the template.
	admin, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	name := "ff_" + uuid.NewString()
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident+" TEMPLATE ff_template"); err != nil {
		t.Fatalf("clone test database: %v", err)
	}
	t.Cleanup(func() {
		// The test's own deadline may have expired. Pools registered after this
		// cleanup close first; a leaked connection should fail the test.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+ident); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})
	u.Path = "/" + name
	return u.String()
}

// TestDatabaseCloneIsolation guards the property that makes sharing a server
// safe even for tests that commit schema changes.
func TestDatabaseCloneIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires disposable Postgres")
	}
	ctx := t.Context()
	for range 2 {
		dsn := runTestPostgres(ctx, t)
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Exec(ctx, "CREATE TABLE isolated_probe (id integer)")
		closeErr := conn.Close(ctx)
		if err != nil || closeErr != nil {
			t.Fatalf("independent committed schema: exec=%v close=%v", err, closeErr)
		}
	}
}
