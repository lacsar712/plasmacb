// Package etch coordinates exclusive etch path leases with defer-safe mutex handling.
package etch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/bias"
)

// Coordinator serializes etch delivery cycles so early returns never leave the lock held.
type Coordinator struct {
	mu       sync.Mutex
	lease    *model.PathLease
	ttl      time.Duration
	rf       *rf.Amplifier
	plasma     *plasma.Service
	room     model.RoomID
	lastErr  string
	cycles   int
	holds    int
}

// NewCoordinator builds a etch path coordinator.
func NewCoordinator(ttl time.Duration, rfAmp *rf.Amplifier, plasmaSvc *plasma.Service, room model.RoomID) *Coordinator {
	return &Coordinator{
		ttl:  ttl,
		rf:   rfAmp,
		plasma: plasmaSvc,
		room: room,
	}
}

// RunDelivery acquires the exclusive lease, performs plasma precheck + RF delivery, and
// always releases via defer so an early return cannot block later deliveries.
func (c *Coordinator) RunDelivery(ctx context.Context, cmd model.EtchCommand) (model.EtchResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holds++

	if err := c.ensureLeaseLocked(cmd.SessionID, cmd.Operator, time.Now().UTC()); err != nil {
		c.lastErr = err.Error()
		return model.EtchResult{SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error()}, err
	}

	select {
	case <-ctx.Done():
		c.clearLeaseLocked()
		c.lastErr = ctx.Err().Error()
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Cancelled: true,
			Message: "estop before plasma", CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("etch delivery cancelled: %w", ctx.Err())
	default:
	}

	if c.plasma != nil {
		if err := c.plasma.EnsureBudget(cmd); err != nil {
			c.clearLeaseLocked()
			c.lastErr = err.Error()
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, fmt.Errorf("etch plasma precheck: %w", err)
		}
	}

	res, err := c.deliverLocked(ctx, cmd)
	if err != nil {
		c.clearLeaseLocked()
		c.lastErr = err.Error()
		if errors.Is(err, model.EtchRecoverable) {
			return res, fmt.Errorf("etch path coordinator: %w", err)
		}
		return res, err
	}
	c.cycles++
	c.clearLeaseLocked()
	return res, nil
}

func (c *Coordinator) deliverLocked(ctx context.Context, cmd model.EtchCommand) (model.EtchResult, error) {
	if c.rf == nil {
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
	applied, err := c.rf.Deliver(ctx, cmd.EnergyMeV, cmd.RateGyMin)
	if err != nil {
		wrapped := fmt.Errorf("rf amplifier room=%s: %w", c.room, err)
		if errors.Is(err, model.EtchRecoverable) {
			return model.EtchResult{
				SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
				CompletedAt: time.Now().UTC(),
			}, wrapped
		}
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Message: err.Error(),
			CompletedAt: time.Now().UTC(),
		}, wrapped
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
	return c.lease != nil && time.Now().Before(c.lease.Expires)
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

// Holds returns diagnostic lock hold count.
func (c *Coordinator) Holds() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.holds
}

func (c *Coordinator) ensureLeaseLocked(id model.SessionID, holder string, now time.Time) error {
	if c.lease != nil && now.Before(c.lease.Expires) && c.lease.SessionID != id {
		return fmt.Errorf("path lease held by %s until %s", c.lease.Holder, c.lease.Expires.Format(time.RFC3339))
	}
	if holder == "" {
		holder = "system"
	}
	c.lease = &model.PathLease{
		SessionID: id,
		Holder:    holder,
		Acquired:  now,
		Expires:   now.Add(c.ttl),
	}
	return nil
}

func (c *Coordinator) clearLeaseLocked() {
	c.lease = nil
}

// ForceExpire clears lease (tests / operator override).
func (c *Coordinator) ForceExpire() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lease = nil
}
