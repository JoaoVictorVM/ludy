// Package telegramtest provides an in-memory Telegram transport for tests.
package telegramtest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Message is a message the bot sent, or what an edit turned it into.
type Message struct {
	ID       int64
	ChatID   int64
	Text     string
	ImageURL string
	Buttons  [][]telegram.Button
}

// Fake is a telegram.Transport whose updates are delivered by the test and
// whose sent messages, edits and answers to taps are captured.
type Fake struct {
	mu       sync.Mutex
	handler  telegram.Handler
	ready    chan struct{}
	once     sync.Once
	sent     []Message
	edited   []Message
	answered []string
	taps     map[int64]telegram.Update // delivered, by update ID
	fails    []error
	editErrs []error
}

// New returns a Fake transport.
func New() *Fake { return &Fake{ready: make(chan struct{}), taps: map[int64]telegram.Update{}} }

// Run registers h and blocks until ctx is canceled.
func (f *Fake) Run(ctx context.Context, h telegram.Handler) error {
	f.mu.Lock()
	f.handler = h
	f.mu.Unlock()
	f.once.Do(func() { close(f.ready) })
	<-ctx.Done()
	return nil
}

// FailSends makes the next sends fail with errs, one error per attempt.
func (f *Fake) FailSends(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails = append(f.fails, errs...)
}

// FailEdits makes the next removals of buttons fail with errs, one error per
// attempt.
func (f *Fake) FailEdits(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.editErrs = append(f.editErrs, errs...)
}

// Send records the message, unless FailSends made it fail.
func (f *Fake) Send(_ context.Context, chatID int64, m telegram.Message) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.fails) > 0 {
		err := f.fails[0]
		f.fails = f.fails[1:]
		return 0, err
	}
	id := int64(len(f.sent) + 1)
	f.sent = append(f.sent, Message{ID: id, ChatID: chatID, Text: m.Text, ImageURL: m.ImageURL, Buttons: m.Buttons})
	return id, nil
}

// Edit records the message as edited.
func (f *Fake) Edit(_ context.Context, chatID, messageID int64, m telegram.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.current(chatID, messageID); err != nil {
		return err
	}
	f.edited = append(f.edited, Message{ID: messageID, ChatID: chatID, Text: m.Text, ImageURL: m.ImageURL, Buttons: m.Buttons})
	return nil
}

// RemoveButtons records the message as edited to have no buttons, unless
// FailEdits made it fail.
func (f *Fake) RemoveButtons(_ context.Context, chatID, messageID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.editErrs) > 0 {
		err := f.editErrs[0]
		f.editErrs = f.editErrs[1:]
		return err
	}
	m, err := f.current(chatID, messageID)
	if err != nil {
		return err
	}
	m.Buttons = nil
	f.edited = append(f.edited, m)
	return nil
}

// AnswerTap records the answer to a tap.
func (f *Fake) AnswerTap(_ context.Context, tapID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answered = append(f.answered, tapID)
	return nil
}

// current returns a message as the chat shows it now, its last edit included.
// The caller holds f.mu.
func (f *Fake) current(chatID, messageID int64) (Message, error) {
	for _, messages := range [][]Message{f.edited, f.sent} {
		for _, m := range slices.Backward(messages) {
			if m.ChatID == chatID && m.ID == messageID {
				return m, nil
			}
		}
	}
	return Message{}, fmt.Errorf("%w: no message %d in chat %d", telegram.ErrRejected, messageID, chatID)
}

// Tap makes senderID tap the button labeled label of a message the bot sent to
// a private chat, and waits for the bot to handle it. It fails if the message
// does not show that button now. Tapping again with the same updateID is
// Telegram delivering the same tap twice, whatever the message shows by then.
func (f *Fake) Tap(ctx context.Context, updateID, senderID int64, m Message, label string) error {
	u, err := f.tapUpdate(updateID, senderID, m, label)
	if err != nil {
		return err
	}
	return f.Deliver(ctx, u)
}

func (f *Fake) tapUpdate(updateID, senderID int64, m Message, label string) (telegram.Update, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.taps[updateID]; ok {
		return u, nil
	}
	shown, err := f.current(m.ChatID, m.ID)
	if err != nil {
		return telegram.Update{}, err
	}
	for _, b := range slices.Concat(shown.Buttons...) {
		if b.Text == label {
			u := telegram.Update{
				ID: updateID, ChatID: m.ChatID, SenderID: senderID, Private: true,
				Tap: &telegram.Tap{ID: TapID(updateID), Data: b.Data, MessageID: m.ID},
			}
			f.taps[updateID] = u
			return u, nil
		}
	}
	return telegram.Update{}, fmt.Errorf("telegramtest: message %d has no button %q", m.ID, label)
}

// TapID returns the ID of the tap delivered in an update.
func TapID(updateID int64) string { return fmt.Sprintf("tap-%d", updateID) }

// Deliver hands u to the running handler and waits for it to finish. It
// blocks until Run has been called or ctx is canceled.
func (f *Fake) Deliver(ctx context.Context, u telegram.Update) error {
	select {
	case <-f.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	f.mu.Lock()
	h := f.handler
	f.mu.Unlock()
	if h == nil {
		return errors.New("telegramtest: transport not running")
	}
	return h(ctx, u)
}

// Running returns a channel closed once Run has started delivering updates.
func (f *Fake) Running() <-chan struct{} { return f.ready }

// Restore puts messages in the chats as if already sent, for a bot that
// restarts with a new Fake.
func (f *Fake) Restore(sent []Message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent...)
}

// Sent returns the messages sent so far.
func (f *Fake) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}

// Edited returns what each edit so far turned its message into.
func (f *Fake) Edited() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.edited...)
}

// Answered returns the ID of the tap of each answer so far.
func (f *Fake) Answered() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.answered...)
}
