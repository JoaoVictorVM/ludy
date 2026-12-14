package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// BotAPI is the real Transport: long polling against the Telegram Bot API.
type BotAPI struct {
	bot *bot.Bot
	log *slog.Logger

	mu      sync.Mutex
	handler Handler
}

// NewBotAPI connects to Telegram with token and checks that the token is valid.
func NewBotAPI(token string, log *slog.Logger) (*BotAPI, error) {
	t := &BotAPI{log: log}
	b, err := bot.New(token,
		bot.WithDefaultHandler(t.dispatch),
		// One worker and synchronous handlers: updates are handled one at a
		// time, in the order Telegram sent them.
		bot.WithWorkers(1),
		bot.WithNotAsyncHandlers(),
		bot.WithAllowedUpdates(bot.AllowedUpdates{models.AllowedUpdateMessage}),
		bot.WithCheckInitTimeout(15*time.Second),
		bot.WithErrorsHandler(func(err error) {
			log.Warn("telegram polling error", "error", err)
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to telegram: %w", err)
	}
	t.bot = b
	return t, nil
}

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
		ID:       raw.ID,
		ChatID:   m.Chat.ID,
		SenderID: m.From.ID,
		Private:  m.Chat.Type == models.ChatTypePrivate,
		Text:     m.Text,
	}, true
}
