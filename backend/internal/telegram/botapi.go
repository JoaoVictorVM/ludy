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
		bot.WithAllowedUpdates(bot.AllowedUpdates{models.AllowedUpdateMessage, models.AllowedUpdateCallbackQuery}),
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

// Send sends a message to a chat, its text without any formatting.
func (t *BotAPI) Send(ctx context.Context, chatID int64, m Message) (int64, error) {
	sent, err := t.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID, Text: m.Text, LinkPreviewOptions: imagePreview(m.ImageURL), ReplyMarkup: keyboard(m.Buttons),
	})
	if err != nil {
		return 0, markRejected(err)
	}
	return int64(sent.ID), nil
}

// Edit replaces the text and the buttons of a message.
func (t *BotAPI) Edit(ctx context.Context, chatID, messageID int64, m Message) error {
	_, err := t.bot.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID: chatID, MessageID: int(messageID), Text: m.Text, LinkPreviewOptions: imagePreview(m.ImageURL), ReplyMarkup: keyboard(m.Buttons),
	})
	return markRejected(err)
}

// RemoveButtons removes the buttons of a message.
func (t *BotAPI) RemoveButtons(ctx context.Context, chatID, messageID int64) error {
	_, err := t.bot.EditMessageReplyMarkup(ctx, &bot.EditMessageReplyMarkupParams{ChatID: chatID, MessageID: int(messageID)})
	return markRejected(err)
}

// AnswerTap answers the callback query of a tap.
func (t *BotAPI) AnswerTap(ctx context.Context, tapID string) error {
	_, err := t.bot.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: tapID})
	return markRejected(err)
}

// imagePreview shows an image as the preview of a link the text does not have. As
// the caption of a photo, the text would have a quarter of the space. It returns
// nil without an image.
func imagePreview(url string) *models.LinkPreviewOptions {
	if url == "" {
		return nil
	}
	yes := true
	return &models.LinkPreviewOptions{URL: &url, PreferLargeMedia: &yes, ShowAboveText: &yes}
}

// keyboard returns the inline keyboard with buttons, or nil without any.
func keyboard(buttons [][]Button) models.ReplyMarkup {
	if len(buttons) == 0 {
		return nil
	}
	rows := make([][]models.InlineKeyboardButton, len(buttons))
	for i, row := range buttons {
		for _, b := range row {
			rows[i] = append(rows[i], models.InlineKeyboardButton{Text: b.Text, CallbackData: b.Data})
		}
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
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
	switch {
	case raw == nil:
		return Update{}, false
	case raw.CallbackQuery != nil:
		return fromCallbackQuery(raw.ID, raw.CallbackQuery)
	case raw.Message == nil || raw.Message.From == nil:
		return Update{}, false
	}
	u := newUpdate(raw.ID, raw.Message.Chat, *raw.Message.From)
	u.Text = raw.Message.Text
	return u, true
}

// fromCallbackQuery reduces a tap to an Update. Only messages sent through
// inline mode, which Ludy does not use, come without the message tapped.
func fromCallbackQuery(updateID int64, q *models.CallbackQuery) (Update, bool) {
	var chat models.Chat
	var messageID int
	switch {
	case q.Message.Message != nil:
		chat, messageID = q.Message.Message.Chat, q.Message.Message.ID
	case q.Message.InaccessibleMessage != nil: // too old
		chat, messageID = q.Message.InaccessibleMessage.Chat, q.Message.InaccessibleMessage.MessageID
	default:
		return Update{}, false
	}
	u := newUpdate(updateID, chat, q.From)
	u.Tap = &Tap{ID: q.ID, Data: q.Data, MessageID: int64(messageID)}
	return u, true
}

func newUpdate(id int64, chat models.Chat, from models.User) Update {
	return Update{
		ID:             id,
		ChatID:         chat.ID,
		SenderID:       from.ID,
		SenderUsername: from.Username,
		SenderName:     strings.TrimSpace(from.FirstName + " " + from.LastName),
		Private:        chat.Type == models.ChatTypePrivate,
	}
}
