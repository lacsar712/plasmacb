// Package magnet models bending magnets and quench detection on the etch line.
package magnet

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// BendMagnet tracks one superconducting bending magnet segment.
type BendMagnet struct {
	mu        sync.Mutex
	id        string
	maxFieldT float64
	fieldT    float64
	currentA  float64
	quenched  bool
	updatedAt time.Time
}

// NewBendMagnet creates a magnet in nominal state.
func NewBendMagnet(id string, maxFieldT float64) *BendMagnet {
	return &BendMagnet{
		id:        id,
		maxFieldT: maxFieldT,
		fieldT:    0,
		currentA:  0,
		updatedAt: time.Now().UTC(),
	}
}

// State returns a copy of magnet telemetry.
func (m *BendMagnet) State() model.MagnetState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return model.MagnetState{
		MagnetID:  m.id,
		FieldT:    m.fieldT,
		CurrentA:  m.currentA,
		Quenched:  m.quenched,
		UpdatedAt: m.updatedAt,
	}
}

// SetField applies a target field in tesla.
func (m *BendMagnet) SetField(fieldT float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quenched {
		return fmt.Errorf("magnet %s quenched: %w", m.id, model.MagnetQuench)
	}
	if fieldT < 0 || fieldT > m.maxFieldT {
		return fmt.Errorf("field %.3f T out of range for %s", fieldT, m.id)
	}
	m.fieldT = fieldT
	m.currentA = fieldT * 500
	m.updatedAt = time.Now().UTC()
	return nil
}

// Quench simulates a quench event and latches fault.
func (m *BendMagnet) Quench(reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quenched = true
	m.fieldT = 0
	m.currentA = 0
	m.updatedAt = time.Now().UTC()
	return fmt.Errorf("magnet %s quench (%s): %w", m.id, reason, model.MagnetQuench)
}

// ClearQuench resets magnet after maintenance (operator action).
func (m *BendMagnet) ClearQuench() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.quenched = false
	m.updatedAt = time.Now().UTC()
}

// Quenched reports quench latch.
func (m *BendMagnet) Quenched() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.quenched
}

// Rack holds multiple bending magnets on one etch line.
type Rack struct {
	mu      sync.RWMutex
	magnets map[string]*BendMagnet
}

// NewRack creates an empty magnet rack.
func NewRack() *Rack {
	return &Rack{magnets: make(map[string]*BendMagnet)}
}

// Register adds a magnet to the rack.
func (r *Rack) Register(m *BendMagnet) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.magnets[m.id] = m
}

// AllStates returns telemetry for all magnets.
func (r *Rack) AllStates() []model.MagnetState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]model.MagnetState, 0, len(r.magnets))
	for _, m := range r.magnets {
		out = append(out, m.State())
	}
	return out
}

// AnyQuenched reports whether any magnet is quenched.
func (r *Rack) AnyQuenched() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, m := range r.magnets {
		if m.Quenched() {
			return true
		}
	}
	return false
}

// SetAllFields applies the same field to all registered magnets.
func (r *Rack) SetAllFields(fieldT float64) error {
	r.mu.RLock()
	mags := make([]*BendMagnet, 0, len(r.magnets))
	for _, m := range r.magnets {
		mags = append(mags, m)
	}
	r.mu.RUnlock()
	for _, m := range mags {
		if err := m.SetField(fieldT); err != nil {
			return fmt.Errorf("rack set field: %w", err)
		}
	}
	return nil
}

// Quench forces a named magnet into quench and returns the wrapped sentinel error.
func (r *Rack) Quench(id, reason string) error {
	r.mu.RLock()
	m, ok := r.magnets[id]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown magnet %s", id)
	}
	return m.Quench(reason)
}

// Classify maps magnet errors to operator categories.
func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, model.MagnetQuench) {
		return "quench"
	}
	return "fault"
}
