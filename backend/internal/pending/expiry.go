package pending

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/JoaoVictorVM/ludy/backend/internal/outbox"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// ExpiryArgs is the job that expires an action at its deadline.
type ExpiryArgs struct {
	ActionID int64 `json:"action_id"`
}

// Kind identifies the job in River.
func (ExpiryArgs) Kind() string { return "pending_action_expiry" }

// InsertOpts puts the job in the queue of the deliveries, whose single worker
// sends the message of the action before it is edited.
func (ExpiryArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: outbox.Queue, MaxAttempts: outbox.MaxAttempts}
}

// snooze is how long to wait for a message whose delivery is being tried again.
const snooze = 10 * time.Minute

// Editor edits messages in Telegram.
type Editor interface {
	RemoveButtons(ctx context.Context, chatID, messageID int64) error
}

// ExpiryWorker does the expiry job.
type ExpiryWorker struct {
	river.WorkerDefaults[ExpiryArgs]

	pool   *pgxpool.Pool
	editor Editor
	log    *slog.Logger
}

// NewExpiryWorker returns an ExpiryWorker editing messages through editor.
func NewExpiryWorker(pool *pgxpool.Pool, editor Editor, log *slog.Logger) *ExpiryWorker {
	return &ExpiryWorker{pool: pool, editor: editor, log: log}
}

// Work marks the action as expired, if it is still pending, and removes the
// buttons of its message, once it is sent. When only the latter fails, the next
// attempt does it.
func (w *ExpiryWorker) Work(ctx context.Context, job *river.Job[ExpiryArgs]) error {
	q := db.New(w.pool)
	id := job.Args.ActionID
	if err := q.ExpirePendingAction(ctx, id); err != nil {
		return fmt.Errorf("expire pending action %d: %w", id, err)
	}
	message, err := q.GetExpiredPendingActionMessage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find message of pending action %d: %w", id, err)
	}
	if message.Waiting {
		return river.JobSnooze(snooze)
	}
	if !message.MessageID.Valid {
		return nil
	}
	err = w.editor.RemoveButtons(ctx, message.ChatID, message.MessageID.Int64)
	if errors.Is(err, telegram.ErrRejected) { // such as a message the user deleted
		w.log.Warn("telegram refused to remove the buttons of an expired action", "pending_action_id", id, "error", err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("remove buttons of pending action %d: %w", id, err)
	}
	return nil
}
