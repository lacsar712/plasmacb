// Package recipe loads chamber recipes with staleness detection.
package recipe

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/store"
)

// ErrStaleRecipe indicates the loaded recipe is older than the allowed window.
var ErrStaleRecipe = errors.New("stale recipe")

// Loader reads recipes from the store and enforces freshness.
type Loader struct {
	mu       sync.Mutex
	store    *store.RecipeStore
	maxAge   time.Duration
	loadedAt map[model.RoomID]time.Time
}

// NewLoader creates a recipe loader bound to a store.
func NewLoader(st *store.RecipeStore, maxAge time.Duration) *Loader {
	if maxAge <= 0 {
		maxAge = 5 * time.Minute
	}
	return &Loader{store: st, maxAge: maxAge, loadedAt: make(map[model.RoomID]time.Time)}
}

// Load fetches the recipe for a room and rejects stale records.
func (l *Loader) Load(room model.RoomID, now time.Time) (store.RecipeRecord, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.store == nil {
		return store.RecipeRecord{}, fmt.Errorf("recipe store missing")
	}
	snap := l.store.RecipeSnapshot()
	rec, ok := snap[room]
	if !ok {
		return store.RecipeRecord{}, fmt.Errorf("recipe for room %s not found", room)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	age := now.Sub(rec.UpdatedAt)
	if age > l.maxAge {
		return store.RecipeRecord{}, fmt.Errorf("room %s recipe age %s exceeds %s: %w",
			room, age, l.maxAge, ErrStaleRecipe)
	}
	l.loadedAt[room] = now
	return rec, nil
}
