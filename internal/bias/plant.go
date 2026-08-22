package bias

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

type Plant struct {
	mu sync.Mutex
	chamber string
	quenched bool
	voltageV float64
	online bool
}

func NewPlant(chamberID string) *Plant { return &Plant{chamber: chamberID, online: true} }

func (p *Plant) Precheck(ctx context.Context, room model.RoomID, energy model.EnergyMeV) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-ctx.Done():
		return fmt.Errorf("bias precheck cancelled: %w", ctx.Err())
	default:
	}
	if p.quenched {
		return fmt.Errorf("bias plant quenched for room %s: %w", room, model.MagnetQuench)
	}
	if energy < 1 {
		return fmt.Errorf("energy too low")
	}
	return nil
}

func (p *Plant) Apply(ctx context.Context, energy model.EnergyMeV) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-ctx.Done():
		return fmt.Errorf("bias apply cancelled: %w", ctx.Err())
	default:
	}
	if p.quenched {
		return fmt.Errorf("bias plant quenched: %w", model.MagnetQuench)
	}
	p.voltageV = float64(energy) * 100
	return nil
}

func (p *Plant) Quench(magnetID, reason string) error {
	p.mu.Lock()
	p.quenched = true
	p.voltageV = 0
	p.mu.Unlock()
	return fmt.Errorf("magnet %s quenched (%s): %w", magnetID, reason, model.MagnetQuench)
}

func (p *Plant) Quenched() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.quenched
}

func (p *Plant) Voltage() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.voltageV
}

type Monitor struct {
	mu sync.Mutex
	plant *Plant
}

func NewMonitor(plant *Plant) *Monitor { return &Monitor{plant: plant} }

func (m *Monitor) Online() bool {
	if m.plant == nil {
		return false
	}
	return !m.plant.Quenched()
}

func (m *Monitor) Sample(room model.RoomID) {
	_ = room
	_ = time.Now()
}
