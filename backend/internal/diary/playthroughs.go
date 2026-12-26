package diary

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Status is the state of a playthrough.
type Status string

// The states of a playthrough. It is open in the first two.
const (
	StatusPlaying   Status = "playing"
	StatusPaused    Status = "paused"
	StatusAbandoned Status = "abandoned"
	StatusFinished  Status = "finished"
)

// EventKind is what happened in a playthrough.
type EventKind string

// The kinds of event. Started and Replayed both begin a playthrough, the latter
// of a game the user says to have played before. The others change one.
const (
	Started   EventKind = "started"
	Replayed  EventKind = "replayed"
	Paused    EventKind = "paused"
	Abandoned EventKind = "abandoned"
	Finished  EventKind = "finished"
	Resumed   EventKind = "resumed"
)

// The milestones, events that never change the state of a playthrough. Completed
// is reaching the end of the game, whether or not the user goes on playing.
const (
	Completed      EventKind = "completed"
	Platinum       EventKind = "platinum"
	HundredPercent EventKind = "hundred_percent"
)

// Milestone reports whether k is a milestone.
func (k EventKind) Milestone() bool { return k == Completed || k == Platinum || k == HundredPercent }

// transitions tells, of each event that is not a milestone, the states it may
// happen in, none when it begins a playthrough, and the one it leads to.
var transitions = map[EventKind]struct {
	from []Status
	to   Status
}{
	Started:   {to: StatusPlaying},
	Replayed:  {to: StatusPlaying},
	Paused:    {from: []Status{StatusPlaying}, to: StatusPaused},
	Abandoned: {from: []Status{StatusPlaying, StatusPaused}, to: StatusAbandoned},
	Finished:  {from: []Status{StatusPlaying, StatusPaused}, to: StatusFinished},
	Resumed:   {from: []Status{StatusPaused, StatusAbandoned, StatusFinished}, to: StatusPlaying},
}

// Event is something that happened in a playthrough.
type Event struct {
	Kind EventKind
	// OccurredOn is the user's day it happened, zero when unknown.
	OccurredOn time.Time
	// Reason is optional, and only for Paused, Abandoned and Resumed.
	Reason string
}

// Playthrough is one experience of playing a game.
type Playthrough struct {
	ID     int64
	Status Status
	// StartedOn and ChangedOn, the day of the last change of state, are zero when unknown.
	StartedOn time.Time
	ChangedOn time.Time
}

// Open reports whether the user is playing it or intends to go on.
func (p Playthrough) Open() bool { return p.Status == StatusPlaying || p.Status == StatusPaused }

// History is every playthrough of a game, the oldest first. At most one is open.
type History []Playthrough

// Open returns the open playthrough, if any.
func (h History) Open() (Playthrough, bool) {
	i := slices.IndexFunc(h, Playthrough.Open)
	if i < 0 {
		return Playthrough{}, false
	}
	return h[i], true
}

// Candidates returns the playthroughs an event that changes one may be about:
// only the open one whenever it may happen to it.
func (h History) Candidates(kind EventKind) []Playthrough {
	var all []Playthrough
	for _, p := range h {
		if !slices.Contains(transitions[kind].from, p.Status) {
			continue
		}
		if p.Open() {
			return []Playthrough{p}
		}
		all = append(all, p)
	}
	return all
}

// ForRecord returns the playthroughs a milestone, a rating or the time played may
// be about: only the open one when there is one.
func (h History) ForRecord() []Playthrough {
	if open, ok := h.Open(); ok {
		return []Playthrough{open}
	}
	return h
}

var (
	// ErrOpenPlaythrough means that the game has another playthrough open, which
	// has to be finished or abandoned first.
	ErrOpenPlaythrough = errors.New("the game has another open playthrough")
	// ErrInvalidTransition means that the event cannot happen to the playthrough
	// in its current state.
	ErrInvalidTransition = errors.New("the event cannot happen to the playthrough")
	// ErrPlaythroughNotTold means that the game has playthroughs and it was not
	// told which one the record is about.
	ErrPlaythroughNotTold = errors.New("which playthrough was not told")
)

// Playthroughs returns the playthroughs of a game, none when it is not in the
// user's library.
func (d *Diary) Playthroughs(ctx context.Context, tx pgx.Tx, in Interaction, g Game) (History, error) {
	return d.recorder(tx, in).playthroughs(ctx, g)
}

// StartPlaythrough begins a new playthrough of a game with e, Started or
// Replayed, adding the game to the library if needed and leaving earlier
// playthroughs as they are. It resolves the active intention to play the game.
// It fails with ErrOpenPlaythrough when there is one open.
func (d *Diary) StartPlaythrough(ctx context.Context, tx pgx.Tx, in Interaction, g Game, e Event) ([]Operation, error) {
	r := d.recorder(tx, in)
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return nil, err
	}
	id, err := r.createPlaythrough(ctx, entryID, StatusPlaying)
	if err != nil {
		return nil, err
	}
	if err := r.recordEvent(ctx, id, e); err != nil {
		return nil, err
	}
	resolved, err := r.q.ResolvePlayLaterEntries(ctx, entryID)
	if err != nil {
		return nil, fmt.Errorf("resolve play later entries: %w", err)
	}
	for _, id := range resolved {
		if err := r.record(ctx, Operation{Kind: PlayLaterResolved, TargetID: id}); err != nil {
			return nil, err
		}
	}
	return r.done, nil
}

// ChangePlaythrough registers e, of any kind but those that begin a playthrough,
// in the playthrough of g with the given ID. It fails with ErrInvalidTransition
// when e cannot happen to it and, when resuming, with ErrOpenPlaythrough when
// another one is open.
func (d *Diary) ChangePlaythrough(ctx context.Context, tx pgx.Tx, in Interaction, g Game, id int64, e Event) ([]Operation, error) {
	r := d.recorder(tx, in)
	current, history, err := r.findPlaythrough(ctx, g, id)
	if err != nil {
		return nil, err
	}
	change := transitions[e.Kind]
	if !slices.Contains(change.from, current.Status) {
		return nil, ErrInvalidTransition
	}
	// Only resuming can happen to one that is not the open one.
	if open, ok := history.Open(); ok && open.ID != id {
		return nil, ErrOpenPlaythrough
	}
	if err := r.q.SetPlaythroughStatus(ctx, db.SetPlaythroughStatusParams{ID: id, Status: string(change.to)}); err != nil {
		return nil, fmt.Errorf("change playthrough: %w", err)
	}
	if err := r.recordEvent(ctx, id, e); err != nil {
		return nil, err
	}
	return r.done, nil
}

// AddMilestone registers e, a milestone, in the playthrough of g with the given
// ID, whatever its state. With no ID, for a game without playthroughs, it creates
// a finished one whose days are unknown, adding the game to the library if needed.
func (d *Diary) AddMilestone(ctx context.Context, tx pgx.Tx, in Interaction, g Game, id int64, e Event) ([]Operation, error) {
	if !e.Kind.Milestone() {
		return nil, fmt.Errorf("%s is not a milestone", e.Kind)
	}
	r := d.recorder(tx, in)
	id, err := r.ensurePlaythrough(ctx, g, id)
	if err != nil {
		return nil, err
	}
	if err := r.recordEvent(ctx, id, e); err != nil {
		return nil, err
	}
	return r.done, nil
}

// ensurePlaythrough returns the ID of the playthrough of g that a milestone or
// rating is about: the given one or, with no ID, the one it creates.
func (r *recorder) ensurePlaythrough(ctx context.Context, g Game, id int64) (int64, error) {
	if id == 0 {
		return r.createPastPlaythrough(ctx, g)
	}
	_, _, err := r.findPlaythrough(ctx, g, id)
	return id, err
}

// createPastPlaythrough creates the finished playthrough that holds what is told
// about a game without any. It fails with ErrPlaythroughNotTold when g has some.
func (r *recorder) createPastPlaythrough(ctx context.Context, g Game) (int64, error) {
	history, err := r.playthroughs(ctx, g)
	if err != nil {
		return 0, err
	}
	if len(history) > 0 {
		return 0, ErrPlaythroughNotTold
	}
	entryID, err := r.ensureLibraryEntry(ctx, g)
	if err != nil {
		return 0, err
	}
	return r.createPlaythrough(ctx, entryID, StatusFinished)
}

func (r *recorder) createPlaythrough(ctx context.Context, entryID int64, s Status) (int64, error) {
	id, err := r.q.CreatePlaythrough(ctx, db.CreatePlaythroughParams{LibraryEntryID: entryID, Status: string(s), Now: r.now})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrOpenPlaythrough
	}
	if err != nil {
		return 0, fmt.Errorf("create playthrough: %w", err)
	}
	return id, r.record(ctx, Operation{Kind: PlaythroughCreated, TargetID: id, Status: s})
}

// findPlaythrough returns the playthrough of g with the given ID, which the
// changes will be about, and all those of the game.
func (r *recorder) findPlaythrough(ctx context.Context, g Game, id int64) (Playthrough, History, error) {
	row, err := r.findGame(ctx, g)
	if err != nil {
		return Playthrough{}, nil, fmt.Errorf("find game: %w", err)
	}
	r.gameID, r.title = row.ID, row.Title
	history, err := r.history(ctx, row.ID)
	if err != nil {
		return Playthrough{}, nil, err
	}
	i := slices.IndexFunc(history, func(p Playthrough) bool { return p.ID == id })
	if i < 0 {
		return Playthrough{}, nil, fmt.Errorf("the game has no playthrough %d", id)
	}
	return history[i], history, nil
}

// recordEvent adds e to the history of a playthrough.
func (r *recorder) recordEvent(ctx context.Context, playthroughID int64, e Event) error {
	id, err := r.q.CreatePlaythroughEvent(ctx, db.CreatePlaythroughEventParams{
		PlaythroughID: playthroughID,
		Kind:          string(e.Kind),
		OccurredOn:    optionalDate(e.OccurredOn),
		Reason:        optionalText(e.Reason),
		Now:           r.now,
	})
	if err != nil {
		return fmt.Errorf("create playthrough event: %w", err)
	}
	return r.record(ctx, Operation{Kind: PlaythroughEventCreated, TargetID: id, Event: e})
}

// playthroughs is Diary.Playthroughs.
func (r *recorder) playthroughs(ctx context.Context, g Game) (History, error) {
	row, err := r.findGame(ctx, g)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find game: %w", err)
	}
	return r.history(ctx, row.ID)
}

func (r *recorder) history(ctx context.Context, gameID int64) (History, error) {
	rows, err := r.q.ListPlaythroughs(ctx, db.ListPlaythroughsParams{UserID: r.in.UserID, GameID: gameID})
	if err != nil {
		return nil, fmt.Errorf("list playthroughs: %w", err)
	}
	history := make(History, len(rows))
	for i, p := range rows {
		// The time of a null date is zero.
		history[i] = Playthrough{ID: p.ID, Status: Status(p.Status), StartedOn: p.StartedOn.Time, ChangedOn: p.ChangedOn.Time}
	}
	return history, nil
}
