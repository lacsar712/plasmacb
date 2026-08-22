// Package matcher models multileaf matcher banks for etch shaping.
package matcher

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Bank is one multileaf matcher bank with paired leaves.
type Bank struct {
	mu       sync.RWMutex
	id       string
	leaves   map[string]model.LeafPosition
	maxOpen  float64
	updatedAt time.Time
}

// NewBank creates a matcher bank with the given leaf count.
func NewBank(id string, leafCount int, maxOpenMM float64) *Bank {
	b := &Bank{
		id:      id,
		leaves:  make(map[string]model.LeafPosition),
		maxOpen: maxOpenMM,
	}
	for i := 1; i <= leafCount; i++ {
		lid := fmt.Sprintf("%s-L%02d", id, i)
		b.leaves[lid] = model.LeafPosition{LeafID: lid, Bank: id, PositionMM: 0}
	}
	b.updatedAt = time.Now().UTC()
	return b
}

// SetLeaf moves one leaf to a position in millimeters.
func (b *Bank) SetLeaf(leafID string, positionMM float64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	leaf, ok := b.leaves[leafID]
	if !ok {
		return fmt.Errorf("unknown leaf %s", leafID)
	}
	if positionMM < 0 || positionMM > b.maxOpen {
		return fmt.Errorf("leaf position %.2f mm out of range", positionMM)
	}
	leaf.PositionMM = positionMM
	b.leaves[leafID] = leaf
	b.updatedAt = time.Now().UTC()
	return nil
}

// Snapshot returns a deep copy of all leaf positions.
func (b *Bank) Snapshot() map[string]model.LeafPosition {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return model.CloneLeafMap(b.leaves)
}

// OpenField sets symmetric jaw opening for all leaves.
func (b *Bank) OpenField(openMM float64) error {
	if openMM < 0 || openMM > b.maxOpen {
		return fmt.Errorf("field opening %.2f mm out of range", openMM)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, leaf := range b.leaves {
		leaf.PositionMM = openMM
		b.leaves[id] = leaf
	}
	b.updatedAt = time.Now().UTC()
	return nil
}

// CloseAll closes all leaves to zero.
func (b *Bank) CloseAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, leaf := range b.leaves {
		leaf.PositionMM = 0
		b.leaves[id] = leaf
	}
	b.updatedAt = time.Now().UTC()
}

// LeafCount returns number of leaves in the bank.
func (b *Bank) LeafCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.leaves)
}

// ID returns bank identifier.
func (b *Bank) ID() string { return b.id }

// UpdatedAt returns last modification time.
func (b *Bank) UpdatedAt() time.Time {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.updatedAt
}

// System coordinates multiple matcher banks for one recipe room.
type System struct {
	mu    sync.RWMutex
	room  model.RoomID
	banks map[string]*Bank
}

// NewSystem creates a matcher system for a room.
func NewSystem(room model.RoomID) *System {
	return &System{room: room, banks: make(map[string]*Bank)}
}

// AddBank registers a bank.
func (s *System) AddBank(b *Bank) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.banks[b.ID()] = b
}

// ApplyField opens all banks to the same field size.
func (s *System) ApplyField(openMM float64) error {
	s.mu.RLock()
	banks := make([]*Bank, 0, len(s.banks))
	for _, b := range s.banks {
		banks = append(banks, b)
	}
	s.mu.RUnlock()
	for _, b := range banks {
		if err := b.OpenField(openMM); err != nil {
			return err
		}
	}
	return nil
}

// MovePairedAxes steps the primary leaf then the secondary leaf toward targets.
// Both axes must honour caller cancel so a mid-align abort stops the secondary travel.
func (s *System) MovePairedAxes(ctx context.Context, bankID, primaryLeaf, secondaryLeaf string, primaryMM, secondaryMM float64, steps int) error {
	s.mu.RLock()
	bank, ok := s.banks[bankID]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown bank %s", bankID)
	}
	if steps < 1 {
		steps = 1
	}
	if err := bank.moveLeafStepped(ctx, primaryLeaf, primaryMM, steps); err != nil {
		return fmt.Errorf("primary axis: %w", err)
	}
	if err := bank.moveLeafStepped(ctx, secondaryLeaf, secondaryMM, steps); err != nil {
		return fmt.Errorf("secondary axis: %w", err)
	}
	return nil
}

func (b *Bank) moveLeafStepped(ctx context.Context, leafID string, targetMM float64, steps int) error {
	b.mu.Lock()
	leaf, ok := b.leaves[leafID]
	if !ok {
		b.mu.Unlock()
		return fmt.Errorf("unknown leaf %s", leafID)
	}
	if targetMM < 0 || targetMM > b.maxOpen {
		b.mu.Unlock()
		return fmt.Errorf("leaf position %.2f mm out of range", targetMM)
	}
	start := leaf.PositionMM
	b.mu.Unlock()

	for i := 1; i <= steps; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Millisecond):
		}
		pos := start + (targetMM-start)*float64(i)/float64(steps)
		if err := b.SetLeaf(leafID, pos); err != nil {
			return err
		}
	}
	return nil
}

// AllLeaves returns merged leaf snapshot across banks.
func (s *System) AllLeaves() map[string]model.LeafPosition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]model.LeafPosition)
	for _, b := range s.banks {
		for k, v := range b.Snapshot() {
			out[k] = v
		}
	}
	return out
}
