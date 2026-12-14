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
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/config"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("bot stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	transport, err := telegram.NewBotAPI(cfg.TelegramToken, log)
	if err != nil {
		return err
	}

	log.Info("bot started", "timezone", cfg.Timezone)
	a := app.New(app.Config{
		AuthorizedTelegramID: cfg.AuthorizedTelegramID,
		Timezone:             cfg.Timezone,
	}, pool, transport, clock.Real{}, log)
	if err := a.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	log.Info("bot stopped")
	return nil
}
