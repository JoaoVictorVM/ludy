// Package storagetest creates isolated PostgreSQL databases for integration
// tests. Each call gets a brand-new database built by the migrations, so tests
// never touch personal data and never see each other's rows.
package storagetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage"
)

// EnvAdminURL names the variable holding a connection URL to a disposable
// PostgreSQL server where test databases may be created and dropped.
const EnvAdminURL = "LUDY_TEST_DATABASE_URL"

// New returns a pool connected to a fresh, fully migrated database that is
// dropped when the test ends.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool := NewEmpty(t)
	if err := storage.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return pool
}

// NewEmpty is New without the migrations applied.
func NewEmpty(t testing.TB) *pgxpool.Pool {
	t.Helper()
	adminURL := os.Getenv(EnvAdminURL)
	if adminURL == "" {
		t.Fatalf("%s is not set; run integration tests with `make test-integration`", EnvAdminURL)
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })

	name := "ludy_test_" + randomSuffix(t)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse %s: %v", EnvAdminURL, err)
	}
	u.Path = "/" + name

	pool, err := storage.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func randomSuffix(t testing.TB) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random suffix: %v", err)
	}
	return hex.EncodeToString(b)
}
