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
	operationMerge    = "merge"
)

// arguments tell what an action is about.
type arguments struct {
	// Target is the record to delete.
	*diary.Target
	// Undo is the update of the interaction to undo, when there is no Target.
	Undo int64 `json:"undo,omitempty"`
	// Merge tells the entries to merge, only in a merge.
	Merge diary.MergeTarget `json:"merge,omitzero"`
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
	operationMerge: {
		statusConsumed: "Essa fusão já foi feita. Nada mais mudou.",
		statusCanceled: "Essa fusão já tinha sido cancelada. Nada mudou.",
		statusExpired:  "O prazo para aprovar essa fusão expirou. Nada mudou.",
		statusReplaced: "Essa fusão foi substituída, porque os registros mudaram. Nada mudou agora.",
	},
}

// Actions prepares pending actions and runs those approved. Its methods work in
// the caller's transaction.
type Actions struct {
	diary *diary.Diary
	jobs  *river.Client[pgx.Tx]
	clock clock.Clock
	// How long the user has to approve an action and to undo an interaction.
	approvalTTL, reversalTTL time.Duration
}

// New returns the Actions on d, which expire with jobs: those to approve after
// approvalTTL and reversals after reversalTTL.
func New(d *diary.Diary, jobs *river.Client[pgx.Tx], c clock.Clock, approvalTTL, reversalTTL time.Duration) *Actions {
	return &Actions{diary: d, jobs: jobs, clock: c, approvalTTL: approvalTTL, reversalTTL: reversalTTL}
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
			return a.prepare(ctx, tx, in, operationDeletion, arguments{Target: &target}, "")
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

const noRecord = "Esse registro não existe mais. Nada foi excluído agora."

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

// proposal is what an action to approve does now.
type proposal struct {
	fingerprint string
	// preview asks to approve it.
	preview string
	// run does it and returns what to tell the user.
	run func() (string, error)
}

// approvals words what each operation to approve does on its own.
var approvals = map[string]struct {
	approve, canceled string
	// changed comes before the preview of what replaces an action.
	changed string
}{
	operationDeletion: {
		approve:  "Aprovar exclusão",
		canceled: "Exclusão cancelada. Nada foi excluído.",
		changed:  "O registro mudou desde que mostrei a exclusão, então nada foi excluído. Confira de novo.\n\n",
	},
	operationMerge: {
		approve:  "Aprovar fusão",
		canceled: "Fusão cancelada. Nada mudou.",
		changed:  "Os registros mudaram desde que mostrei a fusão, então nada foi fundido. Confira de novo.\n\n",
	},
}

// propose returns what the action does now or the reply that refuses it.
func (a *Actions) propose(ctx context.Context, tx pgx.Tx, in diary.Interaction, operation string, args arguments) (p proposal, refusal string, err error) {
	if operation == operationMerge {
		return a.proposeMerge(ctx, tx, in, args.Merge)
	}
	plan, err := a.plan(ctx, tx, in, args)
	// A reversal may have only states left to restore, which is not a deletion.
	if errors.Is(err, diary.ErrNoRecord) || err == nil && len(plan.Records) == 0 {
		return proposal{}, noRecord, nil
	}
	if errors.Is(err, diary.ErrOpenPlaythrough) {
		return proposal{}, otherOpen, nil
	}
	if err != nil {
		return proposal{}, "", err
	}
	fingerprint, err := plan.Fingerprint()
	return proposal{fingerprint: fingerprint, preview: wording.ToDelete(plan), run: func() (string, error) {
		return wording.Deleted(plan), a.run(ctx, tx, in, plan)
	}}, "", err
}

// prepare stores the operation args tell as a pending action and asks to approve
// it, after intro.
func (a *Actions) prepare(ctx context.Context, tx pgx.Tx, in diary.Interaction, operation string, args arguments, intro string) (telegram.Message, error) {
	p, refusal, err := a.propose(ctx, tx, in, operation, args)
	if err != nil || refusal != "" {
		return telegram.Message{Text: refusal}, err
	}
	id, err := a.store(ctx, tx, in, operation, args, p.fingerprint, a.approvalTTL)
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{
		Text:    intro + p.preview,
		Buttons: [][]telegram.Button{button(approvals[operation].approve, buttonApprove, id), button("Cancelar", buttonCancel, id)},
	}, nil
}

// open returns the action with the given ID and its arguments or, when it is no
// longer pending or its operation is not one of those given, the reply that refuses
// it. The action does not change until the end of the transaction.
func (a *Actions) open(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64, operations ...string) (action db.PendingAction, args arguments, refusal string, err error) {
	action, err = db.New(tx).LockPendingAction(ctx, db.LockPendingActionParams{ID: id, UserID: in.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !slices.Contains(operations, action.Operation) {
		return action, args, stale().Text, nil
	}
	if err != nil {
		return action, args, "", fmt.Errorf("load pending action: %w", err)
	}
	if action.Status != statusPending {
		return action, args, finishedReplies[action.Operation][action.Status], nil
	}
	if !a.clock.Now().Before(action.ExpiresAt.Time) { // its job has not run yet
		return action, args, finishedReplies[action.Operation][statusExpired], nil
	}
	if err := json.Unmarshal(action.Arguments, &args); err != nil {
		return action, args, "", fmt.Errorf("read arguments: %w", err)
	}
	return action, args, "", nil
}

func finish(ctx context.Context, tx pgx.Tx, id int64, status string) error {
	if err := db.New(tx).SetPendingActionStatus(ctx, db.SetPendingActionStatusParams{ID: id, Status: status}); err != nil {
		return fmt.Errorf("finish pending action: %w", err)
	}
	return nil
}

// decide approves or cancels the action with the given ID, if it still can be.
func (a *Actions) decide(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64, approved bool) (telegram.Message, error) {
	action, args, refusal, err := a.open(ctx, tx, in, id, operationDeletion, operationMerge)
	if err != nil || refusal != "" {
		return telegram.Message{Text: refusal}, err
	}
	words := approvals[action.Operation]
	if !approved {
		return telegram.Message{Text: words.canceled}, finish(ctx, tx, id, statusCanceled)
	}
	p, refusal, err := a.propose(ctx, tx, in, action.Operation, args)
	if err != nil {
		return telegram.Message{}, err
	}
	if refusal != "" {
		return telegram.Message{Text: refusal}, finish(ctx, tx, id, statusReplaced)
	}
	if p.fingerprint != action.Fingerprint {
		if err := finish(ctx, tx, id, statusReplaced); err != nil {
			return telegram.Message{}, err
		}
		return a.prepare(ctx, tx, in, action.Operation, args, words.changed)
	}
	text, err := p.run()
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: text}, finish(ctx, tx, id, statusConsumed)
}

// run does what plan tells. It ends a registration in progress about the game
// that would fail on what no longer exists or is in another state.
func (a *Actions) run(ctx context.Context, tx pgx.Tx, in diary.Interaction, plan diary.Deletion) error {
	if err := a.diary.Delete(ctx, tx, in, plan); err != nil {
		return err
	}
	if !slices.ContainsFunc(slices.Concat(plan.Records, plan.Restored), func(r diary.Record) bool {
		return r.Kind == diary.RecordEntry || r.Kind == diary.RecordPlaythrough || r.Kind == diary.RecordManualGame
	}) {
		return nil
	}
	return endWorkflow(ctx, tx, in, plan.Game.ID)
}

// endWorkflow ends the workflow in progress if it is about the game.
func endWorkflow(ctx context.Context, tx pgx.Tx, in diary.Interaction, gameID int64) error {
	if err := db.New(tx).DeleteWorkflowSessionAboutGame(ctx, db.DeleteWorkflowSessionAboutGameParams{UserID: in.UserID, GameID: gameID}); err != nil {
		return fmt.Errorf("end workflow about the game: %w", err)
	}
	return nil
}
