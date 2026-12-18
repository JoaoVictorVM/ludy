// Package catalogtest provides an in-memory game catalog for tests.
package catalogtest

import (
	"context"
	"strings"
	"sync"

	"github.com/JoaoVictorVM/ludy/backend/internal/catalog"
)

// Fake is a catalog.Catalog holding the games the test adds.
type Fake struct {
	mu          sync.Mutex
	games       []catalog.Game
	unavailable bool
}

// Add puts games in the catalog.
func (f *Fake) Add(games ...catalog.Game) {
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
			found = append(found, g)
		}
	}
	return found, nil
}
