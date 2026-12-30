package diary

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// ErrInLibrary means that the game to link to already has a library entry, so
// that only a merge can join both.
var ErrInLibrary = errors.New("the game is already in the library")

// Link makes the manual game with the given ID, which is in the user's library,
// be g, from the catalog. It keeps every record. It fails with ErrInLibrary when g
// has an entry of its own.
func (d *Diary) Link(ctx context.Context, tx pgx.Tx, in Interaction, manualID int64, g catalog.Game) ([]Operation, error) {
	r := d.recorder(tx, in)
	manual, err := r.q.GetGame(ctx, manualID)
	if err != nil {
		return nil, fmt.Errorf("get manual game: %w", err)
	}
	row, err := r.q.GetGameByIGDBID(ctx, g.IGDBID)
	if errors.Is(err, pgx.ErrNoRows) {
		row, err = r.storeCatalogGame(ctx, g, func(details catalog.Details) error {
			return r.q.LinkManualGame(ctx, db.LinkManualGameParams{ID: manualID, IgdbID: details.IGDBID})
		})
	} else if err == nil {
		err = r.linkToStored(ctx, manualID, row.ID)
	}
	if err != nil {
		return nil, fmt.Errorf("link game: %w", err)
	}
	entryID, err := r.q.GetLibraryEntryID(ctx, db.GetLibraryEntryIDParams{UserID: in.UserID, GameID: row.ID})
	if err != nil {
		return nil, fmt.Errorf("find the linked library entry: %w", err)
	}
	r.gameID, r.title = row.ID, row.Title
	if err := r.record(ctx, Operation{Kind: LibraryEntryLinked, TargetID: entryID, LinkedFrom: manual.Title}); err != nil {
		return nil, err
	}
	return r.done, nil
}

// linkToStored replaces a manual game by one of the catalog already stored, which
// happens when that one was in the library before.
func (r *recorder) linkToStored(ctx context.Context, manualID, gameID int64) error {
	_, err := r.q.GetLibraryEntryID(ctx, db.GetLibraryEntryIDParams{UserID: r.in.UserID, GameID: gameID})
	if err == nil {
		return ErrInLibrary
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := r.changeGame(ctx, manualID, gameID); err != nil {
		return err
	}
	return r.q.DeleteManualGame(ctx, manualID)
}

// changeGame makes the library entry of a game be about another one.
func (r *recorder) changeGame(ctx context.Context, from, to int64) error {
	if err := r.q.ChangeGameOfLibraryEntry(ctx, db.ChangeGameOfLibraryEntryParams{UserID: r.in.UserID, FromGameID: from, ToGameID: to}); err != nil {
		return err
	}
	return r.followGame(ctx, from, to)
}

// followGame makes what was recorded or prepared about a game be about the one its
// records are now of.
func (r *recorder) followGame(ctx context.Context, from, to int64) error {
	if err := r.q.ChangeGameOfOperations(ctx, db.ChangeGameOfOperationsParams{UserID: r.in.UserID, FromGameID: from, ToGameID: to}); err != nil {
		return err
	}
	return r.q.ChangeGameOfPendingDeletions(ctx, db.ChangeGameOfPendingDeletionsParams{UserID: r.in.UserID, FromGameID: from, ToGameID: to})
}

// unlink takes the entry of the game of the changes back to a manual game.
func (r *recorder) unlink(ctx context.Context, title string) error {
	manual, err := r.q.CreateManualGame(ctx, db.CreateManualGameParams{Title: title, Now: r.now})
	if err != nil {
		return err
	}
	if err := r.changeGame(ctx, r.gameID, manual.ID); err != nil {
		return err
	}
	r.gameID, r.title = manual.ID, manual.Title
	return nil
}

// MergeTarget identifies the games whose entries are to be merged.
type MergeTarget struct {
	ManualID int64 `json:"manual_id"`
	IGDBID   int64 `json:"igdb_id"`
}

// Merge is what merging the entry of a manual game into that of a game of the
// catalog does.
type Merge struct {
	// Manual is the game that ceases to exist, with its entry.
	Manual, Into Game
	// Moved are the records that go from one entry to the other.
	Moved []Record
	// Canceled is the newer intention to play, when both entries have an active one,
	// and zero otherwise.
	Canceled int64

	fromEntryID, intoEntryID int64
}

// CancelsManual reports whether the intention canceled is that of the manual game.
func (m Merge) CancelsManual() bool {
	return slices.ContainsFunc(m.Moved, func(r Record) bool { return r.Kind == RecordPlayLater && r.ID == m.Canceled })
}

// Fingerprint changes whenever something that m moves, removes or cancels does.
func (m Merge) Fingerprint() (string, error) {
	return fingerprint([]any{m.Manual.ID, m.fromEntryID, m.intoEntryID, m.Moved, m.Canceled})
}

// PlanMerge returns what merging the games of t does, without changing anything. It
// fails with ErrNoRecord when either has no entry anymore and with
// ErrOpenPlaythrough when both have an open playthrough.
func (d *Diary) PlanMerge(ctx context.Context, tx pgx.Tx, in Interaction, t MergeTarget) (Merge, error) {
	row, err := db.New(tx).GetGameByIGDBID(ctx, t.IGDBID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Merge{}, ErrNoRecord
	}
	if err != nil {
		return Merge{}, fmt.Errorf("get game: %w", err)
	}
	var sides [2]GameDetails
	for i, id := range []int64{t.ManualID, row.ID} {
		sides[i], err = d.Details(ctx, tx, in, id)
		if errors.Is(err, ErrNotInLibrary) {
			return Merge{}, ErrNoRecord
		}
		if err != nil {
			return Merge{}, err
		}
	}
	from, into := sides[0], sides[1]
	if !from.Manual() { // linked since
		return Merge{}, ErrNoRecord
	}
	if from.hasOpenPlaythrough() && into.hasOpenPlaythrough() {
		return Merge{}, ErrOpenPlaythrough
	}
	m := Merge{Manual: from.Game, Into: into.Game, fromEntryID: from.EntryID, intoEntryID: into.EntryID}
	m.Moved = slices.DeleteFunc(from.Records(), func(r Record) bool { return r.Kind == RecordEntry || r.Kind == RecordManualGame })
	if a, b := from.activePlayLater(), into.activePlayLater(); a != 0 && b != 0 {
		m.Canceled = max(a, b)
	}
	return m, nil
}

func (g GameDetails) hasOpenPlaythrough() bool {
	return slices.ContainsFunc(g.Playthroughs, func(p PlaythroughRecord) bool { return p.Open() })
}

// activePlayLater returns the ID of the active intention, or zero without one.
func (g GameDetails) activePlayLater() int64 {
	for _, p := range g.PlayLater {
		if p.Status == RecordActive {
			return p.ID
		}
	}
	return 0
}

// Merge does what m, obtained in the same transaction, tells. The user must have
// approved it.
func (d *Diary) Merge(ctx context.Context, tx pgx.Tx, in Interaction, m Merge) error {
	r := d.recorder(tx, in)
	r.gameID, r.title = m.Into.ID, m.Into.Title
	if m.Canceled != 0 { // before moving, since an entry has at most one active
		if _, err := r.q.CancelPlayLaterEntry(ctx, db.CancelPlayLaterEntryParams{ID: m.Canceled, UserID: in.UserID}); err != nil {
			return fmt.Errorf("cancel the newer intention: %w", err)
		}
		if err := r.record(ctx, Operation{Kind: PlayLaterCanceled, TargetID: m.Canceled}); err != nil {
			return err
		}
	}
	for _, move := range []func() error{
		func() error {
			return r.q.MoveGameAccesses(ctx, db.MoveGameAccessesParams{FromEntryID: m.fromEntryID, ToEntryID: m.intoEntryID})
		},
		func() error {
			return r.q.MovePurchaseWishes(ctx, db.MovePurchaseWishesParams{FromEntryID: m.fromEntryID, ToEntryID: m.intoEntryID})
		},
		func() error {
			return r.q.MovePlayLaterEntries(ctx, db.MovePlayLaterEntriesParams{FromEntryID: m.fromEntryID, ToEntryID: m.intoEntryID})
		},
		func() error {
			return r.q.MovePlaythroughs(ctx, db.MovePlaythroughsParams{FromEntryID: m.fromEntryID, ToEntryID: m.intoEntryID})
		},
		func() error {
			return r.q.MoveNotes(ctx, db.MoveNotesParams{FromEntryID: m.fromEntryID, ToEntryID: m.intoEntryID})
		},
		func() error { return r.followGame(ctx, m.Manual.ID, m.Into.ID) },
		func() error { return r.q.DeleteLibraryEntry(ctx, m.fromEntryID) },
		func() error { return r.q.DeleteManualGame(ctx, m.Manual.ID) },
	} {
		if err := move(); err != nil {
			return fmt.Errorf("merge library entries: %w", err)
		}
	}
	return r.record(ctx, Operation{Kind: LibraryEntryMerged, TargetID: m.intoEntryID})
}
