// Package apptest runs the whole bot against a fake Telegram transport, a fake
// clock and an isolated database. It is the main test seam of the backend: an
// update goes in, and tests observe the messages sent and the database state.
// Jobs run only when the test asks, at the fake clock's time.
package apptest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertest"

	"github.com/JoaoVictorVM/ludy/backend/internal/app"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog/catalogtest"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/outbox"
	"github.com/JoaoVictorVM/ludy/backend/internal/pending"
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
	Catalog  *catalogtest.Fake
	Clock    *clock.Fake
	Pool     *pgxpool.Pool
	Queries  *db.Queries
	Config   app.Config
	Log      *Log

	ctx       context.Context
	stop      func()
	jobs      *rivertest.Worker[outbox.Args, pgx.Tx]
	expiry    *rivertest.Worker[pending.ExpiryArgs, pgx.Tx]
	refresh   *rivertest.Worker[diary.RefreshArgs, pgx.Tx]
	jobClient *river.Client[pgx.Tx]
}

// Log holds what the bot has logged.
type Log struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// Option customizes the bot under test.
type Option func(*app.Config)

// WithTimezone sets the configured time zone.
func WithTimezone(tz string) Option { return func(c *app.Config) { c.Timezone = tz } }

// WithJobsRunning lets the bot work jobs by itself, in real time, as it does in
// production. Tests then wait for the results instead of calling RunDueJobs.
func WithJobsRunning() Option { return func(c *app.Config) { c.ManualJobs = false } }

// Start runs the bot on a fresh database until the test ends.
func Start(t *testing.T, opts ...Option) *Bot {
	t.Helper()
	return StartWithPool(t, storagetest.New(t), opts...)
}

// StartWithPool runs the bot on an existing database, for example to simulate
// a restart with different configuration.
func StartWithPool(t *testing.T, pool *pgxpool.Pool, opts ...Option) *Bot {
	t.Helper()
	cfg := app.Config{AuthorizedTelegramID: AuthorizedID, Timezone: "America/Sao_Paulo", PendingActionTTL: 24 * time.Hour, ReversalTTL: 24 * time.Hour, ManualJobs: true}
	for _, o := range opts {
		o(&cfg)
	}
	fake := telegramtest.New()
	games := &catalogtest.Fake{}
	clk := clock.NewFake(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	logged := &Log{}
	log := slog.New(slog.NewTextHandler(logged, nil))
	a, err := app.New(cfg, pool, fake, games, clk, log)
	if err != nil {
		t.Fatalf("build bot: %v", err)
	}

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

	b := &Bot{Telegram: fake, Catalog: games, Clock: clk, Pool: pool, Queries: db.New(pool), Config: cfg, Log: logged, ctx: ctx, stop: stop}
	if cfg.ManualJobs {
		// The worker reads the fake clock, so retries are scheduled in fake time.
		riverCfg := &river.Config{Test: river.TestConfig{Time: clk}}
		b.jobs = rivertest.NewWorker(t, riverpgxv5.New(nil), riverCfg, outbox.NewWorker(pool, fake, log))
		b.expiry = rivertest.NewWorker(t, riverpgxv5.New(nil), riverCfg, pending.NewExpiryWorker(pool, fake, log))
		b.refresh = rivertest.NewWorker(t, riverpgxv5.New(nil), riverCfg, diary.NewRefreshWorker(pool, games, clk))
		if b.jobClient, err = river.NewClient(riverpgxv5.New(nil), riverCfg); err != nil {
			t.Fatalf("build job client: %v", err)
		}
	}
	return b
}

// Stop stops the bot and waits until it has stopped. Tests that do not call it
// have the bot stopped when they end.
func (b *Bot) Stop() { b.stop() }

// Send delivers an update, waits until the bot has handled it and then runs
// the jobs already due, such as sending the reply.
func (b *Bot) Send(t *testing.T, u telegram.Update) {
	t.Helper()
	if err := b.Telegram.Deliver(b.ctx, u); err != nil {
		t.Fatalf("handle update %d: %v", u.ID, err)
	}
	if b.jobs != nil {
		b.RunDueJobs(t)
	}
}

// Tap makes senderID tap a button of a message the bot sent, as
// telegramtest.Fake.Tap does, and then runs the jobs already due.
func (b *Bot) Tap(t *testing.T, updateID, senderID int64, m telegramtest.Message, label string) {
	t.Helper()
	if err := b.Telegram.Tap(b.ctx, updateID, senderID, m, label); err != nil {
		t.Fatalf("tap %q in update %d: %v", label, updateID, err)
	}
	if b.jobs != nil {
		b.RunDueJobs(t)
	}
}

// RunDueJobs works, one at a time, every job due at the fake clock's time,
// including retries that become due. A job that fails is scheduled again for
// later, as in production; advance the clock to make it due.
func (b *Bot) RunDueJobs(t *testing.T) {
	t.Helper()
	if b.jobs == nil {
		t.Fatal("RunDueJobs needs jobs worked manually; the bot was started WithJobsRunning")
	}
	ctx := context.Background()
	// Bounded so a job that keeps itself due fails the test instead of hanging it.
	for range 1000 {
		ran := false
		err := pgx.BeginFunc(ctx, b.Pool, func(tx pgx.Tx) error {
			var id int64
			err := tx.QueryRow(ctx, `SELECT id FROM river_job
				WHERE state IN ('available', 'scheduled', 'retryable') AND scheduled_at <= $1
				ORDER BY scheduled_at, id LIMIT 1`, b.Clock.Now()).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			job, err := b.jobClient.JobGetTx(ctx, tx, id)
			if err != nil {
				return err
			}
			ran = true
			// A failed job is an outcome under test, recorded in the job row; only
			// a failure to run it at all stops the test.
			work := b.jobs.WorkJob
			if job.Kind == (pending.ExpiryArgs{}).Kind() {
				work = b.expiry.WorkJob
			}
			if res, err := work(ctx, t, tx, job); res == nil {
				return fmt.Errorf("work job %d: %w", id, err)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("run due jobs: %v", err)
		}
		if !ran {
			return
		}
	}
	t.Fatal("jobs are still due after 1000 runs")
}

// RefreshCatalog works the periodic job that refreshes the games obtained from
// the catalog, which RunDueJobs leaves out.
func (b *Bot) RefreshCatalog(t *testing.T) {
	t.Helper()
	if b.refresh == nil {
		t.Fatal("RefreshCatalog needs jobs worked manually; the bot was started WithJobsRunning")
	}
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, b.Pool, func(tx pgx.Tx) error {
		_, err := b.refresh.Work(ctx, t, tx, diary.RefreshArgs{}, nil)
		return err
	})
	if err != nil {
		t.Fatalf("refresh catalog games: %v", err)
	}
}

// Sent returns the messages the bot has sent.
func (b *Bot) Sent() []telegramtest.Message { return b.Telegram.Sent() }

// PrivateMessage builds an update for a one-to-one chat with the bot.
func PrivateMessage(updateID, senderID int64, text string) telegram.Update {
	return telegram.Update{ID: updateID, ChatID: senderID, SenderID: senderID, Private: true, Text: text}
}
