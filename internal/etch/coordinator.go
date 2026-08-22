// Package etch coordinates exclusive etch path leases with defer-safe mutex handling.
package etch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/bias"
	"github.com/lacsar712/plasmacb/internal/chamber"
	"github.com/lacsar712/plasmacb/internal/matcher"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/rf"
)

// Coordinator serializes etch delivery cycles so early returns never leave the lock held.
type Coordinator struct {
	mu     sync.Mutex
	guard  *chamber.Guard
	ttl    time.Duration
	rfAmp  *rf.Amplifier
	plasma *plasma.Service
	bias   *bias.Plant
	tuner  *matcher.Tuner
	room   model.RoomID
	lastErr string
	cycles int
}

// NewCoordinator builds a etch path coordinator.
func NewCoordinator(ttl time.Duration, rfAmp *rf.Amplifier, plasmaSvc *plasma.Service, room model.RoomID) *Coordinator {
	book := chamber.NewBook()
	return &Coordinator{
		ttl:    ttl,
		rfAmp:  rfAmp,
		plasma: plasmaSvc,
		room:   room,
		guard:  chamber.NewGuard(book, room, ttl),
	}
}

// SetBias binds the bias plant for precheck cycles.
func (c *Coordinator) SetBias(plant *bias.Plant) { c.bias = plant }

// SetTuner binds the matcher tuner for post-RF adjustment.
func (c *Coordinator) SetTuner(t *matcher.Tuner) { c.tuner = t }

// Run acquires the exclusive lease, performs plasma precheck + RF delivery, and
// always releases via defer so an early return cannot block later deliveries.
func (c *Coordinator) Run(ctx context.Context, cmd model.EtchCommand) (model.EtchResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	release, err := c.guard.Occupy(cmd.SessionID, cmd.Operator)
	if err != nil {
		c.lastErr = err.Error()
		return model.EtchResult{SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error()}, err
	}

	select {
	case <-ctx.Done():
		c.lastErr = ctx.Err().Error()
		release()
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Cancelled: true,
			Message: "estop before plasma", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("etch delivery cancelled: %w", ctx.Err())
	default:
	}

	if c.bias != nil {
		if err := c.bias.Precheck(ctx, cmd.RoomID, cmd.EnergyMeV); err != nil {
			c.lastErr = err.Error()
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("bias precheck: %w", err)
		}
	}

	if c.plasma != nil {
		if err := c.plasma.EnsureBudget(cmd); err != nil {
			c.lastErr = err.Error()
			release()
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("etch plasma precheck: %w", err)
		}
	}

	if err := RunSequence(ctx, DefaultDwellSteps(), nil); err != nil {
		c.lastErr = err.Error()
		release()
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Cancelled: true,
			Message: err.Error(), CompletedAt: time.Now().UTC(),
		}, err
	}

	res, err := c.deliverLocked(ctx, cmd)
	if err != nil {
		c.lastErr = err.Error()
		release()
		if errors.Is(err, model.EtchRecoverable) {
			return res, fmt.Errorf("etch path coordinator: %w", err)
		}
		return res, err
	}
	c.cycles++
	release()
	return res, nil
}

// RunDelivery is an alias for Run retained for legacy callers.
func (c *Coordinator) RunDelivery(ctx context.Context, cmd model.EtchCommand) (model.EtchResult, error) {
	return c.Run(ctx, cmd)
}

func (c *Coordinator) deliverLocked(ctx context.Context, cmd model.EtchCommand) (model.EtchResult, error) {
	if c.bias != nil {
		if err := c.bias.Apply(ctx, cmd.EnergyMeV); err != nil {
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, err
		}
	}
	if c.rfAmp == nil {
		if c.tuner != nil {
			if err := c.tuner.Adjust(ctx, cmd.EnergyMeV, cmd.RateGyMin); err != nil {
				return model.EtchResult{
					SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
					CompletedAt: time.Now().UTC(),
				}, err
			}
		}
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchOn, DeliveredGy: cmd.PlasmaGy,
			Emitted: true, CompletedAt: time.Now().UTC(), Message: "ok",
		}, nil
	}
	select {
	case <-ctx.Done():
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Cancelled: true,
			Message: ctx.Err().Error(), CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("rf delivery cancelled: %w", ctx.Err())
	default:
	}
	applied, err := c.rfAmp.Deliver(ctx, cmd.EnergyMeV, cmd.RateGyMin)
	if err != nil {
		wrapped := fmt.Errorf("rf amplifier room=%s: %w", c.room, err)
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
			CompletedAt: time.Now().UTC(),
		}, wrapped
	}
	if c.tuner != nil {
		if err := c.tuner.Adjust(ctx, cmd.EnergyMeV, cmd.RateGyMin); err != nil {
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("matcher adjust: %w", err)
		}
	}
	return model.EtchResult{
		SessionID: cmd.SessionID, Phase: model.EtchOn, DeliveredGy: cmd.PlasmaGy,
		Emitted: true, Message: fmt.Sprintf("rf applied %.1f kW", applied),
		CompletedAt: time.Now().UTC(),
	}, nil
}

// TryBusy reports whether a lease is currently held.
func (c *Coordinator) TryBusy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.guard != nil && c.guard.Busy()
}

// LastError returns last failure text.
func (c *Coordinator) LastError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

// Cycles returns successful delivery count.
func (c *Coordinator) Cycles() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cycles
}
