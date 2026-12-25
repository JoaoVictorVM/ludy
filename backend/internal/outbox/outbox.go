// Package outbox holds the messages waiting to be sent to Telegram. A message
// is stored in the same transaction as the change it answers and sent later by
// a job, which tries again when Telegram fails for a while.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// Queue is the River queue of the delivery jobs. It must have a single worker:
// then the messages of a chat go out in order, and never twice at once.
const Queue = "outbox"

// MaxAttempts bounds how many times a delivery job runs. With River's backoff
// the last attempt comes some hours after the first. Delivery is at least
// once: a message is deleted after it is sent, so a failure in between sends it
// again.
const MaxAttempts = 10

// Args is the job that sends the pending messages of a chat.
type Args struct {
	ChatID int64 `json:"chat_id"`
}

// Kind identifies the job in River.
func (Args) Kind() string { return "outbox_delivery" }

// InsertOpts puts the job in its queue with its attempt limit.
func (Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: Queue, MaxAttempts: MaxAttempts}
}

// Outbox stores messages to send.
type Outbox struct {
	jobs  *river.Client[pgx.Tx]
	clock clock.Clock
}

// New returns an Outbox that schedules its deliveries with jobs.
func New(jobs *river.Client[pgx.Tx], c clock.Clock) *Outbox {
	return &Outbox{jobs: jobs, clock: c}
}

// Add stores m, which answers an update of chatID, in tx and schedules its delivery. Nothing is
// sent if tx rolls back. A text too long for a message goes in several, the image
// with the first and the buttons with the last.
func (o *Outbox) Add(ctx context.Context, tx pgx.Tx, chatID, updateID int64, m telegram.Message) error {
	var buttons []byte
	if len(m.Buttons) > 0 {
		var err error
		if buttons, err = json.Marshal(m.Buttons); err != nil {
			return fmt.Errorf("encode buttons: %w", err)
		}
	}
	texts := split(m.Text)
	for i, text := range texts {
		part := db.AddOutboxMessageParams{
			ChatID: chatID, UpdateID: pgtype.Int8{Int64: updateID, Valid: true}, Text: text, CreatedAt: pgtype.Timestamptz{Time: o.clock.Now(), Valid: true},
		}
		if i == 0 {
			part.ImageUrl = pgtype.Text{String: m.ImageURL, Valid: m.ImageURL != ""}
		}
		if i == len(texts)-1 {
			part.Buttons = buttons
		}
		if err := db.New(tx).AddOutboxMessage(ctx, part); err != nil {
			return fmt.Errorf("store outbox message: %w", err)
		}
	}
	if _, err := o.jobs.InsertTx(ctx, tx, Args{ChatID: chatID}, nil); err != nil {
		return fmt.Errorf("schedule outbox delivery: %w", err)
	}
	return nil
}

// Sender sends messages to Telegram.
type Sender interface {
	Send(ctx context.Context, chatID int64, m telegram.Message) (int64, error)
}

// Worker sends the pending messages of a chat, oldest first.
type Worker struct {
	river.WorkerDefaults[Args]

	pool   *pgxpool.Pool
	sender Sender
	log    *slog.Logger
}

// NewWorker returns a Worker sending through sender.
func NewWorker(pool *pgxpool.Pool, sender Sender, log *slog.Logger) *Worker {
	return &Worker{pool: pool, sender: sender, log: log}
}

// Work sends every pending message of the chat. A failed send stops the job,
// keeping that message and the newer ones for the next attempt; on the job's
// last attempt the failing message is dropped instead. Each message
// is deleted once sent, so another job for the same chat finds less to send.
// A message Telegram refuses is dropped, since sending it again would fail
// again. The rest of a text sent in several goes with it, so that no buttons
// arrive without what they are about.
func (w *Worker) Work(ctx context.Context, job *river.Job[Args]) error {
	q := db.New(w.pool)
	for {
		msg, err := q.NextOutboxMessage(ctx, job.Args.ChatID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read outbox: %w", err)
		}
		m := telegram.Message{Text: msg.Text, ImageURL: msg.ImageUrl.String}
		if msg.Buttons != nil {
			if err := json.Unmarshal(msg.Buttons, &m.Buttons); err != nil {
				return fmt.Errorf("read buttons of outbox message %d: %w", msg.ID, err)
			}
		}
		messageID, sendErr := w.sender.Send(ctx, msg.ChatID, m)
		lastAttempt := job.Attempt >= job.MaxAttempts
		switch {
		case errors.Is(sendErr, telegram.ErrRejected):
			w.log.Error("telegram refused a message, dropping it", "outbox_message_id", msg.ID, "error", sendErr)
		case sendErr != nil && !lastAttempt:
			return fmt.Errorf("send outbox message %d: %w", msg.ID, sendErr)
		case sendErr != nil:
			// Newer messages keep their own jobs, so they are still tried.
			w.log.Error("giving up on a message after the last attempt", "outbox_message_id", msg.ID, "error", sendErr)
		}
		err = pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			q := db.New(tx)
			if sendErr == nil && msg.Buttons != nil && msg.UpdateID.Valid {
				if err := q.SetPendingActionMessage(ctx, db.SetPendingActionMessageParams{
					UpdateID: msg.UpdateID.Int64, MessageID: pgtype.Int8{Int64: messageID, Valid: true},
				}); err != nil {
					return err
				}
			}
			if sendErr != nil && msg.UpdateID.Valid {
				return q.DeleteOutboxMessagesOfUpdate(ctx, msg.UpdateID)
			}
			return q.DeleteOutboxMessage(ctx, msg.ID)
		})
		if err != nil {
			return fmt.Errorf("finish outbox message %d: %w", msg.ID, err)
		}
		if sendErr != nil && lastAttempt {
			return fmt.Errorf("send outbox message %d: %w", msg.ID, sendErr)
		}
	}
}
