// Package rfdrive models high-power microwave source units on the chamber.
package rfdrive

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Unit is one rfdrive microwave power source.
type Unit struct {
	mu           sync.Mutex
	id           string
	etchCurrentA float64
	bodyTempC    float64
	maxTempC     float64
	online       bool
	warmed       bool
	updatedAt    time.Time
}

// NewUnit creates a rfdrive in cold standby.
func NewUnit(id string, maxTempC float64) *Unit {
	return &Unit{
		id:       id,
		maxTempC: maxTempC,
		online:   true,
		updatedAt: time.Now().UTC(),
	}
}

// Reading returns current telemetry.
func (u *Unit) Reading() model.RFDriveReading {
	u.mu.Lock()
	defer u.mu.Unlock()
	return model.RFDriveReading{
		UnitID:       u.id,
		EtchCurrentA: u.etchCurrentA,
		BodyTempC:    u.bodyTempC,
		Online:       u.online,
		At:           u.updatedAt,
	}
}

// Warmup raises body temperature to operating point.
// Caller cancel must abort mid-sequence so interlock revoke stops RF climb.
func (u *Unit) Warmup(ctx context.Context, duration time.Duration) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.online {
		return fmt.Errorf("rfdrive %s offline", u.id)
	}
	steps := int(duration / time.Second)
	if steps < 1 {
		steps = 1
	}
	pulse := duration / time.Duration(steps)
	if pulse <= 0 {
		pulse = time.Millisecond
	}
	for i := 0; i < steps; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pulse):
		}
		u.bodyTempC += (u.maxTempC * 0.8) / float64(steps)
		u.etchCurrentA += 0.5
	}
	u.warmed = true
	u.updatedAt = time.Now().UTC()
	return nil
}

// Deliver sets etch current for RF generation.
func (u *Unit) Deliver(currentA float64) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.online {
		return fmt.Errorf("rfdrive %s offline", u.id)
	}
	if !u.warmed {
		return fmt.Errorf("rfdrive %s not warmed", u.id)
	}
	if currentA < 0 || currentA > 10 {
		return fmt.Errorf("etch current %.2f A out of range", currentA)
	}
	u.etchCurrentA = currentA
	if u.bodyTempC > u.maxTempC {
		u.online = false
		return fmt.Errorf("rfdrive %s over-temp: %w", u.id, model.EtchRecoverable)
	}
	u.updatedAt = time.Now().UTC()
	return nil
}

// SetOnline toggles unit availability.
func (u *Unit) SetOnline(v bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.online = v
	u.updatedAt = time.Now().UTC()
}

// Warmed reports whether warmup completed.
func (u *Unit) Warmed() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.warmed
}

// ID returns unit identifier.
func (u *Unit) ID() string { return u.id }

// Plant coordinates multiple rfdrive units with redundancy.
type Plant struct {
	mu    sync.RWMutex
	units map[string]*Unit
}

// NewPlant creates an empty rfdrive plant.
func NewPlant() *Plant {
	return &Plant{units: make(map[string]*Unit)}
}

// Register adds a unit.
func (p *Plant) Register(u *Unit) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.units[u.ID()] = u
}

// WarmAll warms all online units.
func (p *Plant) WarmAll(ctx context.Context, d time.Duration) error {
	p.mu.RLock()
	list := make([]*Unit, 0, len(p.units))
	for _, u := range p.units {
		list = append(list, u)
	}
	p.mu.RUnlock()
	for _, u := range list {
		if err := u.Warmup(ctx, d); err != nil {
			return fmt.Errorf("rfdrive warm: %w", err)
		}
	}
	return nil
}

// Healthy reports whether at least one warmed unit is online.
func (p *Plant) Healthy() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, u := range p.units {
		r := u.Reading()
		if r.Online && u.Warmed() {
			return true
		}
	}
	return false
}

// Readings returns telemetry for all units.
func (p *Plant) Readings() []model.RFDriveReading {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]model.RFDriveReading, 0, len(p.units))
	for _, u := range p.units {
		out = append(out, u.Reading())
	}
	return out
}
