package diary

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// PlayedTime is a time the user told to have played: a session or the total so
// far.
type PlayedTime struct {
	Duration time.Duration
	// OccurredOn is the user's day of the session, or on which the total was that,
	// zero when unknown.
	OccurredOn time.Time
}

// Playtime is how long a playthrough was played, as far as it is known.
type Playtime struct {
	// Duration is zero when nothing was told.
	Duration time.Duration
	// Partial means that it is only a minimum, since no total was ever declared.
	Partial bool
}

// AddSession registers a session in the playthrough of g with the given ID.
func (d *Diary) AddSession(ctx context.Context, tx pgx.Tx, in Interaction, g Game, id int64, t PlayedTime) ([]Operation, error) {
	r := d.recorder(tx, in)
	if _, _, err := r.findPlaythrough(ctx, g, id); err != nil {
		return nil, err
	}
	sessionID, err := r.q.CreatePlaySession(ctx, db.CreatePlaySessionParams{
		PlaythroughID: id, DurationSeconds: int64(t.Duration.Seconds()), OccurredOn: optionalDate(t.OccurredOn), Now: r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: PlaySessionCreated, TargetID: sessionID, Time: t}); err != nil {
		return nil, err
	}
	return r.done, nil
}

// DeclareTotal registers the total time played so far in the playthrough of g
// with the given ID.
func (d *Diary) DeclareTotal(ctx context.Context, tx pgx.Tx, in Interaction, g Game, id int64, t PlayedTime) ([]Operation, error) {
	r := d.recorder(tx, in)
	if _, _, err := r.findPlaythrough(ctx, g, id); err != nil {
		return nil, err
	}
	totalID, err := r.q.CreatePlaytimeTotal(ctx, db.CreatePlaytimeTotalParams{
		PlaythroughID: id, DurationSeconds: int64(t.Duration.Seconds()), OccurredOn: optionalDate(t.OccurredOn), Now: r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("create total: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: PlaytimeTotalCreated, TargetID: totalID, Time: t}); err != nil {
		return nil, err
	}
	return r.done, nil
}

// Playtime returns how long the playthrough with the given ID was played.
func (d *Diary) Playtime(ctx context.Context, tx pgx.Tx, in Interaction, id int64) (Playtime, error) {
	q := db.New(tx)
	sessionRows, err := q.ListPlaySessions(ctx, id)
	if err != nil {
		return Playtime{}, fmt.Errorf("list sessions: %w", err)
	}
	totalRows, err := q.ListPlaytimeTotals(ctx, id)
	if err != nil {
		return Playtime{}, fmt.Errorf("list totals: %w", err)
	}
	// The day it was recorded stands for an unknown one.
	played := func(seconds int64, occurredOn pgtype.Date, recordedAt pgtype.Timestamptz) PlayedTime {
		t := PlayedTime{Duration: time.Duration(seconds) * time.Second, OccurredOn: occurredOn.Time}
		if !occurredOn.Valid {
			t.OccurredOn = in.Day(recordedAt.Time)
		}
		return t
	}
	var sessions, totals []PlayedTime
	for _, s := range sessionRows {
		sessions = append(sessions, played(s.DurationSeconds, s.OccurredOn, s.RecordedAt))
	}
	for _, t := range totalRows {
		totals = append(totals, played(t.DurationSeconds, t.OccurredOn, t.RecordedAt))
	}
	return playtimeOf(sessions, totals), nil
}

// playtimeOf returns the latest total plus the sessions of later days, since the
// total already contains the others. Without a total, the sessions are all that
// is known. Both lists are in the order told and have every day filled in.
func playtimeOf(sessions, totals []PlayedTime) Playtime {
	var latest PlayedTime
	for _, t := range totals {
		if !t.OccurredOn.Before(latest.OccurredOn) {
			latest = t
		}
	}
	duration := latest.Duration
	for _, s := range sessions {
		if s.OccurredOn.After(latest.OccurredOn) {
			duration += s.Duration
		}
	}
	return Playtime{Duration: duration, Partial: len(totals) == 0 && duration > 0}
}
