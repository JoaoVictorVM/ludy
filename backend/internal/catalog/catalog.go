// Package catalog finds games in IGDB. Other packages use IGDB's IDs to tell
// games apart, but only this one talks to it.
package catalog

import (
	"context"
	"errors"
	"time"
)

// ErrUnavailable means the catalog cannot answer now, for example because it is
// down or not configured. Games can still be registered manually.
var ErrUnavailable = errors.New("game catalog unavailable")

// Game is a game as the catalog describes it. Fields the catalog does not know
// are zero.
type Game struct {
	IGDBID    int64    `json:"igdb_id,omitempty"`
	Title     string   `json:"title"`
	Year      int      `json:"year,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	CoverURL  string   `json:"cover_url,omitempty"`
}

// Details is all that the catalog tells about a game. As in Game, what it does
// not know is zero.
type Details struct {
	Game
	Description string
	Genres      []string
	Themes      []string
	// CompletionEstimates holds at most one per mode.
	CompletionEstimates []CompletionEstimate
}

// CompletionMode is how much of a game a completion time covers.
type CompletionMode string

// The completion modes.
const (
	Story          CompletionMode = "story"
	StoryAndExtras CompletionMode = "story_and_extras"
	Complete       CompletionMode = "complete"
)

// CompletionEstimate is an estimate of how long a game takes.
type CompletionEstimate struct {
	Mode     CompletionMode
	Duration time.Duration
	// Submissions is how many players' times the estimates of the game come
	// from. IGDB does not tell them apart by mode.
	Submissions int
	// UpdatedAt is when IGDB last changed the estimate.
	UpdatedAt time.Time
}

// Catalog searches games. Its methods return ErrUnavailable when it cannot
// answer.
type Catalog interface {
	// Search returns the games matching title, the best matches first.
	Search(ctx context.Context, title string) ([]Game, error)
	// Details returns the games with the given IGDB IDs, 500 at most, in any
	// order. IDs the catalog does not have are left out. Games returned along
	// with ErrUnavailable lack the completion estimates.
	Details(ctx context.Context, ids []int64) ([]Details, error)
}

// Unconfigured is the catalog of an installation without one.
type Unconfigured struct{}

// Search returns ErrUnavailable.
func (Unconfigured) Search(context.Context, string) ([]Game, error) { return nil, ErrUnavailable }

// Details returns ErrUnavailable.
func (Unconfigured) Details(context.Context, []int64) ([]Details, error) {
	return nil, ErrUnavailable
}
