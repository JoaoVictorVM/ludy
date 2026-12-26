// Package pending holds the operations that only run once the user approves
// them. Each is stored with a fingerprint of what the user was shown, runs at
// most once and expires. Reversals, which undo what an interaction saved, are
// stored with them: a tap runs one at once, but it becomes a deletion to approve
// when something depends on what it removes.
package pending

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	buttonUndo    = "undo"    // the action's ID
)

// The operations.
const (
	operationDeletion = "deletion"
	operationReversal = "reversal"
)

// arguments tell what an action is about.
type arguments struct {
	// Target is the record to delete.
	*diary.Target
	// Undo is the update of the interaction to undo, when there is no Target.
	Undo int64 `json:"undo,omitempty"`
}

// The states of an action.
const (
	statusPending  = "pending"
	statusConsumed = "consumed"
	statusCanceled = "canceled"
	statusExpired  = "expired"
	statusReplaced = "replaced"
)

// finishedReplies answer a tap on the buttons of an action that is no longer pending.
var finishedReplies = map[string]map[string]string{
	operationDeletion: {
		statusConsumed: "Essa exclusão já foi feita. Nada mais mudou.",
		statusCanceled: "Essa exclusão já tinha sido cancelada. Nada mudou.",
		statusExpired:  "O prazo para aprovar essa exclusão expirou. Nada foi excluído.",
		statusReplaced: "Essa exclusão foi substituída, porque o registro mudou. Nada foi excluído agora.",
	},
	operationReversal: {
		statusConsumed: "Isso já foi desfeito. Nada mais mudou.",
		statusExpired:  "O prazo para desfazer isso expirou. Nada mudou.",
	},
}

// Actions prepares pending actions and runs those approved. Its methods work in
// the caller's transaction.
type Actions struct {
	diary *diary.Diary
	jobs  *river.Client[pgx.Tx]
	clock clock.Clock
	// How long the user has to approve a deletion and to undo an interaction.
	deletionTTL, reversalTTL time.Duration
}

// New returns the Actions on d, which expire with jobs: deletions after
// deletionTTL and reversals after reversalTTL.
func New(d *diary.Diary, jobs *river.Client[pgx.Tx], c clock.Clock, deletionTTL, reversalTTL time.Duration) *Actions {
	return &Actions{diary: d, jobs: jobs, clock: c, deletionTTL: deletionTTL, reversalTTL: reversalTTL}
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
			return a.prepareDeletion(ctx, tx, in, arguments{Target: &target}, "")
		}
	case (parts[0] == buttonApprove || parts[0] == buttonCancel) && len(parts) == 2:
		id := number(parts[1])
		if valid {
			return a.decide(ctx, tx, in, id, parts[0] == buttonApprove)
		}
	case parts[0] == buttonUndo && len(parts) == 2:
		id := number(parts[1])
		if valid {
			return a.undo(ctx, tx, in, id)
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

// button returns a row with the button that does action to the pending action
// with the given ID.
func button(text, action string, id int64) []telegram.Button {
	return []telegram.Button{{Text: text, Data: fmt.Sprintf("%s%s:%d", Prefix, action, id)}}
}

// plan returns what the action args are about does now.
func (a *Actions) plan(ctx context.Context, tx pgx.Tx, in diary.Interaction, args arguments) (diary.Deletion, error) {
	if args.Target != nil {
		return a.diary.PlanDeletion(ctx, tx, in, *args.Target)
	}
	return a.diary.PlanReversal(ctx, tx, in, args.Undo)
}

// store stores an action and schedules its expiry. It returns its ID.
func (a *Actions) store(ctx context.Context, tx pgx.Tx, in diary.Interaction, operation string, args arguments, fingerprint string, ttl time.Duration) (int64, error) {
	encoded, err := json.Marshal(args)
	if err != nil {
		return 0, fmt.Errorf("encode arguments: %w", err)
	}
	now := a.clock.Now()
	expiresAt := now.Add(ttl)
	id, err := db.New(tx).CreatePendingAction(ctx, db.CreatePendingActionParams{
		UserID:      in.UserID,
		UpdateID:    in.UpdateID,
		Operation:   operation,
		Arguments:   encoded,
		Fingerprint: fingerprint,
		Now:         pgtype.Timestamptz{Time: now, Valid: true},
		ExpiresAt:   pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return 0, fmt.Errorf("store pending action: %w", err)
	}
	if _, err := a.jobs.InsertTx(ctx, tx, ExpiryArgs{ActionID: id}, &river.InsertOpts{ScheduledAt: expiresAt}); err != nil {
		return 0, fmt.Errorf("schedule expiry: %w", err)
	}
	return id, nil
}

// prepareDeletion stores the deletion args tell as a pending action and asks to
// approve it, after intro.
func (a *Actions) prepareDeletion(ctx context.Context, tx pgx.Tx, in diary.Interaction, args arguments, intro string) (telegram.Message, error) {
	plan, err := a.plan(ctx, tx, in, args)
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
	id, err := a.store(ctx, tx, in, operationDeletion, args, fingerprint, a.deletionTTL)
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{
		Text:    intro + wording.ToDelete(plan),
		Buttons: [][]telegram.Button{button("Aprovar exclusão", buttonApprove, id), button("Cancelar", buttonCancel, id)},
	}, nil
}

// open returns the arguments and the fingerprint of the action with the given ID
// or, when it is no longer pending, the reply that refuses it. The action does not
// change until the end of the transaction.
func (a *Actions) open(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64, operation string) (args arguments, fingerprint, refusal string, err error) {
	action, err := db.New(tx).LockPendingAction(ctx, db.LockPendingActionParams{ID: id, UserID: in.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && action.Operation != operation {
		return arguments{}, "", stale().Text, nil
	}
	if err != nil {
		return arguments{}, "", "", fmt.Errorf("load pending action: %w", err)
	}
	if action.Status != statusPending {
		return arguments{}, "", finishedReplies[operation][action.Status], nil
	}
	if !a.clock.Now().Before(action.ExpiresAt.Time) { // its job has not run yet
		return arguments{}, "", finishedReplies[operation][statusExpired], nil
	}
	if err := json.Unmarshal(action.Arguments, &args); err != nil {
		return arguments{}, "", "", fmt.Errorf("read arguments: %w", err)
	}
	return args, action.Fingerprint, "", nil
}

func finish(ctx context.Context, tx pgx.Tx, id int64, status string) error {
	if err := db.New(tx).SetPendingActionStatus(ctx, db.SetPendingActionStatusParams{ID: id, Status: status}); err != nil {
		return fmt.Errorf("finish pending action: %w", err)
	}
	return nil
}

// decide approves or cancels the deletion with the given ID, if it still can be.
func (a *Actions) decide(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64, approved bool) (telegram.Message, error) {
	args, approvedFingerprint, refusal, err := a.open(ctx, tx, in, id, operationDeletion)
	if err != nil || refusal != "" {
		return telegram.Message{Text: refusal}, err
	}
	if !approved {
		return telegram.Message{Text: "Exclusão cancelada. Nada foi excluído."}, finish(ctx, tx, id, statusCanceled)
	}
	plan, err := a.plan(ctx, tx, in, args)
	// A reversal may have only states left to restore, which is not a deletion.
	if errors.Is(err, diary.ErrNoRecord) || err == nil && len(plan.Records) == 0 {
		return noRecord(), finish(ctx, tx, id, statusReplaced)
	}
	if errors.Is(err, diary.ErrOpenPlaythrough) {
		return otherOpen(), finish(ctx, tx, id, statusReplaced)
	}
	if err != nil {
		return telegram.Message{}, err
	}
	fingerprint, err := plan.Fingerprint()
	if err != nil {
		return telegram.Message{}, err
	}
	if fingerprint != approvedFingerprint {
		if err := finish(ctx, tx, id, statusReplaced); err != nil {
			return telegram.Message{}, err
		}
		return a.prepareDeletion(ctx, tx, in, args, "O registro mudou desde que mostrei a exclusão, então nada foi excluído. Confira de novo.\n\n")
	}
	if err := a.run(ctx, tx, in, plan); err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: wording.Deleted(plan)}, finish(ctx, tx, id, statusConsumed)
}

// run does what plan tells. It ends a registration in progress about the game
// that would fail on what no longer exists or is in another state.
func (a *Actions) run(ctx context.Context, tx pgx.Tx, in diary.Interaction, plan diary.Deletion) error {
	if err := a.diary.Delete(ctx, tx, in, plan); err != nil {
		return err
	}
	if !slices.ContainsFunc(slices.Concat(plan.Records, plan.Restored), func(r diary.Record) bool {
		return r.Kind == diary.RecordEntry || r.Kind == diary.RecordPlaythrough
	}) {
		return nil
	}
	if err := db.New(tx).DeleteWorkflowSessionAboutGame(ctx, db.DeleteWorkflowSessionAboutGameParams{UserID: in.UserID, GameID: plan.Game.ID}); err != nil {
		return fmt.Errorf("end workflow about the game: %w", err)
	}
	return nil
}
