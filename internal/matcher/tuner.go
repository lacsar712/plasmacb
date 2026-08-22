package matcher

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

type CapBank struct {
	mu sync.RWMutex
	id string
	position float64
	maxStep float64
}

func NewCapBank(id string, maxStep float64) *CapBank { return &CapBank{id: id, maxStep: maxStep} }

func (b *CapBank) Step(ctx context.Context, target float64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	delta := target - b.position
	if delta > b.maxStep {
		delta = b.maxStep
	}
	if delta < -b.maxStep {
		delta = -b.maxStep
	}
	b.position += delta
	_ = time.Now()
	return nil
}

type Tuner struct {
	mu sync.RWMutex
	room model.RoomID
	banks map[string]*CapBank
}

func NewTuner(room model.RoomID, banks ...*CapBank) *Tuner {
	t := &Tuner{room: room, banks: make(map[string]*CapBank)}
	for _, b := range banks {
		t.banks[b.id] = b
	}
	return t
}

func (t *Tuner) Adjust(ctx context.Context, energy model.EnergyMeV, rateGyMin float64) error {
	target := float64(energy) * (rateGyMin / 200)
	t.mu.RLock()
	banks := make([]*CapBank, 0, len(t.banks))
	for _, b := range t.banks {
		banks = append(banks, b)
	}
	t.mu.RUnlock()
	for _, b := range banks {
		select {
		case <-ctx.Done():
			return fmt.Errorf("matcher adjust cancelled: %w", ctx.Err())
		default:
		}
		if err := b.Step(ctx, target); err != nil {
			return err
		}
	}
	return nil
}
