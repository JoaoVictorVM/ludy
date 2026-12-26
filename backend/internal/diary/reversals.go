package diary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// PlanReversal returns what undoing the interaction with the given update does,
// without changing anything: it removes what the interaction created, with all
// that depends on it, and takes what it changed back to how it was. It fails with
// ErrNoRecord when there is nothing left to undo.
func (d *Diary) PlanReversal(ctx context.Context, tx pgx.Tx, in Interaction, updateID int64) (Deletion, error) {
	operations, err := db.New(tx).ListOperations(ctx, db.ListOperationsParams{UserID: in.UserID, UpdateID: updateID})
	if err != nil {
		return Deletion{}, fmt.Errorf("list operations: %w", err)
	}
	if len(operations) == 0 {
		return Deletion{}, ErrNoRecord
	}
	var data operationData // an interaction is about a single game
	if err := json.Unmarshal(operations[0].Data, &data); err != nil {
		return Deletion{}, fmt.Errorf("read operation: %w", err)
	}
	g, err := d.Details(ctx, tx, in, data.GameID)
	if errors.Is(err, ErrNotInLibrary) {
		return Deletion{}, ErrNoRecord
	}
	if err != nil {
		return Deletion{}, err
	}

	type change struct {
		kind Kind
		id   int64
	}
	done := map[change]bool{}
	for _, op := range operations {
		done[change{Kind(op.Kind), op.TargetID}] = true
	}
	created := func(r Record) bool { return done[change{r.Kind.created(), r.ID}] }

	records := g.Records()
	whole := map[int64]bool{}  // the playthroughs to remove
	since := map[int64]int64{} // of the others, the first change of state to undo
	for _, r := range records {
		switch {
		case !created(r):
		case r.Kind == RecordPlaythrough:
			whole[r.ID] = true
		case r.changesState() && !whole[r.PlaythroughID] && since[r.PlaythroughID] == 0:
			since[r.PlaythroughID] = r.ID
		}
	}
	// One that would be open again takes back what opened another one after it.
	for _, p := range g.Playthroughs {
		if since[p.ID] == 0 || !p.before(since[p.ID]).Open() {
			continue
		}
		for _, r := range records {
			switch {
			case r.PlaythroughID == p.ID || !r.changesState() || r.ID < since[p.ID]:
			case whole[r.PlaythroughID] || since[r.PlaythroughID] != 0:
			case !slices.ContainsFunc(g.Playthroughs, func(q PlaythroughRecord) bool { return q.ID == r.PlaythroughID && q.Open() }):
			case r.Event.Kind == Started || r.Event.Kind == Replayed:
				whole[r.PlaythroughID] = true
			default:
				since[r.PlaythroughID] = r.ID
			}
		}
	}

	plan := Deletion{Game: g.Game}
	var kept []Record
	for _, r := range records {
		first := since[r.PlaythroughID]
		if created(records[0]) || created(r) || whole[r.PlaythroughID] || r.changesState() && first != 0 && r.ID >= first {
			plan.Records = append(plan.Records, r)
			plan.Dependents = plan.Dependents || !created(r) || r.settled()
		} else {
			kept = append(kept, r)
		}
	}
	slices.SortStableFunc(plan.Records, func(a, b Record) int {
		switch {
		case created(a) == created(b):
			return 0
		case created(a):
			return -1
		}
		return 1
	})

	// Only one intention may be active: with a newer one the game is already
	// among those to play.
	toPlay := slices.ContainsFunc(kept, func(r Record) bool { return r.Kind == RecordPlayLater && !r.settled() })
	for _, r := range kept {
		switch {
		case r.Kind == RecordAccess && r.settled() && done[change{AccessEnded, r.ID}]:
			r.Access.Active, r.Access.EndedOn = true, time.Time{}
		case r.Kind == RecordWish && r.settled() && (done[change{WishResolved, r.ID}] || done[change{WishCanceled, r.ID}]):
			r.Wish.Status = RecordActive
		case r.Kind == RecordPlayLater && !toPlay && (done[change{PlayLaterResolved, r.ID}] || done[change{PlayLaterCanceled, r.ID}]):
			r.PlayLater.Status = RecordActive
		case r.Kind == RecordPlaythrough && since[r.ID] != 0:
			r.Playthrough = g.Playthroughs[r.PlaythroughNumber-1].before(since[r.ID])
			if !r.Playthrough.Open() { // closed first, since only one may be open
				plan.Restored = slices.Insert(plan.Restored, 0, r)
				continue
			}
		default:
			continue
		}
		plan.Restored = append(plan.Restored, r)
	}
	if len(plan.Records) == 0 && len(plan.Restored) == 0 {
		return Deletion{}, ErrNoRecord
	}
	return plan, nil
}

// changesState reports whether r is an event that changed the state of its playthrough.
func (r Record) changesState() bool { return r.Kind == RecordEvent && !r.Event.Kind.Milestone() }

// settled reports whether r is an access, wish or intention no longer active.
func (r Record) settled() bool {
	switch r.Kind {
	case RecordAccess:
		return !r.Access.Active
	case RecordWish:
		return r.Wish.Status != RecordActive
	case RecordPlayLater:
		return r.PlayLater.Status != RecordActive
	}
	return false
}

// before returns the playthrough as it was before the event with the given ID.
func (p PlaythroughRecord) before(eventID int64) Playthrough {
	was := p.Playthrough
	// One created to hold a milestone or a rating has no event that began it.
	was.Status, was.ChangedOn = StatusFinished, time.Time{}
	for _, e := range p.Events {
		if e.ID < eventID && !e.Kind.Milestone() {
			was.Status, was.ChangedOn = transitions[e.Kind].to, e.OccurredOn
		}
	}
	return was
}

// restore takes a record back to the state r tells.
func restore(ctx context.Context, q *db.Queries, r Record) error {
	switch r.Kind {
	case RecordAccess:
		return q.ReactivateGameAccess(ctx, r.ID)
	case RecordWish:
		return q.ReactivatePurchaseWish(ctx, r.ID)
	case RecordPlayLater:
		return q.ReactivatePlayLaterEntry(ctx, r.ID)
	case RecordPlaythrough:
		return q.SetPlaythroughStatus(ctx, db.SetPlaythroughStatusParams{ID: r.ID, Status: string(r.Playthrough.Status)})
	}
	return fmt.Errorf("a %s has no state", r.Kind)
}
