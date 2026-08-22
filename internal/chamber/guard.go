package chamber

import (
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Guard provides defer-safe exclusive chamber occupancy.
type Guard struct {
	mu   sync.Mutex
	book *Book
	room model.RoomID
	ttl  time.Duration
}

// NewGuard binds a guard to a room booking table.
func NewGuard(book *Book, room model.RoomID, ttl time.Duration) *Guard {
	return &Guard{book: book, room: room, ttl: ttl}
}

// Occupy acquires the chamber slot; release via the returned function (defer-safe).
func (g *Guard) Occupy(session model.SessionID, holder string) (release func(), err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.book == nil {
		return func() {}, nil
	}
	now := time.Now().UTC()
	if holder == "" {
		holder = "system"
	}
	lease := model.PathLease{
		SessionID: session,
		Holder:    holder,
		Acquired:  now,
		Expires:   now.Add(g.ttl),
	}
	if err := g.book.Occupy(g.room, lease); err != nil {
		return nil, err
	}
	released := false
	release = func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if released {
			return
		}
		released = true
		g.book.Release(g.room)
	}
	return release, nil
}

// Busy reports whether the guarded room is occupied.
func (g *Guard) Busy() bool {
	if g.book == nil {
		return false
	}
	return g.book.Held(g.room)
}
