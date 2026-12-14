// Package telegram isolates the Telegram Bot API behind a small transport
// interface. No other package depends on the Telegram client library.
package telegram

import "context"

// Update is an incoming Telegram message, reduced to what Ludy uses.
type Update struct {
	// ID is Telegram's update_id.
	ID int64
	// ChatID identifies the chat the message was sent in.
	ChatID int64
	// SenderID identifies the Telegram account that sent the message.
	SenderID int64
	// Private reports whether the message came from a one-to-one chat with the bot.
	Private bool
	// Text is the message text; empty for non-text messages.
	Text string
}

// Handler processes one update. Updates are delivered one at a time, in the
// order Telegram sent them.
type Handler func(ctx context.Context, u Update) error

// Transport receives updates and sends messages.
type Transport interface {
	// Run delivers updates to h until ctx is canceled.
	Run(ctx context.Context, h Handler) error
	// Send sends a text message to a chat.
	Send(ctx context.Context, chatID int64, text string) error
}
