// Package admin implements the maintenance commands of the Ludy installation.
package admin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoaoVictorVM/ludy/backend/internal/config"
	"github.com/JoaoVictorVM/ludy/backend/internal/setup"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

const usage = `usage: ludy-admin <command>

commands:
  setup           create the .env file by answering a few questions
  migrate up      apply the pending database migrations and show their state
  migrate status  show which database migrations are applied`

// Run executes the command in args, writing its result to out. Commands that ask
// questions read the answers from in.
func Run(ctx context.Context, args []string, getenv func(string) string, in io.Reader, out io.Writer) error {
	command := strings.Join(args, " ")
	if command == "setup" {
		return setup.Run(ctx, setup.Config{
			In:             in,
			Out:            out,
			EnvFile:        ".env",
			TelegramURL:    telegram.ServerURL,
			ConnectTimeout: 30 * time.Second,
			MessageTimeout: 2 * time.Minute,
		})
	}
	if command != "migrate up" && command != "migrate status" {
		return errors.New(usage)
	}

	url, err := config.LoadDatabaseURL(getenv)
	if err != nil {
		return err
	}
	pool, err := storage.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	if command == "migrate up" {
		if err := storage.Migrate(ctx, pool); err != nil {
			return err
		}
	}
	return printMigrations(ctx, pool, out)
}

func printMigrations(ctx context.Context, pool *pgxpool.Pool, out io.Writer) error {
	migrations, err := storage.MigrationStatus(ctx, pool)
	if err != nil {
		return err
	}
	for _, m := range migrations {
		line := fmt.Sprintf("%-8s %s", m.State, path.Base(m.Source.Path))
		if !m.AppliedAt.IsZero() {
			line += " at " + m.AppliedAt.UTC().Format(time.RFC3339Nano)
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}
