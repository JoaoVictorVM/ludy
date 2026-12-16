// Package telegramtest provides an in-memory Telegram transport for tests.
package telegramtest

import (
	"context"
	"errors"
	"sync"

	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Message is a message the bot sent through the fake transport.
type Message struct {
	ChatID int64
	Text   string
}

// Fake is a telegram.Transport whose updates are delivered by the test and
// whose sent messages are captured.
type Fake struct {
	mu      sync.Mutex
	handler telegram.Handler
	ready   chan struct{}
	once    sync.Once
	sent    []Message
	fails   []error
}

// New returns a Fake transport.
func New() *Fake { return &Fake{ready: make(chan struct{})} }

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

// Send records the message, unless FailSends made it fail.
func (f *Fake) Send(_ context.Context, chatID int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.fails) > 0 {
		err := f.fails[0]
		f.fails = f.fails[1:]
		return err
	}
	f.sent = append(f.sent, Message{ChatID: chatID, Text: text})
	return nil
}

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

// Sent returns the messages sent so far.
func (f *Fake) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}
