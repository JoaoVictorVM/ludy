package diary

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/storage/db"
)

// Rating is one the user gave to a playthrough.
type Rating struct {
	Value float64
	// Previous is the one it replaced as the current, nil when it is the first.
	Previous *float64
}

// ErrInvalidRating means that the rating is not one of ValidRating.
var ErrInvalidRating = errors.New("the rating is not from 0 to 10 in steps of 0.5")

// ValidRating reports whether value is from 0 to 10, in steps of 0.5.
func ValidRating(value float64) bool {
	return value >= 0 && value <= 10 && math.Mod(value, 0.5) == 0
}

// AddRating makes value the current rating of the playthrough of g with the given
// ID, keeping the earlier ones. With no ID, for a game without playthroughs, it
// creates one as AddMilestone does. It fails with ErrInvalidRating.
func (d *Diary) AddRating(ctx context.Context, tx pgx.Tx, in Interaction, g Game, id int64, value float64) ([]Operation, error) {
	if !ValidRating(value) {
		return nil, ErrInvalidRating
	}
	r := d.recorder(tx, in)
	id, err := r.ensurePlaythrough(ctx, g, id)
	if err != nil {
		return nil, err
	}
	rating := Rating{Value: value}
	previous, err := r.q.GetCurrentRating(ctx, id)
	if err == nil {
		rating.Previous = &previous
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get current rating: %w", err)
	}
	ratingID, err := r.q.CreateRating(ctx, db.CreateRatingParams{PlaythroughID: id, Rating: value, Now: r.now})
	if err != nil {
		return nil, fmt.Errorf("create rating: %w", err)
	}
	if err := r.record(ctx, Operation{Kind: RatingCreated, TargetID: ratingID, Rating: rating}); err != nil {
		return nil, err
	}
	return r.done, nil
}
