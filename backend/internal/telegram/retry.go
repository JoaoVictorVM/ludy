package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-telegram/bot"
)

// ErrRejected marks a request Telegram understood and refused, such as one with
// an invalid token. Repeating it would fail again.
var ErrRejected = errors.New("rejected by telegram")

const (
	firstRetryDelay = 100 * time.Millisecond
	maxRetryDelay   = 5 * time.Second
	// attemptTimeout keeps a hung connection from using up all the time to retry.
	attemptTimeout = 15 * time.Second
)

// Retry calls fn until it succeeds or ctx is done, waiting longer after each
// failure or as long as Telegram asks. It gives up at once when Telegram rejects
// the request.
func Retry(ctx context.Context, log *slog.Logger, fn func(context.Context) error) error {
	for delay := firstRetryDelay; ; delay = min(2*delay, maxRetryDelay) {
		attempt, cancel := context.WithTimeout(ctx, attemptTimeout)
		err := fn(attempt)
		cancel()
		if err == nil {
			return nil
		}
		if errors.Is(err, ErrRejected) {
			return err
		}
		wait := delay
		var limited *bot.TooManyRequestsError
		if errors.As(err, &limited) {
			wait = max(wait, time.Duration(limited.RetryAfter)*time.Second)
		}
		log.Warn("telegram request failed, retrying", "error", err, "wait", wait.String())
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w, last failure: %w", ctx.Err(), err)
		case <-time.After(wait):
		}
	}
}
