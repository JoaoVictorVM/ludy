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

	"github.com/JoaoVictorVM/ludy/backend/internal/browsing"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/pending"
	"github.com/JoaoVictorVM/ludy/backend/internal/registration"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Greeting is the answer to /start.
const Greeting = "Oi! Eu sou o Ludy, seu diário de jogos. Envie /registrar para anotar um jogo que você tem, quer comprar, quer jogar ou está jogando, /jogos para ver sua biblioteca ou /ajuda para ver os comandos."

// Help is the answer to /ajuda.
const Help = "Comandos disponíveis:\n/start - mostra a saudação\n/registrar - registra algo sobre um jogo; pode vir com o título, como /registrar Hades\n/jogos - mostra sua biblioteca por filtros e os detalhes de cada jogo, de onde dá para excluir registros e vincular à IGDB os manuais\n/estatisticas - mostra os números do seu histórico e o que falta neles\n/ajuda - mostra esta lista"

// NotUnderstood is the answer to free text and unknown commands.
const NotUnderstood = "Ainda não entendo essa mensagem. Envie /ajuda para ver o que já sei fazer."

// Outbox stores replies to send after the transaction that writes them commits.
type Outbox interface {
	Add(ctx context.Context, tx pgx.Tx, chatID, updateID int64, m telegram.Message) error
}

// TapAnswerer tells Telegram that a tap was handled.
type TapAnswerer interface {
	AnswerTap(ctx context.Context, tapID string) error
}

// answerTapTimeout bounds the answer to a tap, which holds up the next updates.
// It fits in the time the bot has to finish an update when stopping.
const answerTapTimeout = 5 * time.Second

// Handler answers updates from the authorized account and ignores everyone else.
type Handler struct {
	authorizedID int64
	pool         *pgxpool.Pool
	outbox       Outbox
	taps         TapAnswerer
	registration *registration.Workflow
	browser      *browsing.Browser
	pending      *pending.Actions
	clock        clock.Clock
	log          *slog.Logger
}

// NewHandler returns a Handler serving only authorizedID.
func NewHandler(authorizedID int64, pool *pgxpool.Pool, outbox Outbox, taps TapAnswerer, r *registration.Workflow, b *browsing.Browser, p *pending.Actions, c clock.Clock, log *slog.Logger) *Handler {
	return &Handler{authorizedID: authorizedID, pool: pool, outbox: outbox, taps: taps, registration: r, browser: b, pending: p, clock: c, log: log}
}

// Handle processes one update, at most once: an update Telegram delivers again
// is discarded. Every tap from the authorized account is answered, even when it
// is repeated or fails, so that its button does not stay loading.
func (h *Handler) Handle(ctx context.Context, u telegram.Update) error {
	if !h.authorized(u) {
		// Metadata only: the content of strangers' messages is never logged or stored.
		h.log.Info("ignored update from unauthorized sender", "update_id", u.ID, "sender_id", u.SenderID, "private", u.Private)
		return nil
	}
	if u.Tap != nil {
		defer h.answerTap(ctx, u)
	}

	// Everything an update writes, its reply included, goes in this
	// transaction, so that an update is recorded as processed if and only if its
	// effects are stored.
	repeated := false
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		recorded, err := db.New(tx).RecordProcessedUpdate(ctx, db.RecordProcessedUpdateParams{
			UpdateID:   u.ID,
			ReceivedAt: pgtype.Timestamptz{Time: h.clock.Now(), Valid: true},
		})
		if err != nil {
			return err
		}
		if recorded == 0 {
			repeated = true
			return nil
		}
		reply, err := h.reply(ctx, tx, u)
		if err != nil {
			return err
		}
		return h.outbox.Add(ctx, tx, u.ChatID, u.ID, reply)
	})
	if err != nil {
		return fmt.Errorf("process update: %w", err)
	}
	if repeated {
		h.log.Info("discarded repeated update", "update_id", u.ID)
	}
	return nil
}

// answerTap answers the tap in u. A failure is only logged: it must not change
// the outcome of the update, and the button stops loading by itself after a
// while.
func (h *Handler) answerTap(ctx context.Context, u telegram.Update) {
	ctx, cancel := context.WithTimeout(ctx, answerTapTimeout)
	defer cancel()
	if err := h.taps.AnswerTap(ctx, u.Tap.ID); err != nil {
		h.log.Warn("could not answer a tap", "update_id", u.ID, "error", err)
	}
}

// reply does what a message or tap from the authorized account asks and returns
// the answer, with a button to undo what it saved.
func (h *Handler) reply(ctx context.Context, tx pgx.Tx, u telegram.Update) (telegram.Message, error) {
	user, err := db.New(tx).GetUserByTelegramID(ctx, u.SenderID)
	if err != nil {
		return telegram.Message{}, fmt.Errorf("find user: %w", err)
	}
	location, err := time.LoadLocation(user.Timezone)
	if err != nil {
		return telegram.Message{}, fmt.Errorf("load time zone: %w", err)
	}
	in := diary.Interaction{UserID: user.ID, UpdateID: u.ID, Location: location}
	m, err := h.answer(ctx, tx, in, u)
	if err != nil {
		return telegram.Message{}, err
	}
	return h.pending.OfferReversal(ctx, tx, in, m)
}

// answer is reply without the button to undo.
func (h *Handler) answer(ctx context.Context, tx pgx.Tx, in diary.Interaction, u telegram.Update) (telegram.Message, error) {
	if u.Tap != nil {
		switch {
		case strings.HasPrefix(u.Tap.Data, browsing.Prefix):
			return h.browser.Tap(ctx, tx, in, u.Tap.Data)
		case strings.HasPrefix(u.Tap.Data, pending.Prefix):
			return h.pending.Tap(ctx, tx, in, u.Tap.Data)
		}
		return h.registration.Tap(ctx, tx, in, u.Tap.Data)
	}
	switch name, argument := command(u.Text); name {
	case "/start":
		return telegram.Message{Text: Greeting}, nil
	case "/ajuda":
		return telegram.Message{Text: Help}, nil
	case "/registrar":
		return h.registration.Start(ctx, tx, in, argument)
	case "/jogos":
		return h.browser.Menu(), nil
	case "/estatisticas":
		return h.browser.Statistics(ctx, tx, in)
	case "":
		if strings.TrimSpace(u.Text) == "" {
			break // not a text message
		}
		if m, ok, err := h.registration.Text(ctx, tx, in, u.Text); err != nil || ok {
			return m, err
		}
	}
	return telegram.Message{Text: NotUnderstood}, nil
}

// authorized reports whether u comes from the authorized account in a private
// chat. Messages from groups are ignored even when the authorized account sends
// them, so the bot never answers where others can read.
func (h *Handler) authorized(u telegram.Update) bool {
	return u.Private && u.SenderID == h.authorizedID && u.ChatID == u.SenderID
}

// command returns the bot command at the start of text, without a "@botname"
// suffix, and the text after it. The name is "" when text is not a command.
func command(text string) (name, argument string) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return "", ""
	}
	name, _, _ = strings.Cut(fields[0], "@")
	return strings.ToLower(name), strings.Join(fields[1:], " ")
}
