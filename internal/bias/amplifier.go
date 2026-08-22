// Package rf models the microwave amplifier chain for etch delivery.
package rf

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Amplifier drives the chamber RF chain from warmup through delivery.
type Amplifier struct {
	mu          sync.Mutex
	maxPowerKW  float64
	maxReflectW float64
	phase       model.RFPhase
	frequency   float64
	powerKW     float64
	forwardW    float64
	reflectW    float64
	online      bool
	updatedAt   time.Time
}

// NewAmplifier creates an idle RF amplifier chain.
func NewAmplifier(maxPowerKW, maxReflectW float64) *Amplifier {
	return &Amplifier{
		maxPowerKW:  maxPowerKW,
		maxReflectW: maxReflectW,
		phase:       model.RFIdle,
		frequency:   2856,
		online:      true,
		updatedAt:   time.Now().UTC(),
	}
}

// Status returns current RF chain health.
func (a *Amplifier) Status() model.RFStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return model.RFStatus{
		Phase:        a.phase,
		FrequencyMHz: a.frequency,
		PowerKW:      a.powerKW,
		ForwardW:     a.forwardW,
		ReflectedW:   a.reflectW,
		Online:       a.online,
		UpdatedAt:    a.updatedAt,
	}
}

// Warmup brings the chain to ready state.
func (a *Amplifier) Warmup(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.online {
		return fmt.Errorf("rf offline: %w", model.EtchRecoverable)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	a.phase = model.RFWarmup
	a.powerKW = a.maxPowerKW * 0.1
	a.forwardW = a.powerKW * 1000 * 0.95
	a.reflectW = a.powerKW * 1000 * 0.05
	if a.reflectW > a.maxReflectW {
		a.phase = model.RFFault
		return fmt.Errorf("reflect power high during warmup: %w", model.EtchRecoverable)
	}
	a.phase = model.RFReady
	a.updatedAt = time.Now().UTC()
	return nil
}

// Deliver applies RF power for etch delivery at the requested energy.
func (a *Amplifier) Deliver(ctx context.Context, energy model.EnergyMeV, rateGyMin float64) (float64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.online {
		return 0, fmt.Errorf("rf offline: %w", model.EtchRecoverable)
	}
	if a.phase != model.RFReady && a.phase != model.RFDeliver {
		if err := a.warmupLocked(ctx); err != nil {
			return 0, err
		}
	}
	select {
	case <-ctx.Done():
		return 0, fmt.Errorf("rf delivery cancelled: %w", ctx.Err())
	default:
	}
	scale := float64(energy) / 6.0
	if scale < 0.5 {
		scale = 0.5
	}
	demand := a.maxPowerKW * scale * (rateGyMin / 200)
	if demand > a.maxPowerKW {
		demand = a.maxPowerKW
	}
	a.powerKW = demand
	a.forwardW = demand * 1000 * 0.97
	a.reflectW = demand * 1000 * 0.03
	if a.reflectW > a.maxReflectW {
		a.phase = model.RFFault
		return 0, fmt.Errorf("reflect power exceeded: %w", model.EtchRecoverable)
	}
	a.phase = model.RFDeliver
	a.updatedAt = time.Now().UTC()
	return demand, nil
}

func (a *Amplifier) warmupLocked(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	a.phase = model.RFWarmup
	a.powerKW = a.maxPowerKW * 0.1
	a.forwardW = a.powerKW * 1000 * 0.95
	a.reflectW = a.powerKW * 1000 * 0.05
	if a.reflectW > a.maxReflectW {
		a.phase = model.RFFault
		return fmt.Errorf("reflect power high: %w", model.EtchRecoverable)
	}
	a.phase = model.RFReady
	a.updatedAt = time.Now().UTC()
	return nil
}

// Idle returns RF chain to ready idle.
func (a *Amplifier) Idle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.phase != model.RFFault {
		a.phase = model.RFReady
	}
	a.powerKW = 0
	a.forwardW = 0
	a.reflectW = 0
	a.updatedAt = time.Now().UTC()
}

// Abort faults the chain on emergency stop.
func (a *Amplifier) Abort() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.phase = model.RFIdle
	a.powerKW = 0
	a.forwardW = 0
	a.reflectW = 0
	a.updatedAt = time.Now().UTC()
}

// SetOnline toggles RF chain availability.
func (a *Amplifier) SetOnline(v bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.online = v
	a.updatedAt = time.Now().UTC()
}

// Classify maps RF errors to operator categories.
func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, model.EtchRecoverable) {
		return "recoverable"
	}
	return "fault"
}
