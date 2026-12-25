// Package telegram isolates the Telegram Bot API behind a small transport
// interface. No other package depends on the Telegram client library.
package telegram

import "context"

// Update is an incoming Telegram message or a tap on a button, reduced to what
// Ludy uses.
type Update struct {
	// ID is Telegram's update_id.
	ID int64
	// ChatID identifies the chat of the message sent, or of the one tapped.
	ChatID int64
	// SenderID identifies the Telegram account that sent the message or tapped.
	SenderID int64
	// SenderUsername is the sender's unique username, without "@"; may be empty.
	SenderUsername string
	// SenderName is the name the sender chose. It is not unique and can hold any
	// character.
	SenderName string
	// Private reports whether the chat is a one-to-one chat with the bot.
	Private bool
	// Text is the message text; empty for non-text messages and taps.
	Text string
	// Tap is set when the update is a tap on a button instead of a message.
	Tap *Tap
}

// Tap is a tap on a button of a message the bot sent.
type Tap struct {
	// ID identifies the tap in AnswerTap.
	ID string
	// Data is the data of the button tapped.
	Data string
	// MessageID identifies the message with the button, in the update's chat.
	MessageID int64
}

// Message is a text message from the bot.
type Message struct {
	Text string
	// ImageURL is the address of an image shown above the text; may be empty.
	// The message is sent even if Telegram cannot get the image.
	ImageURL string
	// Buttons are the rows of buttons shown below the text; may be empty.
	Buttons [][]Button
}

// Button is a button below a message. The outbox stores it as JSON.
type Button struct {
	// Text is the label the user sees.
	Text string `json:"text"`
	// Data comes back in the tap. Telegram takes from 1 to 64 bytes.
	Data string `json:"data"`
}

// Handler processes one update. Updates are delivered one at a time, in the
// order Telegram sent them.
type Handler func(ctx context.Context, u Update) error

// Transport receives updates, sends and edits messages and answers taps. The
// requests are attempted once, and one Telegram refuses returns ErrRejected.
type Transport interface {
	// Run delivers updates to h until ctx is canceled. It then lets the update in
	// progress finish before returning, with a context that is still usable.
	Run(ctx context.Context, h Handler) error
	// Send sends a message to a chat and returns the message's ID. The outbox
	// tries again after temporary failures.
	Send(ctx context.Context, chatID int64, m Message) (int64, error)
	// Edit replaces the text and the buttons of a message the bot sent. Without
	// buttons in m, the message loses the ones it had.
	Edit(ctx context.Context, chatID, messageID int64, m Message) error
	// RemoveButtons removes the buttons of a message the bot sent, keeping its
	// text.
	RemoveButtons(ctx context.Context, chatID, messageID int64) error
	// AnswerTap tells Telegram the tap was handled, so that the button stops
	// showing as loading.
	AnswerTap(ctx context.Context, tapID string) error
}
