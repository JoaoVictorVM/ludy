package diary

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Statistics are the numbers of the whole diary. The playthroughs that a number
// leaves out lack the data behind it.
type Statistics struct {
	// Games counts those of the library that pass each of Everything,
	// InCollection, Wished, ToPlay, WithoutAccess and WithoutPlaythrough.
	Games        map[Filter]int
	Playthroughs int
	ByStatus     map[Status]int
	// Completed has the latest year first.
	Completed []CompletedInYear
	// Declared is the time of the playthroughs with a declared total, and Partial
	// the minimum known of those with only sessions.
	Declared, Partial PlaytimeSum
	// Rated counts the playthroughs with a rating.
	Rated int
	// AverageRating is that of the current ratings, zero when Rated is.
	AverageRating float64
}

// CompletedInYear counts the playthroughs first completed in a year.
type CompletedInYear struct {
	// Year is zero when unknown.
	Year         int
	Playthroughs int
}

// PlaytimeSum is the time played in some playthroughs.
type PlaytimeSum struct {
	Duration     time.Duration
	Playthroughs int
}

func (s *PlaytimeSum) add(d time.Duration) {
	s.Duration += d
	s.Playthroughs++
}

// Statistics returns the numbers of the user's diary.
func (d *Diary) Statistics(ctx context.Context, tx pgx.Tx, in Interaction) (Statistics, error) {
	s := Statistics{Games: map[Filter]int{}, ByStatus: map[Status]int{}}
	for _, f := range []Filter{Everything, InCollection, Wished, ToPlay, WithoutAccess, WithoutPlaythrough} {
		games, err := d.Games(ctx, tx, in, f, "")
		if err != nil {
			return Statistics{}, err
		}
		s.Games[f] = len(games)
	}

	q := db.New(tx)
	playthroughs, err := q.ListUserPlaythroughs(ctx, in.UserID)
	if err != nil {
		return Statistics{}, fmt.Errorf("list playthroughs of the user: %w", err)
	}
	s.Playthroughs = len(playthroughs)
	// shortcut: two queries per playthrough, read all times at once if thousands make it slow.
	for _, p := range playthroughs {
		s.ByStatus[Status(p.Status)]++
		played, err := d.Playtime(ctx, tx, in, p.ID)
		if err != nil {
			return Statistics{}, err
		}
		switch {
		case played.Partial:
			s.Partial.add(played.Duration)
		case played.Duration > 0:
			s.Declared.add(played.Duration)
		}
	}

	years, err := q.CountCompletedPlaythroughs(ctx, in.UserID)
	if err != nil {
		return Statistics{}, fmt.Errorf("count completed playthroughs: %w", err)
	}
	for _, y := range years {
		s.Completed = append(s.Completed, CompletedInYear{Year: int(y.Year), Playthroughs: int(y.Playthroughs)})
	}
	ratings, err := q.SummarizeRatings(ctx, in.UserID)
	if err != nil {
		return Statistics{}, fmt.Errorf("summarize ratings: %w", err)
	}
	s.Rated, s.AverageRating = int(ratings.Rated), ratings.Average
	return s, nil
}
