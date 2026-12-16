package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// BotAPI is the real Transport: long polling against the Telegram Bot API.
type BotAPI struct {
	bot      *bot.Bot
	username string
	log      *slog.Logger
	// onConflict is called when another program is receiving the same updates.
	onConflict func()

	mu      sync.Mutex
	handler Handler
}

// ServerURL is the address of the official Bot API server.
const ServerURL = "https://api.telegram.org"

// shutdownGrace is how long the update in progress may take to finish after a
// stop signal. It stays below the 10 seconds Docker waits before killing.
const shutdownGrace = 8 * time.Second

// NewBotAPI connects to Telegram with token and checks that the token is valid,
// retrying temporary failures until ctx is done.
func NewBotAPI(ctx context.Context, token string, log *slog.Logger) (*BotAPI, error) {
	return NewBotAPIAt(ctx, ServerURL, token, log)
}

// NewBotAPIAt is NewBotAPI against another server that speaks the Bot API.
func NewBotAPIAt(ctx context.Context, serverURL, token string, log *slog.Logger) (*BotAPI, error) {
	t := &BotAPI{log: log}
	b, err := bot.New(token,
		bot.WithServerURL(serverURL),
		bot.WithDefaultHandler(t.dispatch),
		// One worker and synchronous handlers: updates are handled one at a
		// time, in the order Telegram sent them.
		bot.WithWorkers(1),
		bot.WithNotAsyncHandlers(),
		bot.WithAllowedUpdates(bot.AllowedUpdates{models.AllowedUpdateMessage}),
		bot.WithShutdownGrace(shutdownGrace),
		bot.WithSkipGetMe(), // checked below, with retries
		bot.WithErrorsHandler(func(err error) {
			log.Warn("telegram polling error", "error", err)
			if t.onConflict != nil && errors.Is(err, bot.ErrorConflict) {
				t.onConflict()
			}
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to telegram: %w", err)
	}
	if err := Retry(ctx, log, func(ctx context.Context) error {
		me, err := b.GetMe(ctx)
		if err == nil {
			t.username = me.Username
		}
		return markRejected(err)
	}); err != nil {
		return nil, fmt.Errorf("connect to telegram: %w", err)
	}
	t.bot = b
	return t, nil
}

// Username returns the bot's username, without "@".
func (t *BotAPI) Username() string { return t.username }

// OnConflict makes Run call f whenever Telegram refuses to deliver updates
// because another program is receiving them. Set it before calling Run, which
// keeps trying.
func (t *BotAPI) OnConflict(f func()) { t.onConflict = f }

// Run delivers updates to h until ctx is canceled.
func (t *BotAPI) Run(ctx context.Context, h Handler) error {
	if h == nil {
		return errors.New("telegram: nil handler")
	}
	t.mu.Lock()
	t.handler = h
	t.mu.Unlock()
	t.bot.Start(ctx)
	return ctx.Err()
}

// Send sends a plain-text message to a chat.
func (t *BotAPI) Send(ctx context.Context, chatID int64, text string) error {
	_, err := t.bot.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text})
	return markRejected(err)
}

// markRejected adds ErrRejected to the errors that repeating a request cannot fix.
func markRejected(err error) error {
	for _, permanent := range []error{bot.ErrorBadRequest, bot.ErrorUnauthorized, bot.ErrorForbidden, bot.ErrorNotFound} {
		if errors.Is(err, permanent) {
			return fmt.Errorf("%w: %w", ErrRejected, err)
		}
	}
	return err
}

func (t *BotAPI) dispatch(ctx context.Context, _ *bot.Bot, raw *models.Update) {
	u, ok := fromModel(raw)
	if !ok {
		return
	}
	t.mu.Lock()
	h := t.handler
	t.mu.Unlock()
	if err := h(ctx, u); err != nil {
		t.log.Error("handle update", "update_id", u.ID, "error", err)
	}
}

// fromModel reduces a Telegram update to an Update. Updates without a message
// or without a sender are not for Ludy.
func fromModel(raw *models.Update) (Update, bool) {
	if raw == nil || raw.Message == nil || raw.Message.From == nil {
		return Update{}, false
	}
	m := raw.Message
	return Update{
		ID:             raw.ID,
		ChatID:         m.Chat.ID,
		SenderID:       m.From.ID,
		SenderUsername: m.From.Username,
		SenderName:     strings.TrimSpace(m.From.FirstName + " " + m.From.LastName),
		Private:        m.Chat.Type == models.ChatTypePrivate,
		Text:           m.Text,
	}, true
}
