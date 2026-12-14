// Package apptest runs the whole bot against a fake Telegram transport, a fake
// clock and an isolated database. It is the main test seam of the backend: an
// update goes in, and tests observe the messages sent and the database state.
package apptest

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoaoVictorVM/ludy/backend/internal/app"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/storagetest"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram/telegramtest"
)

// AuthorizedID is the Telegram account authorized by default in tests.
const AuthorizedID int64 = 1001

// Bot is a running bot under test.
type Bot struct {
	Telegram *telegramtest.Fake
	Clock    *clock.Fake
	Pool     *pgxpool.Pool
	Queries  *db.Queries
	Config   app.Config

	ctx context.Context
}

// Option customizes the bot under test.
type Option func(*app.Config)

// WithTimezone sets the configured time zone.
func WithTimezone(tz string) Option { return func(c *app.Config) { c.Timezone = tz } }

// Start runs the bot on a fresh database until the test ends.
func Start(t *testing.T, opts ...Option) *Bot {
	t.Helper()
	return StartWithPool(t, storagetest.New(t), opts...)
}

// StartWithPool runs the bot on an existing database, for example to simulate
// a restart with different configuration.
func StartWithPool(t *testing.T, pool *pgxpool.Pool, opts ...Option) *Bot {
	t.Helper()
	cfg := app.Config{AuthorizedTelegramID: AuthorizedID, Timezone: "America/Sao_Paulo"}
	for _, o := range opts {
		o(&cfg)
	}
	fake := telegramtest.New()
	clk := clock.NewFake(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := app.New(cfg, pool, fake, clk, log)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("bot stopped with error: %v", err)
		}
	}
	t.Cleanup(stop)

	// Startup work (such as registering the authorized user) finishes before
	// the bot serves updates, so wait for that before the test acts.
	select {
	case <-fake.Running():
	case err := <-done:
		stopped = true
		t.Fatalf("bot failed to start: %v", err)
	}

	return &Bot{Telegram: fake, Clock: clk, Pool: pool, Queries: db.New(pool), Config: cfg, ctx: ctx}
}

// Send delivers an update and waits until the bot has handled it.
func (b *Bot) Send(t *testing.T, u telegram.Update) {
	t.Helper()
	if err := b.Telegram.Deliver(b.ctx, u); err != nil {
		t.Fatalf("handle update %d: %v", u.ID, err)
	}
}

// Sent returns the messages the bot has sent.
func (b *Bot) Sent() []telegramtest.Message { return b.Telegram.Sent() }

// PrivateMessage builds an update for a one-to-one chat with the bot.
func PrivateMessage(updateID, senderID int64, text string) telegram.Update {
	return telegram.Update{ID: updateID, ChatID: senderID, SenderID: senderID, Private: true, Text: text}
}
