// Command ludy-bot runs the Ludy Telegram bot.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/JoaoVictorVM/ludy/backend/internal/app"
	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/config"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// Being told to stop, even while still starting, is not a failure.
	if err := run(log); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("bot stopped", "error", err)
		os.Exit(1)
	}
	log.Info("bot stopped")
}

func run(log *slog.Logger) error {
	signaled, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// NotifyContext cancels with the signal as the cause, which network calls
	// return instead of context.Canceled. A plain cancellation is recognized by
	// the code that tells stopping from failing.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	context.AfterFunc(signaled, cancel)

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	pool, err := storage.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		return err
	}

	transport, err := telegram.NewBotAPI(ctx, cfg.TelegramToken, log)
	if err != nil {
		return err
	}

	var games catalog.Catalog = catalog.Unconfigured{}
	if cfg.IGDBClientID != "" {
		games = catalog.NewIGDB(cfg.IGDBClientID, cfg.IGDBClientSecret, log)
	}

	log.Info("bot started", "timezone", cfg.Timezone, "igdb_configured", cfg.IGDBClientID != "")
	a, err := app.New(app.Config{
		AuthorizedTelegramID: cfg.AuthorizedTelegramID,
		Timezone:             cfg.Timezone,
		PendingActionTTL:     cfg.PendingActionTTL,
		ReversalTTL:          cfg.ReversalTTL,
	}, pool, transport, games, clock.Real{}, log)
	if err != nil {
		return err
	}
	return a.Run(ctx)
}
