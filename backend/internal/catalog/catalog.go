// Package catalog finds games in IGDB. Other packages use IGDB's IDs to tell
// games apart, but only this one talks to it.
package catalog

import (
	"context"
	"errors"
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

// Catalog searches games.
type Catalog interface {
	// Search returns the games matching title, the best matches first. It returns
	// ErrUnavailable when the catalog cannot answer.
	Search(ctx context.Context, title string) ([]Game, error)
}

// Unconfigured is the catalog of an installation without one.
type Unconfigured struct{}

// Search returns ErrUnavailable.
func (Unconfigured) Search(context.Context, string) ([]Game, error) { return nil, ErrUnavailable }
