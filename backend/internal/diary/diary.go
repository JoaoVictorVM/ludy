// Package diary holds the domain operations on the user's library. They take
// resolved arguments and know nothing about Telegram, so that commands and the
// AI share the same rules. It also holds the job that refreshes what the catalog
// tells about the games.
package diary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
	"github.com/JoaoVictorVM/ludy/backend/internal/clock"
	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Interaction identifies who asked for an operation and with which update.
type Interaction struct {
	UserID   int64
	UpdateID int64
	// Location is the user's time zone.
	Location *time.Location
}

// Day returns the user's day at t, at midnight UTC as every date is.
func (in Interaction) Day(t time.Time) time.Time {
	year, month, day := t.In(in.Location).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Game is the game an operation is about: one already in the library when ID is
// set, else one from the catalog when IGDBID is set, else a manual one, of which
// only the title counts.
type Game struct {
	ID int64 `json:"id,omitempty"`
	catalog.Game
}

// Manual reports whether g was registered by title, not from the catalog.
func (g Game) Manual() bool { return g.IGDBID == 0 }

// Kind is what an operation did.
type Kind string

// The kinds of operation. Each names the table of the operation's target. Those
// that delete or restore a record are named after its RecordKind.
const (
	ManualGameCreated       Kind = "manual_game_created"       // games
	CatalogGameCreated      Kind = "catalog_game_created"      // games
	LibraryEntryCreated     Kind = "library_entry_created"     // library_entries
	LibraryEntryLinked      Kind = "library_entry_linked"      // library_entries
	LibraryEntryMerged      Kind = "library_entry_merged"      // library_entries, the one that remains
	PlayLaterCreated        Kind = "play_later_created"        // play_later_entries
	PlayLaterResolved       Kind = "play_later_resolved"       // play_later_entries
	PlayLaterCanceled       Kind = "play_later_canceled"       // play_later_entries
	AccessCreated           Kind = "access_created"            // game_accesses
	AccessEnded             Kind = "access_ended"              // game_accesses
	WishCreated             Kind = "wish_created"              // purchase_wishes
	WishResolved            Kind = "wish_resolved"             // purchase_wishes
	WishCanceled            Kind = "wish_canceled"             // purchase_wishes
	PlaythroughCreated      Kind = "playthrough_created"       // playthroughs
	PlaythroughEventCreated Kind = "playthrough_event_created" // playthrough_events
	PlaySessionCreated      Kind = "play_session_created"      // play_sessions
	PlaytimeTotalCreated    Kind = "playtime_total_created"    // playtime_totals
	RatingCreated           Kind = "rating_created"            // rating_history
	NoteCreated             Kind = "note_created"              // notes
)

// AccessType is how the user has access to a game.
type AccessType string

// The types of access.
const (
	Owned        AccessType = "owned"
	Subscription AccessType = "subscription"
	Borrowed     AccessType = "borrowed"
)

// Format is whether a copy of a game is physical or digital.
type Format string

// The formats.
const (
	Physical Format = "physical"
	Digital  Format = "digital"
)

// Access is a way the user can play a game. All but the type is optional, and
// zero when unknown.
type Access struct {
	Type     AccessType
	Platform string
	// Store is, for a subscription, the service.
	Store  string
	Format Format
	// Lender and DueOn, the day to give the game back, are only for a borrowed one.
	Lender string
	DueOn  time.Time
}

// Wish is the wish to buy a game. Its fields are optional.
type Wish struct {
	Platform string
	Store    string
}

// Operation is a change recorded in the diary.
type Operation struct {
	Kind      Kind
	TargetID  int64
	GameTitle string
	// Access is the one created or ended, in AccessCreated and AccessEnded.
	Access Access
	// Wish is the one created, resolved or canceled, in WishCreated, WishResolved
	// and WishCanceled.
	Wish Wish
	// Status is that of the playthrough created, in PlaythroughCreated.
	Status Status
	// Event is the one created, in PlaythroughEventCreated.
	Event Event
	// Time is the one told, in PlaySessionCreated and PlaytimeTotalCreated.
	Time PlayedTime
	// Rating is the one given, in RatingCreated.
	Rating Rating
	// Note is the one created, in NoteCreated.
	Note Note
	// LinkedFrom is the title the game had as a manual one, in LibraryEntryLinked.
	LinkedFrom string
}

// operationData is what an operation stores besides its kind and target.
type operationData struct {
	GameID    int64  `json:"game_id"`
	GameTitle string `json:"game_title"`
	// LinkedFrom is that of the Operation.
	LinkedFrom string `json:"linked_from,omitempty"`
}

// Diary runs the operations. Each works in the caller's transaction, which must
// be rolled back when it fails, and returns what it recorded: nothing when
// there was nothing to change.
type Diary struct {
	catalog catalog.Catalog
	clock   clock.Clock
}

// New returns a Diary taking what it stores about new games from games.
func New(games catalog.Catalog, c clock.Clock) *Diary { return &Diary{catalog: games, clock: c} }

// FindInLibrary returns the games in the user's library that are one of found or
// whose title contains title, the former first, up to limit.
func (d *Diary) FindInLibrary(ctx context.Context, tx pgx.Tx, userID int64, title string, found []catalog.Game, limit int) ([]Game, error) {
	ids := make([]int64, len(found))
	for i, g := range found {
		ids[i] = g.IGDBID
	}
	rows, err := db.New(tx).FindLibraryGames(ctx, db.FindLibraryGamesParams{
		UserID: userID, IgdbIds: ids, Title: title, MaxGames: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("find games in library: %w", err)
	}
	games := make([]Game, len(rows))
	for i, r := range rows {
		if games[i], err = storedGame(r); err != nil {
			return nil, err
		}
	}
	return games, nil
}

func storedGame(r db.Game) (Game, error) {
	g := Game{ID: r.ID, Game: catalog.Game{
		IGDBID: r.IgdbID.Int64, Title: r.Title, Year: int(r.ReleaseYear.Int32), CoverURL: r.CoverUrl.String,
	}}
	var err error
	if g.Platforms, err = readList(r.Platforms); err != nil {
		return Game{}, fmt.Errorf("read platforms of game %d: %w", r.ID, err)
	}
	return g, nil
}

// PlayLater registers that the user intends to play a game, adding it to the
// library if needed. A game has at most one active intention.
func (d *Diary) PlayLater(ctx context.Context, tx pgx.Tx, in Interaction, g Game) ([]Operation, error) {
	r := d.recorder(tx, in)
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return nil, err
	}
	id, err := r.q.CreatePlayLaterEntry(ctx, db.CreatePlayLaterEntryParams{LibraryEntryID: entryID, Now: r.now})
	if errors.Is(err, pgx.ErrNoRows) {
		return r.done, nil
	}
	if err != nil {
		return nil, fmt.Errorf("create play later entry: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: PlayLaterCreated, TargetID: id}); err != nil {
		return nil, err
	}
	return r.done, nil
}

// AddAccess registers an access to a game, adding the game to the library if
// needed. A game may have several. Owning it resolves the active wishes to buy
// it, whatever their platform.
func (d *Diary) AddAccess(ctx context.Context, tx pgx.Tx, in Interaction, g Game, a Access) ([]Operation, error) {
	r := d.recorder(tx, in)
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return nil, err
	}
	id, err := r.q.CreateGameAccess(ctx, db.CreateGameAccessParams{
		LibraryEntryID: entryID,
		Type:           string(a.Type),
		Platform:       optionalText(a.Platform),
		Store:          optionalText(a.Store),
		Format:         optionalText(string(a.Format)),
		Lender:         optionalText(a.Lender),
		DueOn:          optionalDate(a.DueOn),
		Now:            r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("create access: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: AccessCreated, TargetID: id, Access: a}); err != nil {
		return nil, err
	}
	if a.Type != Owned {
		return r.done, nil
	}
	resolved, err := r.q.ResolvePurchaseWishes(ctx, entryID)
	if err != nil {
		return nil, fmt.Errorf("resolve wishes: %w", err)
	}
	for _, w := range resolved {
		if err := r.record(ctx, Operation{Kind: WishResolved, TargetID: w.ID, Wish: storedWish(w)}); err != nil {
			return nil, err
		}
	}
	return r.done, nil
}

// WishToBuy registers the wish to buy a game, adding it to the library if
// needed.
func (d *Diary) WishToBuy(ctx context.Context, tx pgx.Tx, in Interaction, g Game, w Wish) ([]Operation, error) {
	r := d.recorder(tx, in)
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return nil, err
	}
	id, err := r.q.CreatePurchaseWish(ctx, db.CreatePurchaseWishParams{
		LibraryEntryID: entryID, Platform: optionalText(w.Platform), Store: optionalText(w.Store), Now: r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("create wish: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: WishCreated, TargetID: id, Wish: w}); err != nil {
		return nil, err
	}
	return r.done, nil
}

func (d *Diary) recorder(tx pgx.Tx, in Interaction) *recorder {
	return &recorder{catalog: d.catalog, q: db.New(tx), in: in, now: pgtype.Timestamptz{Time: d.clock.Now(), Valid: true}}
}

// recorder makes the changes of one operation of the diary and records each.
type recorder struct {
	catalog catalog.Catalog
	q       *db.Queries
	in      Interaction
	now     pgtype.Timestamptz
	gameID  int64 // of the game the changes are about
	title   string
	done    []Operation
}

// record stores op, about the game of the changes, and adds it to those done.
func (r *recorder) record(ctx context.Context, op Operation) error {
	op.GameTitle = r.title
	data, err := json.Marshal(operationData{GameID: r.gameID, GameTitle: op.GameTitle, LinkedFrom: op.LinkedFrom})
	if err != nil {
		return fmt.Errorf("encode operation: %w", err)
	}
	if err := r.q.RecordOperation(ctx, db.RecordOperationParams{
		UserID: r.in.UserID, UpdateID: r.in.UpdateID, Kind: string(op.Kind), TargetID: op.TargetID, Data: data, Now: r.now,
	}); err != nil {
		return fmt.Errorf("record operation: %w", err)
	}
	r.done = append(r.done, op)
	return nil
}

// ensureLibraryEntry returns the ID of the library entry of g, creating it and
// the game when they do not exist.
func (r *recorder) ensureLibraryEntry(ctx context.Context, g Game) (int64, error) {
	gameID, err := r.ensureGame(ctx, g)
	if err != nil {
		return 0, err
	}
	id, err := r.q.CreateLibraryEntry(ctx, db.CreateLibraryEntryParams{UserID: r.in.UserID, GameID: gameID, Now: r.now})
	if err == nil {
		return id, r.record(ctx, Operation{Kind: LibraryEntryCreated, TargetID: id})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = r.q.GetLibraryEntryID(ctx, db.GetLibraryEntryIDParams{UserID: r.in.UserID, GameID: gameID})
	}
	if err != nil {
		return 0, fmt.Errorf("ensure library entry: %w", err)
	}
	return id, nil
}

func (r *recorder) ensureGame(ctx context.Context, g Game) (int64, error) {
	row, kind, err := r.findOrCreateGame(ctx, g)
	if err != nil {
		return 0, fmt.Errorf("ensure game: %w", err)
	}
	r.gameID, r.title = row.ID, row.Title
	if kind == "" {
		return row.ID, nil
	}
	return row.ID, r.record(ctx, Operation{Kind: kind, TargetID: row.ID})
}

// findOrCreateGame returns the row of g and, if it had to be created, the kind
// of operation that was.
func (r *recorder) findOrCreateGame(ctx context.Context, g Game) (db.Game, Kind, error) {
	row, err := r.findGame(ctx, g)
	switch {
	case g.ID != 0 || !errors.Is(err, pgx.ErrNoRows):
		return row, "", err
	case !g.Manual():
		row, err = r.storeCatalogGame(ctx, g.Game, func(details catalog.Details) error {
			return r.q.CreateIGDBGame(ctx, db.CreateIGDBGameParams{IgdbID: details.IGDBID, Title: details.Title, Now: r.now})
		})
		return row, CatalogGameCreated, err
	default:
		row, err = r.q.CreateManualGame(ctx, db.CreateManualGameParams{Title: g.Title, Now: r.now})
		return row, ManualGameCreated, err
	}
}

// findGame returns the row of g, or pgx.ErrNoRows when it is not stored.
func (r *recorder) findGame(ctx context.Context, g Game) (db.Game, error) {
	switch {
	case g.ID != 0:
		return r.q.GetGame(ctx, g.ID)
	case !g.Manual():
		return r.q.GetGameByIGDBID(ctx, g.IGDBID)
	default:
		// The same title typed again is the same game.
		return r.q.FindManualLibraryGame(ctx, db.FindManualLibraryGameParams{UserID: r.in.UserID, Title: g.Title})
	}
}

// storeCatalogGame stores what the catalog tells about g, or what is already
// known from the search when it is unavailable, in the row that create makes.
//
// shortcut: the catalog is asked with the update's transaction open, upgrade
// when more than one user shares the bot.
func (r *recorder) storeCatalogGame(ctx context.Context, g catalog.Game, create func(catalog.Details) error) (db.Game, error) {
	details := catalog.Details{Game: g}
	var obtainedAt pgtype.Timestamptz
	found, err := r.catalog.Details(ctx, []int64{g.IGDBID})
	if err != nil && !errors.Is(err, catalog.ErrUnavailable) {
		return db.Game{}, err
	}
	if len(found) > 0 {
		details = found[0]
		if err == nil {
			obtainedAt = r.now
		}
	}

	if err := create(details); err != nil {
		return db.Game{}, err
	}
	return storeDetails(ctx, r.q, details, obtainedAt)
}

// storeDetails replaces what is stored about an existing game of the catalog,
// which is never the user's own data, with details. obtainedAt is null when
// they are incomplete.
func storeDetails(ctx context.Context, q *db.Queries, details catalog.Details, obtainedAt pgtype.Timestamptz) (db.Game, error) {
	row, err := q.UpdateIGDBGame(ctx, db.UpdateIGDBGameParams{
		IgdbID:            details.IGDBID,
		Title:             details.Title,
		Description:       optionalText(details.Description),
		CoverUrl:          optionalText(details.CoverURL),
		ReleaseYear:       pgtype.Int4{Int32: int32(details.Year), Valid: details.Year != 0},
		Genres:            jsonList(details.Genres),
		Themes:            jsonList(details.Themes),
		Platforms:         jsonList(details.Platforms),
		MetadataUpdatedAt: obtainedAt,
	})
	if err != nil {
		return db.Game{}, err
	}
	if err := q.DeleteIGDBCompletionEstimates(ctx, row.ID); err != nil {
		return db.Game{}, fmt.Errorf("delete completion estimates: %w", err)
	}
	for _, e := range details.CompletionEstimates {
		if err := q.CreateIGDBCompletionEstimate(ctx, db.CreateIGDBCompletionEstimateParams{
			GameID:          row.ID,
			Mode:            string(e.Mode),
			DurationSeconds: int64(e.Duration.Seconds()),
			Submissions:     pgtype.Int4{Int32: int32(e.Submissions), Valid: e.Submissions != 0},
			UpdatedAt:       pgtype.Timestamptz{Time: e.UpdatedAt, Valid: !e.UpdatedAt.IsZero()},
		}); err != nil {
			return db.Game{}, fmt.Errorf("store completion estimate: %w", err)
		}
	}
	return row, nil
}

// optionalText returns s, or null when it is empty.
func optionalText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// optionalDate returns day, or null when it is zero.
func optionalDate(day time.Time) pgtype.Date { return pgtype.Date{Time: day, Valid: !day.IsZero()} }

// jsonList encodes list, or returns nil, stored as null, when it is empty.
func jsonList(list []string) []byte {
	if len(list) == 0 {
		return nil
	}
	data, _ := json.Marshal(list) // strings always encode
	return data
}

// readList decodes what jsonList encoded.
func readList(data []byte) ([]string, error) {
	if data == nil {
		return nil, nil
	}
	var list []string
	err := json.Unmarshal(data, &list)
	return list, err
}
