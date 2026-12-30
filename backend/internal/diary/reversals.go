package diary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// PlanReversal returns what undoing the interaction with the given update does,
// without changing anything: it removes what the interaction created, with all
// that depends on it, and takes what it changed back to how it was. It fails with
// ErrNoRecord when there is nothing left to undo and with ErrOpenPlaythrough when
// it would open a playthrough again while another is open.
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
	var linkedFrom string
	for _, op := range operations {
		// What was changed again since is not in the state this one left.
		if op.ChangedSince && !strings.HasSuffix(op.Kind, "_created") {
			continue
		}
		done[change{Kind(op.Kind), op.TargetID}] = true
		if Kind(op.Kind) == LibraryEntryLinked && op.TargetID == g.EntryID {
			if err := json.Unmarshal(op.Data, &data); err != nil {
				return Deletion{}, fmt.Errorf("read operation: %w", err)
			}
			linkedFrom = data.LinkedFrom
		}
	}
	created := func(r Record) bool { return done[change{r.Kind.created(), r.ID}] }

	records := g.Records()
	addedGame := created(records[0]) // the library entry, which all the others depend on
	whole, since, err := g.undoPlaythroughs(records, created, operations[0].MergedSince)
	if err != nil {
		return Deletion{}, err
	}

	plan := Deletion{Game: g.Game}
	var kept []Record
	for _, r := range records {
		first := since[r.PlaythroughID]
		if addedGame || created(r) || whole[r.PlaythroughID] || r.changesState() && first != 0 && r.ID >= first {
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
	if linkedFrom != "" && !g.Manual() {
		plan.Restored = append(plan.Restored, Record{Kind: RecordManualGame, ID: g.ID, Title: linkedFrom})
	}
	if len(plan.Records) == 0 && len(plan.Restored) == 0 {
		return Deletion{}, ErrNoRecord
	}
	return plan, nil
}

// undoPlaythroughs returns what undoing the created records does to the
// playthroughs: the IDs of those to remove whole and, of the others, the ID of the
// first event to remove, which goes with every later change of state. After a merge,
// one opened later may have come from the other entry, so none is taken back for
// another to open again.
func (g GameDetails) undoPlaythroughs(records []Record, created func(Record) bool, merged bool) (whole map[int64]bool, since map[int64]int64, err error) {
	whole, since = map[int64]bool{}, map[int64]int64{}
	for _, r := range records {
		if !created(r) {
			continue
		}
		if r.Kind == RecordPlaythrough {
			whole[r.ID] = true
		} else if r.changesState() && !whole[r.PlaythroughID] && since[r.PlaythroughID] == 0 {
			since[r.PlaythroughID] = r.ID
		}
	}

	// One that opens again takes back what opened another one after it closed.
	for _, p := range g.Playthroughs {
		first := since[p.ID]
		if merged || first == 0 || !p.before(first).Open() {
			continue
		}
		for _, q := range g.Playthroughs {
			if q.ID == p.ID || !q.Open() || whole[q.ID] || since[q.ID] != 0 {
				continue
			}
			i := slices.IndexFunc(q.Events, func(e EventRecord) bool { return e.ID > first && !e.Kind.Milestone() })
			if i < 0 {
				continue
			}
			if e := q.Events[i]; e.Kind == Started || e.Kind == Replayed {
				whole[q.ID] = true
			} else {
				since[q.ID] = e.ID
			}
		}
	}

	// Another may still be open, such as one that an earlier reversal opened again.
	open := 0
	for _, p := range g.Playthroughs {
		after := p.Playthrough
		if since[p.ID] != 0 {
			after = p.before(since[p.ID])
		}
		if !whole[p.ID] && after.Open() {
			open++
		}
	}
	if open > 1 {
		return nil, nil, ErrOpenPlaythrough
	}
	return whole, since, nil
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

// restore takes a record back to the state it tells.
func (r *recorder) restore(ctx context.Context, record Record) error {
	switch record.Kind {
	case RecordManualGame:
		return r.unlink(ctx, record.Title)
	case RecordAccess:
		return r.q.ReactivateGameAccess(ctx, record.ID)
	case RecordWish:
		return r.q.ReactivatePurchaseWish(ctx, record.ID)
	case RecordPlayLater:
		return r.q.ReactivatePlayLaterEntry(ctx, record.ID)
	case RecordPlaythrough:
		return r.q.SetPlaythroughStatus(ctx, db.SetPlaythroughStatusParams{ID: record.ID, Status: string(record.Playthrough.Status)})
	}
	return fmt.Errorf("a %s has no state", record.Kind)
}
