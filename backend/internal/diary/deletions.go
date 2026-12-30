package diary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// RecordKind is what a record of the library is.
type RecordKind string

// The kinds of record.
const (
	RecordEntry       RecordKind = "library_entry"
	RecordManualGame  RecordKind = "manual_game"
	RecordAccess      RecordKind = "access"
	RecordWish        RecordKind = "wish"
	RecordPlayLater   RecordKind = "play_later"
	RecordPlaythrough RecordKind = "playthrough"
	RecordEvent       RecordKind = "playthrough_event"
	RecordTotal       RecordKind = "playtime_total"
	RecordSession     RecordKind = "play_session"
	RecordRating      RecordKind = "rating"
	RecordNote        RecordKind = "note"
)

// deleted returns the kind of the operation that deletes a record of kind k.
func (k RecordKind) deleted() Kind { return Kind(k + "_deleted") }

// created returns the kind of the operation that creates a record of kind k.
func (k RecordKind) created() Kind { return Kind(k + "_created") }

// restored returns the kind of the operation that takes a record of kind k back
// to an earlier state.
func (k RecordKind) restored() Kind { return Kind(k + "_restored") }

// Record is one record about a game of the library. Of the fields after
// PlaythroughNumber, only the one its kind names is set.
type Record struct {
	Kind RecordKind
	ID   int64
	// PlaythroughID is the playthrough it is about, or is, zero without any.
	PlaythroughID int64
	// PlaythroughNumber counts, from 1, the playthroughs of the game.
	PlaythroughNumber int

	Access      AccessRecord
	Wish        WishRecord
	PlayLater   PlayLaterRecord
	Playthrough Playthrough
	Event       Event
	Time        PlayedTime // of RecordTotal and RecordSession
	Rating      float64
	Note        NoteRecord
	// Title is that of a manual game to restore, whose ID is the one it is linked to.
	Title string `json:",omitempty"` // so that it does not change the other fingerprints
}

// Deletable reports whether the user may choose to delete r by itself. The
// events that changed the state of a playthrough only go along with it, and a
// manual game with its library entry.
func (r Record) Deletable() bool {
	return r.Kind != RecordManualGame && (r.Kind != RecordEvent || r.Event.Kind.Milestone())
}

// Records returns every record about the game, each followed by those that
// depend on it, but for the notes, which come last.
func (g GameDetails) Records() []Record {
	records := []Record{{Kind: RecordEntry, ID: g.EntryID}}
	if g.Manual() {
		records = append(records, Record{Kind: RecordManualGame, ID: g.ID})
	}
	for _, a := range g.Accesses {
		records = append(records, Record{Kind: RecordAccess, ID: a.ID, Access: a})
	}
	for _, w := range g.Wishes {
		records = append(records, Record{Kind: RecordWish, ID: w.ID, Wish: w})
	}
	for _, p := range g.PlayLater {
		records = append(records, Record{Kind: RecordPlayLater, ID: p.ID, PlayLater: p})
	}
	numbers := map[int64]int{} // of the playthroughs, by ID
	for i, p := range g.Playthroughs {
		numbers[p.ID] = i + 1
		add := func(r Record) {
			r.PlaythroughID, r.PlaythroughNumber = p.ID, i+1
			records = append(records, r)
		}
		add(Record{Kind: RecordPlaythrough, ID: p.ID, Playthrough: p.Playthrough})
		for _, e := range p.Events {
			add(Record{Kind: RecordEvent, ID: e.ID, Event: e.Event})
		}
		for _, t := range p.Totals {
			add(Record{Kind: RecordTotal, ID: t.ID, Time: t.PlayedTime})
		}
		for _, s := range p.Sessions {
			add(Record{Kind: RecordSession, ID: s.ID, Time: s.PlayedTime})
		}
		for _, r := range p.Ratings {
			add(Record{Kind: RecordRating, ID: r.ID, Rating: r.Value})
		}
	}
	for _, n := range g.Notes {
		records = append(records, Record{
			Kind: RecordNote, ID: n.ID, PlaythroughID: n.PlaythroughID, PlaythroughNumber: numbers[n.PlaythroughID], Note: n,
		})
	}
	return records
}

// Target identifies the record to delete.
type Target struct {
	Kind   RecordKind `json:"kind"`
	GameID int64      `json:"game_id"`
	ID     int64      `json:"id"`
}

func (t Target) is(r Record) bool { return r.Kind == t.Kind && r.ID == t.ID }

// Deletion is what deleting a record, or undoing an interaction, does.
type Deletion struct {
	Game Game
	// Records are all those removed, first the one to delete or those that the
	// interaction created.
	Records []Record
	// Restored are those that go back to an earlier state, already in it. Only
	// undoing an interaction has them.
	Restored []Record
	// Dependents reports whether undoing the interaction also removes what came
	// after it, which the user has to approve.
	Dependents bool
}

// Fingerprint changes whenever something about the records to remove or restore does.
func (d Deletion) Fingerprint() (string, error) {
	return fingerprint(slices.Concat(d.Records, d.Restored))
}

func fingerprint(records any) (string, error) {
	data, err := json.Marshal(records)
	if err != nil {
		return "", fmt.Errorf("encode records: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// ErrNoRecord means that the user has no such record to delete.
var ErrNoRecord = errors.New("there is no such record to delete")

// PlanDeletion returns what deleting t removes, without changing anything. It
// fails with ErrNoRecord.
func (d *Diary) PlanDeletion(ctx context.Context, tx pgx.Tx, in Interaction, t Target) (Deletion, error) {
	g, err := d.Details(ctx, tx, in, t.GameID)
	if errors.Is(err, ErrNotInLibrary) {
		return Deletion{}, ErrNoRecord
	}
	if err != nil {
		return Deletion{}, err
	}
	records := g.Records()
	if !slices.ContainsFunc(records, func(r Record) bool { return t.is(r) && r.Deletable() }) {
		return Deletion{}, ErrNoRecord
	}
	return Deletion{Game: g.Game, Records: slices.DeleteFunc(records, func(r Record) bool {
		switch t.Kind {
		case RecordEntry:
			return false
		case RecordPlaythrough:
			return r.PlaythroughID != t.ID
		}
		return !t.is(r)
	})}, nil
}

// deletions tells how to delete each kind of record, those that depend on others
// first.
var deletions = []struct {
	kind   RecordKind
	delete func(*db.Queries, context.Context, int64) error
}{
	{RecordNote, (*db.Queries).DeleteNote},
	{RecordRating, (*db.Queries).DeleteRating},
	{RecordSession, (*db.Queries).DeletePlaySession},
	{RecordTotal, (*db.Queries).DeletePlaytimeTotal},
	{RecordEvent, (*db.Queries).DeletePlaythroughEvent},
	{RecordPlaythrough, (*db.Queries).DeletePlaythrough},
	{RecordAccess, (*db.Queries).DeleteGameAccess},
	{RecordWish, (*db.Queries).DeletePurchaseWish},
	{RecordPlayLater, (*db.Queries).DeletePlayLaterEntry},
	{RecordEntry, (*db.Queries).DeleteLibraryEntry},
	{RecordManualGame, (*db.Queries).DeleteManualGame},
}

// Delete removes for good what plan, obtained in the same transaction, tells, and
// restores the rest. The user must have approved it, unless it only undoes an
// interaction that nothing depends on.
func (d *Diary) Delete(ctx context.Context, tx pgx.Tx, in Interaction, plan Deletion) error {
	r := d.recorder(tx, in)
	r.gameID, r.title = plan.Game.ID, plan.Game.Title
	for _, step := range deletions {
		for _, record := range plan.Records {
			if record.Kind != step.kind {
				continue
			}
			if err := step.delete(r.q, ctx, record.ID); err != nil {
				return fmt.Errorf("delete %s %d: %w", record.Kind, record.ID, err)
			}
			if err := r.record(ctx, Operation{Kind: record.Kind.deleted(), TargetID: record.ID}); err != nil {
				return err
			}
		}
	}
	for _, record := range plan.Restored {
		if err := r.restore(ctx, record); err != nil {
			return fmt.Errorf("restore %s %d: %w", record.Kind, record.ID, err)
		}
		if err := r.record(ctx, Operation{Kind: record.Kind.restored(), TargetID: record.ID}); err != nil {
			return err
		}
	}
	return nil
}
