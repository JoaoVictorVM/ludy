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
	// SenderUsername is the sender's unique username, without "@"; may be empty.
	SenderUsername string
	// SenderName is the name the sender chose. It is not unique and can hold any
	// character.
	SenderName string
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
	// Run delivers updates to h until ctx is canceled. It then lets the update in
	// progress finish before returning, with a context that is still usable.
	Run(ctx context.Context, h Handler) error
	// Send makes one attempt to send a text message to a chat; the outbox tries
	// again after temporary failures. A refused message returns ErrRejected.
	Send(ctx context.Context, chatID int64, text string) error
}
