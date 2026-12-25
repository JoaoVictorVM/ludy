//go:build integration

package admin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/admin"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/storagetest"
)

func TestMigrationsAreAppliedOnceAndTheirStateIsShown(t *testing.T) {
	url := storagetest.NewEmpty(t).Config().ConnString()
	// Only the database is configured: the admin must work without Telegram.
	env := map[string]string{"LUDY_DATABASE_URL": url}
	run := func(args ...string) string {
		t.Helper()
		var out strings.Builder
		if err := admin.Run(context.Background(), args, func(name string) string { return env[name] }, strings.NewReader(""), &out); err != nil {
			t.Fatalf("admin %v: %v", args, err)
		}
		return out.String()
	}

	before := run("migrate", "status")
	if !strings.Contains(before, "00001_create_users.sql") || !strings.Contains(before, "pending  ") || strings.Contains(before, "applied") {
		t.Errorf("status of an empty database = %q, want every migration pending", before)
	}

	applied := run("migrate", "up")
	if !strings.Contains(applied, "applied") || strings.Contains(applied, "pending  ") {
		t.Errorf("after applying, state = %q, want every migration applied", applied)
	}
	if status := run("migrate", "status"); status != applied {
		t.Errorf("status = %q, want the state shown after applying %q", status, applied)
	}

	// The state includes when each migration was applied.
	if again := run("migrate", "up"); again != applied {
		t.Errorf("applying again changed the state from %q to %q", applied, again)
	}
}
