// Package app wires the bot together: it prepares the authorized user, feeds
// Telegram updates to the conversation handler and works the jobs that send
// replies, expire pending actions and reversals and refresh what is stored about games.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/JoaoVictorVM/ludy/backend/internal/browsing"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/conversation"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/outbox"
	"github.com/JoaoVictorVM/ludy/backend/internal/pending"
	"github.com/JoaoVictorVM/ludy/backend/internal/registration"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Config holds the settings the app needs at runtime.
type Config struct {
	// AuthorizedTelegramID is the only Telegram account the bot answers.
	AuthorizedTelegramID int64
	// Timezone is the IANA time zone of the authorized user.
	Timezone string
	// PendingActionTTL is how long the user has to approve a pending action.
	PendingActionTTL time.Duration
	// ReversalTTL is how long the user can undo what an interaction saved.
	ReversalTTL time.Duration
	// ManualJobs leaves jobs for tests to work, through apptest, instead of
	// working them in the background.
	ManualJobs bool
}

// jobStopTimeout is how long a job in progress may take to finish after a
// stop signal before it is canceled, staying below the 10 seconds Docker
// waits before killing.
const jobStopTimeout = 5 * time.Second

// refreshInterval is how often games to refresh from the catalog are looked
// for, and so how long one waits after the catalog fails.
const refreshInterval = time.Hour

// App is the running bot.
type App struct {
	cfg       Config
	pool      *pgxpool.Pool
	transport telegram.Transport
	catalog   catalog.Catalog
	clock     clock.Clock
	log       *slog.Logger
	jobs      *river.Client[pgx.Tx]
}

// New builds an App.
func New(cfg Config, pool *pgxpool.Pool, transport telegram.Transport, games catalog.Catalog, c clock.Clock, log *slog.Logger) (*App, error) {
	riverCfg := &river.Config{Logger: log, SoftStopTimeout: jobStopTimeout}
	// A test clock also dates the jobs, so tests decide when a retry is due.
	if tg, ok := c.(rivertype.TimeGenerator); ok {
		riverCfg.Test.Time = tg
	}
	if !cfg.ManualJobs {
		workers := river.NewWorkers()
		river.AddWorker(workers, outbox.NewWorker(pool, transport, log))
		river.AddWorker(workers, pending.NewExpiryWorker(pool, transport, log))
		river.AddWorker(workers, diary.NewRefreshWorker(pool, games, c))
		riverCfg.Workers = workers
		riverCfg.Queues = map[string]river.QueueConfig{outbox.Queue: {MaxWorkers: 1}, diary.RefreshQueue: {MaxWorkers: 1}}
		riverCfg.PeriodicJobs = []*river.PeriodicJob{river.NewPeriodicJob(
			river.PeriodicInterval(refreshInterval),
			func() (river.JobArgs, *river.InsertOpts) { return diary.RefreshArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}, // the interval is only counted while running
		)}
	}
	jobs, err := river.NewClient(riverpgxv5.New(pool), riverCfg)
	if err != nil {
		return nil, fmt.Errorf("create job client: %w", err)
	}
	return &App{cfg: cfg, pool: pool, transport: transport, catalog: games, clock: c, log: log, jobs: jobs}, nil
}

// Run registers the authorized user and serves updates and jobs until ctx is
// canceled. It returns once the update and the jobs in progress have finished.
func (a *App) Run(ctx context.Context) error {
	if err := a.registerAuthorizedUser(ctx); err != nil {
		return err
	}
	if !a.cfg.ManualJobs {
		// Canceling ctx stops River too, after jobStopTimeout at most.
		if err := a.jobs.Start(ctx); err != nil {
			return fmt.Errorf("start jobs: %w", err)
		}
		defer func() { <-a.jobs.Stopped() }()
	}
	d := diary.New(a.catalog, a.clock)
	actions := pending.New(d, a.jobs, a.clock, a.cfg.PendingActionTTL, a.cfg.ReversalTTL)
	registrar := registration.New(a.catalog, d, actions, a.clock)
	h := conversation.NewHandler(a.cfg.AuthorizedTelegramID, a.pool, outbox.New(a.jobs, a.clock), a.transport, registrar, browsing.New(d), actions, a.clock, a.log)
	return a.transport.Run(ctx, h.Handle)
}

// registerAuthorizedUser creates the authorized user on first run. The
// configuration is the source of truth for the fields it sets.
func (a *App) registerAuthorizedUser(ctx context.Context) error {
	err := db.New(a.pool).UpsertAuthorizedUser(ctx, db.UpsertAuthorizedUserParams{
		TelegramUserID: a.cfg.AuthorizedTelegramID,
		Timezone:       a.cfg.Timezone,
		Now:            pgtype.Timestamptz{Time: a.clock.Now(), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("register authorized user: %w", err)
	}
	return nil
}
