// Package conversation is the entry point for every Telegram update: it decides
// whether the update may be served and answers it.
package conversation

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Greeting is the answer to /start.
const Greeting = "Oi! Eu sou o Ludy, seu diário de jogos. Ainda estou em construção: em breve você vai poder registrar seus jogos por aqui."

// Help is the answer to /ajuda.
const Help = "Comandos disponíveis:\n/start - mostra a saudação\n/ajuda - mostra esta lista"

// NotUnderstood is the answer to free text and unknown commands.
const NotUnderstood = "Ainda não entendo essa mensagem. Envie /ajuda para ver o que já sei fazer."

// sendTimeout bounds how long a reply is retried, since the next updates wait
// for it.
const sendTimeout = time.Minute

// Sender sends messages to Telegram.
type Sender interface {
	Send(ctx context.Context, chatID int64, text string) error
}

// Handler answers updates from the authorized account and ignores everyone else.
type Handler struct {
	authorizedID int64
	pool         *pgxpool.Pool
	sender       Sender
	clock        clock.Clock
	log          *slog.Logger
}

// NewHandler returns a Handler serving only authorizedID.
func NewHandler(authorizedID int64, pool *pgxpool.Pool, sender Sender, c clock.Clock, log *slog.Logger) *Handler {
	return &Handler{authorizedID: authorizedID, pool: pool, sender: sender, clock: c, log: log}
}

// Handle processes one update, at most once: an update Telegram delivers again
// is discarded.
func (h *Handler) Handle(ctx context.Context, u telegram.Update) error {
	if !h.authorized(u) {
		// Metadata only: the content of strangers' messages is never logged or stored.
		h.log.Info("ignored update from unauthorized sender", "update_id", u.ID, "sender_id", u.SenderID, "private", u.Private)
		return nil
	}

	var reply string
	// Everything an update writes goes in this transaction, so that an update
	// is recorded as processed if and only if its effects are stored.
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		recorded, err := db.New(tx).RecordProcessedUpdate(ctx, db.RecordProcessedUpdateParams{
			UpdateID:   u.ID,
			ReceivedAt: pgtype.Timestamptz{Time: h.clock.Now(), Valid: true},
		})
		if err != nil || recorded == 0 {
			return err
		}
		reply = answer(u.Text)
		return nil
	})
	if err != nil {
		return fmt.Errorf("process update: %w", err)
	}
	if reply == "" {
		h.log.Info("discarded repeated update", "update_id", u.ID)
		return nil
	}

	// Sent after the commit: a send that keeps failing loses the reply but never
	// repeats the processing.
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := telegram.Retry(ctx, h.log, func(ctx context.Context) error {
		return h.sender.Send(ctx, u.ChatID, reply)
	}); err != nil {
		return fmt.Errorf("send reply: %w", err)
	}
	return nil
}

// answer returns the reply to a message from the authorized account.
func answer(text string) string {
	switch command(text) {
	case "/start":
		return Greeting
	case "/ajuda":
		return Help
	default:
		return NotUnderstood
	}
}

// authorized reports whether u comes from the authorized account in a private
// chat. Messages from groups are ignored even when the authorized account sends
// them, so the bot never answers where others can read.
func (h *Handler) authorized(u telegram.Update) bool {
	return u.Private && u.SenderID == h.authorizedID && u.ChatID == u.SenderID
}

// command returns the bot command at the start of text, without a "@botname"
// suffix, or "" when text is not a command.
func command(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return ""
	}
	name, _, _ := strings.Cut(fields[0], "@")
	return strings.ToLower(name)
}
