package admin_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/admin"
)

func TestUnknownCommandShowsTheAvailableOnes(t *testing.T) {
	for _, args := range [][]string{nil, {"setup", "extra"}, {"migrate"}, {"migrate", "down"}, {"migrate", "up", "extra"}} {
		err := admin.Run(context.Background(), args, func(string) string { return "" }, strings.NewReader(""), io.Discard)
		if err == nil || !strings.Contains(err.Error(), "migrate up") || !strings.Contains(err.Error(), "migrate status") {
			t.Errorf("admin %v: error = %v, want the list of commands", args, err)
		}
	}
}

func TestMissingDatabaseURLIsNamed(t *testing.T) {
	err := admin.Run(context.Background(), []string{"migrate", "status"}, func(string) string { return "" }, strings.NewReader(""), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "LUDY_DATABASE_URL is required") {
		t.Errorf("error = %v, want LUDY_DATABASE_URL named", err)
	}
}
