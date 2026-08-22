// Package alarm maintains operator-facing chamber alarms.
package alarm

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Bus is a bounded active/historical alarm store.
type Bus struct {
	mu       sync.Mutex
	active   map[string]model.AlarmEvent
	history  []model.AlarmEvent
	capacity int
	seq      int
}

// NewBus creates an alarm bus.
func NewBus(capacity int) *Bus {
	if capacity < 16 {
		capacity = 16
	}
	return &Bus{
		active:   make(map[string]model.AlarmEvent),
		history:  make([]model.AlarmEvent, 0, capacity),
		capacity: capacity,
	}
}

// Raise inserts or refreshes an active alarm.
func (b *Bus) Raise(code, message, chamberID string, sev model.AlarmSeverity) model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	if existing, ok := b.active[code]; ok {
		existing.Message = message
		existing.RaisedAt = time.Now().UTC()
		b.active[code] = existing
		return existing
	}
	b.seq++
	ev := model.AlarmEvent{
		ID:       fmt.Sprintf("alm-%d", b.seq),
		Code:     code,
		Severity: sev,
		Message:  message,
		ChamberID:  chamberID,
		RaisedAt: time.Now().UTC(),
		Active:   true,
	}
	b.active[code] = ev
	b.pushHistoryLocked(ev)
	return ev
}

// Clear deactivates an alarm by code.
func (b *Bus) Clear(code string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	ev, ok := b.active[code]
	if !ok {
		return false
	}
	now := time.Now().UTC()
	ev.Active = false
	ev.ClearedAt = &now
	delete(b.active, code)
	b.pushHistoryLocked(ev)
	return true
}

// ActiveCount returns number of active alarms.
func (b *Bus) ActiveCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.active)
}

// ListActive returns a copy of active alarms.
func (b *Bus) ListActive() []model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]model.AlarmEvent, 0, len(b.active))
	for _, ev := range b.active {
		out = append(out, ev)
	}
	return out
}

// History returns a copy of recent alarm events.
func (b *Bus) History() []model.AlarmEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]model.AlarmEvent, len(b.history))
	copy(out, b.history)
	return out
}

func (b *Bus) pushHistoryLocked(ev model.AlarmEvent) {
	b.history = append(b.history, ev)
	if len(b.history) > b.capacity {
		b.history = b.history[len(b.history)-b.capacity:]
	}
}

// RaiseProfileImbalance helper for plasma band violations.
func (b *Bus) RaiseProfileImbalance(chamberID string, rooms []model.RoomID) {
	msg := fmt.Sprintf("etch profile imbalance on rooms %v", rooms)
	b.Raise("PROFILE_IMBALANCE", msg, chamberID, model.SeverityCritical)
}

// RaisePlasmaLimit helper when PlasmaLimit surfaces.
func (b *Bus) RaisePlasmaLimit(chamberID string, room model.RoomID) {
	b.Raise("DOSE_LIMIT", fmt.Sprintf("plasma limit exceeded in room %s", room), chamberID, model.SeverityCritical)
}

// RaiseMagnetQuench helper for quench events.
func (b *Bus) RaiseMagnetQuench(chamberID, magnetID string) {
	b.Raise("MAGNET_QUENCH", fmt.Sprintf("magnet %s quenched", magnetID), chamberID, model.SeverityCritical)
}

// RaiseEStop helper for emergency stop.
func (b *Bus) RaiseEStop(chamberID string) {
	b.Raise("ESTOP", "emergency stop engaged — etch inhibited", chamberID, model.SeverityCritical)
}
