// Package chamber tracks exclusive chamber occupancy for etch delivery.
package chamber

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Book records which session holds a chamber slot.
type Book struct {
	mu      sync.Mutex
	entries map[model.RoomID]model.PathLease
}

// NewBook creates an empty chamber booking table.
func NewBook() *Book {
	return &Book{entries: make(map[model.RoomID]model.PathLease)}
}

// Occupy records a lease for a room.
func (b *Book) Occupy(room model.RoomID, lease model.PathLease) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if existing, ok := b.entries[room]; ok && time.Now().Before(existing.Expires) {
		return fmt.Errorf("room %s occupied by %s", room, existing.Holder)
	}
	b.entries[room] = lease
	return nil
}

// Release clears occupancy for a room.
func (b *Book) Release(room model.RoomID) {
	b.mu.Lock()
	delete(b.entries, room)
	b.mu.Unlock()
}

// Held reports whether a room is currently occupied.
func (b *Book) Held(room model.RoomID) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	lease, ok := b.entries[room]
	return ok && time.Now().Before(lease.Expires)
}
