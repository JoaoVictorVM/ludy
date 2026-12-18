// Package catalogtest provides an in-memory game catalog for tests.
package catalogtest

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
)

// Fake is a catalog.Catalog holding the games the test adds.
type Fake struct {
	mu          sync.Mutex
	games       []catalog.Details
	unavailable bool
	noEstimates bool
}

// Add puts games in the catalog.
func (f *Fake) Add(games ...catalog.Game) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range games {
		f.games = append(f.games, catalog.Details{Game: g})
	}
}

// AddDetails puts games in the catalog with all that it tells about them.
func (f *Fake) AddDetails(games ...catalog.Details) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.games = append(f.games, games...)
}

// SetUnavailable makes searches fail, or work again.
func (f *Fake) SetUnavailable(unavailable bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unavailable = unavailable
}

// SetEstimatesUnavailable makes Details fail after finding the games, without
// their completion estimates.
func (f *Fake) SetEstimatesUnavailable() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noEstimates = true
}

// Search returns the games whose title contains title, ignoring case, in the
// order they were added.
func (f *Fake) Search(_ context.Context, title string) ([]catalog.Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return nil, catalog.ErrUnavailable
	}
	var found []catalog.Game
	for _, g := range f.games {
		if strings.Contains(strings.ToLower(g.Title), strings.ToLower(title)) {
			found = append(found, g.Game)
		}
	}
	return found, nil
}

// Details returns the games with the given IDs.
func (f *Fake) Details(_ context.Context, ids []int64) ([]catalog.Details, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable {
		return nil, catalog.ErrUnavailable
	}
	var found []catalog.Details
	for _, g := range f.games {
		if slices.Contains(ids, g.IGDBID) {
			if f.noEstimates {
				g.CompletionEstimates = nil
			}
			found = append(found, g)
		}
	}
	if f.noEstimates {
		return found, catalog.ErrUnavailable
	}
	return found, nil
}
