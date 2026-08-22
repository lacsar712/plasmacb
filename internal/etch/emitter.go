// Package etch provides etch path coordination and emission primitives.
package etch

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Emitter emits etch-on side effects when the FSM permits delivery.
type Emitter interface {
	Emit(ctx context.Context, cmd model.EtchCommand) error
}

// CountingEmitter records how many etch pulses were emitted.
type CountingEmitter struct {
	count atomic.Int64
}

// NewCountingEmitter creates a diagnostic emitter.
func NewCountingEmitter(seed int64) *CountingEmitter {
	e := &CountingEmitter{}
	e.count.Store(seed)
	return e
}

// Emit increments the counter and succeeds.
func (e *CountingEmitter) Emit(_ context.Context, _ model.EtchCommand) error {
	e.count.Add(1)
	return nil
}

// Count returns emission count.
func (e *CountingEmitter) Count() int64 { return e.count.Load() }

// GuardedEmitter wraps an emitter with a mutex for serialized side effects.
type GuardedEmitter struct {
	mu      sync.Mutex
	inner   Emitter
	lastErr string
}

// NewGuardedEmitter wraps an inner emitter.
func NewGuardedEmitter(inner Emitter) *GuardedEmitter {
	return &GuardedEmitter{inner: inner}
}

// Emit serializes emission through the inner emitter.
func (g *GuardedEmitter) Emit(ctx context.Context, cmd model.EtchCommand) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.inner == nil {
		return nil
	}
	err := g.inner.Emit(ctx, cmd)
	if err != nil {
		g.lastErr = err.Error()
	}
	return err
}

// Classify maps etch delivery errors to operator categories.
func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, model.EtchRecoverable) {
		return "recoverable"
	}
	if errors.Is(err, model.PlasmaLimit) {
		return "limit"
	}
	if errors.Is(err, ErrMatchDrift) {
		return "drift"
	}
	return "fault"
}
