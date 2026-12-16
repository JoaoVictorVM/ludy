// Package app wires the bot together: it prepares the authorized user and
// feeds Telegram updates to the conversation handler.
package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/conversation"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Config holds the settings the app needs at runtime.
type Config struct {
	// AuthorizedTelegramID is the only Telegram account the bot answers.
	AuthorizedTelegramID int64
	// Timezone is the IANA time zone of the authorized user.
	Timezone string
}

// App is the running bot.
type App struct {
	cfg       Config
	pool      *pgxpool.Pool
	transport telegram.Transport
	clock     clock.Clock
	log       *slog.Logger
}

// New builds an App.
func New(cfg Config, pool *pgxpool.Pool, transport telegram.Transport, c clock.Clock, log *slog.Logger) *App {
	return &App{cfg: cfg, pool: pool, transport: transport, clock: c, log: log}
}

// Run registers the authorized user and serves updates until ctx is canceled.
func (a *App) Run(ctx context.Context) error {
	if err := a.registerAuthorizedUser(ctx); err != nil {
		return err
	}
	h := conversation.NewHandler(a.cfg.AuthorizedTelegramID, a.pool, a.transport, a.clock, a.log)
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
