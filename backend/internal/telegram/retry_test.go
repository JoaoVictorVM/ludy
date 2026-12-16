package telegram_test

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

func TestHungRequestIsAbandonedAndRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		hung := false
		err := telegram.Retry(ctx, slog.New(slog.DiscardHandler), func(ctx context.Context) error {
			if !hung {
				hung = true
				<-ctx.Done()
			}
			return ctx.Err()
		})
		if err != nil {
			t.Errorf("gave up after a hung request: %v", err)
		}
	})
}
