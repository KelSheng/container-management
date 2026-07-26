//go:build integration

package postgres_test

// Integration suite for the postgres repository implementations.
//
// These tests spin up a real, throwaway Postgres via testcontainers-go and
// run the actual migration SQL against it, so they exercise the real driver,
// SQL, and constraints instead of a mock. They are gated behind the
// "integration" build tag because they need a working Docker daemon:
//
//	go test -tags=integration ./internal/repository/postgres/...
//
// First-time setup: this package depends on testcontainers-go, which is not
// yet in go.mod/go.sum. Run once, with network access to the Go module proxy:
//
//	go get github.com/testcontainers/testcontainers-go@latest
//	go get github.com/testcontainers/testcontainers-go/modules/postgres@latest
//	go mod tidy

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tc "github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()

	container, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("container_mgmt_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tc.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		panic("start postgres container: " + err.Error())
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			panic("terminate postgres container: " + err.Error())
		}
	}()

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic("get connection string: " + err.Error())
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		panic("connect to test postgres: " + err.Error())
	}
	defer pool.Close()

	if err := applyMigrations(ctx, pool); err != nil {
		panic("apply migrations: " + err.Error())
	}

	testPool = pool
	os.Exit(m.Run())
}

// applyMigrations runs the project's actual up-migrations against the test
// database so the integration suite exercises the real schema, not a copy.
func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	for _, name := range []string{"0001_init.up.sql", "0002_jobs.up.sql"} {
		sql, err := os.ReadFile(migrationPath(name))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return err
		}
	}
	return nil
}

func migrationPath(name string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	// this file lives at internal/repository/postgres/testmain_test.go
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "migrations", name)
}

// truncateAll clears every table between tests so each test starts from a
// clean database without paying the cost of a fresh container per test.
func truncateAll(t *testing.T) {
	t.Helper()
	_, err := testPool.Exec(context.Background(),
		"TRUNCATE TABLE jobs, container_events, containers, files, users RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncateAll: %v", err)
	}
}
