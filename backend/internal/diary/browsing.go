package diary

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Filter chooses games of the library.
type Filter string

// The filters. The value of Playing, OnPause and GivenUp is a state: they choose
// the games with at least one playthrough in it.
const (
	// Everything is every game with any record.
	Everything Filter = "all"
	// InCollection is owning the game.
	InCollection Filter = "collection"
	Wished       Filter = "wishes"
	ToPlay       Filter = "play_later"
	Playing             = Filter(StatusPlaying)
	OnPause             = Filter(StatusPaused)
	GivenUp             = Filter(StatusAbandoned)
	// CompletedThisYear leaves out what was completed on an unknown day.
	CompletedThisYear Filter = "completed"
	// NotStarted is owning the game without ever having played it.
	NotStarted Filter = "not_started"
	OfGenre    Filter = "genre"
	// WithoutAccess is having no access registered, not even an ended one.
	WithoutAccess Filter = "no_access"
	// WithoutPlaythrough is never having played the game, owned or not.
	WithoutPlaythrough Filter = "no_playthrough"
)

// ErrNotInLibrary means that the game is not in the user's library.
var ErrNotInLibrary = errors.New("the game is not in the library")

// GameDetails is all that is known about a game of the library. Its records are
// in the order they were made.
type GameDetails struct {
	Game
	// EntryID is the ID of its library entry.
	EntryID      int64
	Description  string
	Genres       []string
	Accesses     []AccessRecord
	Wishes       []WishRecord
	PlayLater    []PlayLaterRecord
	Playthroughs []PlaythroughRecord
	Notes        []NoteRecord
}

// RecordStatus is the state of a wish to buy a game or an intention to play it.
type RecordStatus string

// The states of wishes and intentions.
const (
	RecordActive   RecordStatus = "active"
	RecordResolved RecordStatus = "resolved"
	RecordCanceled RecordStatus = "canceled"
)

// AccessRecord is an access registered.
type AccessRecord struct {
	ID int64
	Access
	Active bool
	// EndedOn is the user's day it was ended, zero while it is active.
	EndedOn time.Time
}

// WishRecord is a wish to buy a game.
type WishRecord struct {
	ID int64
	Wish
	Status RecordStatus
}

// PlayLaterRecord is an intention to play a game.
type PlayLaterRecord struct {
	ID     int64
	Status RecordStatus
}

// PlaythroughRecord is a playthrough with its history.
type PlaythroughRecord struct {
	Playthrough
	Events []EventRecord
	// Totals and Sessions are the time told, from which Playtime comes.
	Totals   []PlayedTimeRecord
	Sessions []PlayedTimeRecord
	Playtime Playtime
	// Ratings are all it was given. The last is the current one.
	Ratings []RatingRecord
}

// EventRecord is something that happened in a playthrough.
type EventRecord struct {
	ID int64
	Event
}

// PlayedTimeRecord is a session or a declared total.
type PlayedTimeRecord struct {
	ID int64
	PlayedTime
}

// RatingRecord is a rating given to a playthrough.
type RatingRecord struct {
	ID    int64
	Value float64
}

// NoteRecord is a note and the user's day it was written.
type NoteRecord struct {
	ID int64
	Note
	WrittenOn time.Time
}

// Games returns the games of the library that pass f, by title. The genre only
// matters to OfGenre.
func (d *Diary) Games(ctx context.Context, tx pgx.Tx, in Interaction, f Filter, genre string) ([]Game, error) {
	rows, err := db.New(tx).ListLibraryGames(ctx, db.ListLibraryGamesParams{
		UserID: in.UserID, Filter: string(f), Year: int32(in.Day(d.clock.Now()).Year()), Genre: genre,
	})
	if err != nil {
		return nil, fmt.Errorf("list games of the library: %w", err)
	}
	games := make([]Game, len(rows))
	for i, r := range rows {
		if games[i], err = storedGame(r); err != nil {
			return nil, err
		}
	}
	return games, nil
}

// Genres returns the genres of the games in the library.
func (d *Diary) Genres(ctx context.Context, tx pgx.Tx, in Interaction) ([]string, error) {
	genres, err := db.New(tx).ListLibraryGenres(ctx, in.UserID)
	if err != nil {
		return nil, fmt.Errorf("list genres of the library: %w", err)
	}
	return genres, nil
}

// Details returns all that is known about a game. It fails with ErrNotInLibrary.
func (d *Diary) Details(ctx context.Context, tx pgx.Tx, in Interaction, gameID int64) (GameDetails, error) {
	q := db.New(tx)
	entryID, err := q.GetLibraryEntryID(ctx, db.GetLibraryEntryIDParams{UserID: in.UserID, GameID: gameID})
	if errors.Is(err, pgx.ErrNoRows) {
		return GameDetails{}, ErrNotInLibrary
	}
	if err != nil {
		return GameDetails{}, fmt.Errorf("find library entry: %w", err)
	}
	row, err := q.GetGame(ctx, gameID)
	if err != nil {
		return GameDetails{}, fmt.Errorf("get game: %w", err)
	}
	details := GameDetails{EntryID: entryID, Description: row.Description.String}
	if details.Game, err = storedGame(row); err != nil {
		return GameDetails{}, err
	}
	if details.Genres, err = readList(row.Genres); err != nil {
		return GameDetails{}, fmt.Errorf("read genres of game %d: %w", gameID, err)
	}

	accesses, err := q.ListGameAccesses(ctx, entryID)
	if err != nil {
		return GameDetails{}, fmt.Errorf("list accesses: %w", err)
	}
	for _, a := range accesses {
		details.Accesses = append(details.Accesses, AccessRecord{
			ID: a.ID, Access: storedAccess(a), Active: a.Status == "active", EndedOn: a.EndedOn.Time,
		})
	}
	wishes, err := q.ListPurchaseWishes(ctx, entryID)
	if err != nil {
		return GameDetails{}, fmt.Errorf("list wishes: %w", err)
	}
	for _, w := range wishes {
		details.Wishes = append(details.Wishes, WishRecord{ID: w.ID, Wish: storedWish(w), Status: RecordStatus(w.Status)})
	}
	intentions, err := q.ListPlayLaterEntries(ctx, entryID)
	if err != nil {
		return GameDetails{}, fmt.Errorf("list play later entries: %w", err)
	}
	for _, e := range intentions {
		details.PlayLater = append(details.PlayLater, PlayLaterRecord{ID: e.ID, Status: RecordStatus(e.Status)})
	}
	if details.Playthroughs, err = d.playthroughRecords(ctx, tx, in, details.Game); err != nil {
		return GameDetails{}, err
	}
	notes, err := q.ListNotes(ctx, entryID)
	if err != nil {
		return GameDetails{}, fmt.Errorf("list notes: %w", err)
	}
	for _, n := range notes {
		details.Notes = append(details.Notes, NoteRecord{
			ID: n.ID, Note: Note{PlaythroughID: n.PlaythroughID.Int64, Text: n.Text}, WrittenOn: in.Day(n.RecordedAt.Time),
		})
	}
	return details, nil
}

func (d *Diary) playthroughRecords(ctx context.Context, tx pgx.Tx, in Interaction, g Game) ([]PlaythroughRecord, error) {
	history, err := d.Playthroughs(ctx, tx, in, g)
	if err != nil {
		return nil, err
	}
	q := db.New(tx)
	records := make([]PlaythroughRecord, len(history))
	for i, p := range history {
		r := PlaythroughRecord{Playthrough: p}
		events, err := q.ListPlaythroughEvents(ctx, p.ID)
		if err != nil {
			return nil, fmt.Errorf("list playthrough events: %w", err)
		}
		for _, e := range events {
			r.Events = append(r.Events, EventRecord{ID: e.ID, Event: Event{Kind: EventKind(e.Kind), OccurredOn: e.OccurredOn.Time, Reason: e.Reason.String}})
		}
		totals, err := q.ListPlaytimeTotals(ctx, p.ID)
		if err != nil {
			return nil, fmt.Errorf("list totals: %w", err)
		}
		for _, t := range totals {
			r.Totals = append(r.Totals, PlayedTimeRecord{ID: t.ID, PlayedTime: PlayedTime{Duration: time.Duration(t.DurationSeconds) * time.Second, OccurredOn: t.OccurredOn.Time}})
		}
		sessions, err := q.ListPlaySessions(ctx, p.ID)
		if err != nil {
			return nil, fmt.Errorf("list sessions: %w", err)
		}
		for _, s := range sessions {
			r.Sessions = append(r.Sessions, PlayedTimeRecord{ID: s.ID, PlayedTime: PlayedTime{Duration: time.Duration(s.DurationSeconds) * time.Second, OccurredOn: s.OccurredOn.Time}})
		}
		if r.Playtime, err = d.Playtime(ctx, tx, in, p.ID); err != nil {
			return nil, err
		}
		ratings, err := q.ListRatings(ctx, p.ID)
		if err != nil {
			return nil, fmt.Errorf("list ratings: %w", err)
		}
		for _, rating := range ratings {
			r.Ratings = append(r.Ratings, RatingRecord{ID: rating.ID, Value: rating.Rating})
		}
		records[i] = r
	}
	return records, nil
}

// EndAccess ends today the access with the given ID, keeping its record. It
// changes nothing when the user has no such access active.
func (d *Diary) EndAccess(ctx context.Context, tx pgx.Tx, in Interaction, id int64) ([]Operation, error) {
	r := d.recorder(tx, in)
	row, err := r.q.EndGameAccess(ctx, db.EndGameAccessParams{ID: id, UserID: in.UserID, EndedOn: optionalDate(in.Day(r.now.Time))})
	return r.recordChange(ctx, row.GameID, row.Title, Operation{Kind: AccessEnded, TargetID: id, Access: storedAccess(row.GameAccess)}, err)
}

// CancelWish cancels the wish with the given ID, keeping its record. It changes
// nothing when the user has no such wish active.
func (d *Diary) CancelWish(ctx context.Context, tx pgx.Tx, in Interaction, id int64) ([]Operation, error) {
	r := d.recorder(tx, in)
	row, err := r.q.CancelPurchaseWish(ctx, db.CancelPurchaseWishParams{ID: id, UserID: in.UserID})
	return r.recordChange(ctx, row.GameID, row.Title, Operation{Kind: WishCanceled, TargetID: id, Wish: storedWish(row.PurchaseWish)}, err)
}

// CancelPlayLater cancels the intention with the given ID, keeping its record. It
// changes nothing when the user has no such intention active.
func (d *Diary) CancelPlayLater(ctx context.Context, tx pgx.Tx, in Interaction, id int64) ([]Operation, error) {
	r := d.recorder(tx, in)
	row, err := r.q.CancelPlayLaterEntry(ctx, db.CancelPlayLaterEntryParams{ID: id, UserID: in.UserID})
	return r.recordChange(ctx, row.GameID, row.Title, Operation{Kind: PlayLaterCanceled, TargetID: id}, err)
}

// recordChange records op, about the game with the given ID and title, unless err
// tells that it changed no row or failed.
func (r *recorder) recordChange(ctx context.Context, gameID int64, title string, op Operation, err error) ([]Operation, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op.Kind, err)
	}
	r.gameID, r.title = gameID, title
	if err := r.record(ctx, op); err != nil {
		return nil, err
	}
	return r.done, nil
}

func storedAccess(a db.GameAccess) Access {
	return Access{
		Type:     AccessType(a.Type),
		Platform: a.Platform.String,
		Store:    a.Store.String,
		Format:   Format(a.Format.String),
		Lender:   a.Lender.String,
		DueOn:    a.DueOn.Time,
	}
}

func storedWish(w db.PurchaseWish) Wish {
	return Wish{Platform: w.Platform.String, Store: w.Store.String}
}
