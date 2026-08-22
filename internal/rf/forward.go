package rf

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

type Amplifier struct {
	mu sync.Mutex
	maxPowerKW float64
	guard *ReflectGuard
	phase model.RFPhase
	frequency float64
	powerKW float64
	forwardW float64
	reflectW float64
	online bool
	updatedAt time.Time
}

func NewAmplifier(maxPowerKW, maxReflectW float64) *Amplifier {
	return &Amplifier{maxPowerKW: maxPowerKW, guard: NewReflectGuard(maxReflectW), phase: model.RFIdle, frequency: 2856, online: true, updatedAt: time.Now().UTC()}
}

func (a *Amplifier) Status() model.RFStatus {
	a.mu.Lock(); defer a.mu.Unlock()
	return model.RFStatus{Phase: a.phase, FrequencyMHz: a.frequency, PowerKW: a.powerKW, ForwardW: a.forwardW, ReflectedW: a.reflectW, Online: a.online, UpdatedAt: a.updatedAt}
}

func (a *Amplifier) Deliver(ctx context.Context, energy model.EnergyMeV, rateGyMin float64) (float64, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	if !a.online { return 0, fmt.Errorf("rf offline: %w", model.EtchRecoverable) }
	if a.phase != model.RFReady && a.phase != model.RFDeliver {
		if err := a.warmupLocked(ctx); err != nil { return 0, err }
	}
	select { case <-ctx.Done(): return 0, fmt.Errorf("rf delivery cancelled: %w", ctx.Err()); default: }
	scale := float64(energy) / 6.0
	if scale < 0.5 { scale = 0.5 }
	demand := a.maxPowerKW * scale * (rateGyMin / 200)
	if demand > a.maxPowerKW { demand = a.maxPowerKW }
	a.powerKW = demand
	a.forwardW = demand * 1000 * 0.97
	a.reflectW = demand * 1000 * 0.03
	if err := a.guard.Check(a.reflectW); err != nil { a.phase = model.RFFault; return 0, err }
	a.phase = model.RFDeliver
	a.updatedAt = time.Now().UTC()
	return demand, nil
}

func (a *Amplifier) warmupLocked(ctx context.Context) error {
	select { case <-ctx.Done(): return ctx.Err(); default: }
	a.phase = model.RFWarmup
	a.powerKW = a.maxPowerKW * 0.1
	a.forwardW = a.powerKW * 1000 * 0.95
	a.reflectW = a.powerKW * 1000 * 0.05
	if err := a.guard.Check(a.reflectW); err != nil { a.phase = model.RFFault; return fmt.Errorf("reflect power high: %w", err) }
	a.phase = model.RFReady
	a.updatedAt = time.Now().UTC()
	return nil
}

func (a *Amplifier) Idle() { a.mu.Lock(); defer a.mu.Unlock(); if a.phase != model.RFFault { a.phase = model.RFReady }; a.powerKW, a.forwardW, a.reflectW = 0, 0, 0; a.updatedAt = time.Now().UTC() }
func (a *Amplifier) Abort() { a.mu.Lock(); defer a.mu.Unlock(); a.phase = model.RFIdle; a.powerKW, a.forwardW, a.reflectW = 0, 0, 0; a.updatedAt = time.Now().UTC() }

func Classify(err error) string {
	if err == nil { return "" }
	if errors.Is(err, model.EtchRecoverable) || errors.Is(err, ErrRFReflect) { return "recoverable" }
	return "fault"
}
