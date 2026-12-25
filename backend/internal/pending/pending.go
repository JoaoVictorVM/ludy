// Package pending holds the operations that only run once the user approves
// them. Each is stored with a fingerprint of what the user was shown, runs at
// most once and expires.
package pending

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// Prefix starts the data of every button about pending actions.
const Prefix = "pending:"

// What the buttons do, followed in their data by the arguments.
const (
	buttonDelete  = "delete"  // the record's kind, the game's ID, the record's ID
	buttonApprove = "approve" // the action's ID
	buttonCancel  = "cancel"  // the action's ID
)

// operationDeletion is the operation of an action whose arguments are a
// diary.Target.
const operationDeletion = "deletion"

// The states of an action.
const (
	statusPending  = "pending"
	statusConsumed = "consumed"
	statusCanceled = "canceled"
	statusExpired  = "expired"
	statusReplaced = "replaced"
)

// finishedReplies answer a tap on the buttons of an action that is no longer pending.
var finishedReplies = map[string]string{
	statusConsumed: "Essa exclusão já foi feita. Nada mais mudou.",
	statusCanceled: "Essa exclusão já tinha sido cancelada. Nada mudou.",
	statusExpired:  "O prazo para aprovar essa exclusão expirou. Nada foi excluído.",
	statusReplaced: "Essa exclusão foi substituída, porque o registro mudou. Nada foi excluído agora.",
}

// Actions prepares pending actions and runs those approved. Its methods work in
// the caller's transaction.
type Actions struct {
	diary *diary.Diary
	jobs  *river.Client[pgx.Tx]
	clock clock.Clock
	ttl   time.Duration
}

// New returns the Actions on d, which expire after ttl with jobs.
func New(d *diary.Diary, jobs *river.Client[pgx.Tx], c clock.Clock, ttl time.Duration) *Actions {
	return &Actions{diary: d, jobs: jobs, clock: c, ttl: ttl}
}

// DeletionData returns the data of a button that prepares the deletion of t.
func DeletionData(t diary.Target) string {
	return fmt.Sprintf("%s%s:%s:%d:%d", Prefix, buttonDelete, t.Kind, t.GameID, t.ID)
}

// Tap handles a tap on a button whose data starts with Prefix and returns the
// reply to the user.
func (a *Actions) Tap(ctx context.Context, tx pgx.Tx, in diary.Interaction, data string) (telegram.Message, error) {
	parts := strings.Split(strings.TrimPrefix(data, Prefix), ":")
	valid := true
	number := func(typed string) int64 {
		n, err := strconv.ParseInt(typed, 10, 64)
		valid = valid && err == nil
		return n
	}
	switch {
	case parts[0] == buttonDelete && len(parts) == 4:
		target := diary.Target{Kind: diary.RecordKind(parts[1]), GameID: number(parts[2]), ID: number(parts[3])}
		if valid {
			return a.prepareDeletion(ctx, tx, in, target, "")
		}
	case (parts[0] == buttonApprove || parts[0] == buttonCancel) && len(parts) == 2:
		id := number(parts[1])
		if valid {
			return a.decide(ctx, tx, in, id, parts[0] == buttonApprove)
		}
	}
	return stale(), nil
}

func stale() telegram.Message {
	return telegram.Message{Text: "Esses botões não valem mais. Envie /jogos para começar de novo."}
}

func noRecord() telegram.Message {
	return telegram.Message{Text: "Esse registro não existe mais. Nada foi excluído agora."}
}

// prepareDeletion stores the deletion of target as a pending action and asks to
// approve it, after intro.
func (a *Actions) prepareDeletion(ctx context.Context, tx pgx.Tx, in diary.Interaction, target diary.Target, intro string) (telegram.Message, error) {
	plan, err := a.diary.PlanDeletion(ctx, tx, in, target)
	if errors.Is(err, diary.ErrNoRecord) {
		return noRecord(), nil
	}
	if err != nil {
		return telegram.Message{}, err
	}
	fingerprint, err := plan.Fingerprint()
	if err != nil {
		return telegram.Message{}, err
	}
	arguments, err := json.Marshal(target)
	if err != nil {
		return telegram.Message{}, fmt.Errorf("encode target: %w", err)
	}
	now := a.clock.Now()
	expiresAt := now.Add(a.ttl)
	id, err := db.New(tx).CreatePendingAction(ctx, db.CreatePendingActionParams{
		UserID:      in.UserID,
		UpdateID:    in.UpdateID,
		Operation:   operationDeletion,
		Arguments:   arguments,
		Fingerprint: fingerprint,
		Now:         pgtype.Timestamptz{Time: now, Valid: true},
		ExpiresAt:   pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return telegram.Message{}, fmt.Errorf("store pending action: %w", err)
	}
	if _, err := a.jobs.InsertTx(ctx, tx, ExpiryArgs{ActionID: id}, &river.InsertOpts{ScheduledAt: expiresAt}); err != nil {
		return telegram.Message{}, fmt.Errorf("schedule expiry: %w", err)
	}
	button := func(text, action string) []telegram.Button {
		return []telegram.Button{{Text: text, Data: fmt.Sprintf("%s%s:%d", Prefix, action, id)}}
	}
	return telegram.Message{
		Text:    intro + wording.ToDelete(plan),
		Buttons: [][]telegram.Button{button("Aprovar exclusão", buttonApprove), button("Cancelar", buttonCancel)},
	}, nil
}

// decide approves or cancels the action with the given ID, if it still can be.
func (a *Actions) decide(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64, approved bool) (telegram.Message, error) {
	q := db.New(tx)
	action, err := q.LockPendingAction(ctx, db.LockPendingActionParams{ID: id, UserID: in.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return stale(), nil
	}
	if err != nil {
		return telegram.Message{}, fmt.Errorf("load pending action: %w", err)
	}
	if action.Status != statusPending {
		return telegram.Message{Text: finishedReplies[action.Status]}, nil
	}
	if !a.clock.Now().Before(action.ExpiresAt.Time) { // its job has not run yet
		return telegram.Message{Text: finishedReplies[statusExpired]}, nil
	}
	finish := func(status string) error {
		if err := q.SetPendingActionStatus(ctx, db.SetPendingActionStatusParams{ID: id, Status: status}); err != nil {
			return fmt.Errorf("finish pending action: %w", err)
		}
		return nil
	}
	if !approved {
		return telegram.Message{Text: "Exclusão cancelada. Nada foi excluído."}, finish(statusCanceled)
	}

	var target diary.Target
	if err := json.Unmarshal(action.Arguments, &target); err != nil {
		return telegram.Message{}, fmt.Errorf("read target: %w", err)
	}
	plan, err := a.diary.PlanDeletion(ctx, tx, in, target)
	if errors.Is(err, diary.ErrNoRecord) {
		return noRecord(), finish(statusReplaced)
	}
	if err != nil {
		return telegram.Message{}, err
	}
	fingerprint, err := plan.Fingerprint()
	if err != nil {
		return telegram.Message{}, err
	}
	if fingerprint != action.Fingerprint {
		if err := finish(statusReplaced); err != nil {
			return telegram.Message{}, err
		}
		return a.prepareDeletion(ctx, tx, in, target, "O registro mudou desde que mostrei a exclusão, então nada foi excluído. Confira de novo.\n\n")
	}

	if err := a.diary.Delete(ctx, tx, in, plan); err != nil {
		return telegram.Message{}, err
	}
	// A registration in progress would fail on what no longer exists.
	if target.Kind == diary.RecordEntry || target.Kind == diary.RecordPlaythrough {
		if err := q.DeleteWorkflowSessionAboutGame(ctx, db.DeleteWorkflowSessionAboutGameParams{UserID: in.UserID, GameID: target.GameID}); err != nil {
			return telegram.Message{}, fmt.Errorf("end workflow about the game: %w", err)
		}
	}
	return telegram.Message{Text: wording.Deleted(plan)}, finish(statusConsumed)
}
