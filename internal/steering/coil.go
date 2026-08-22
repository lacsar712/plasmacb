// Package steering models etch steering coils for position correction.
package steering

import (
	"fmt"
	"sync"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Coil is one steering corrector magnet pair.
type Coil struct {
	mu          sync.Mutex
	id          string
	maxOffsetMM float64
	offsetX     float64
	offsetY     float64
	gain        float64
}

// NewCoil creates a steering coil with gain.
func NewCoil(id string, maxOffsetMM, gain float64) *Coil {
	return &Coil{id: id, maxOffsetMM: maxOffsetMM, gain: gain}
}

// Vector returns current steering correction.
func (c *Coil) Vector() model.SteeringVector {
	c.mu.Lock()
	defer c.mu.Unlock()
	return model.SteeringVector{
		CoilID:  c.id,
		OffsetX: c.offsetX,
		OffsetY: c.offsetY,
		Gain:    c.gain,
	}
}

// SetOffset applies X/Y correction in millimeters.
func (c *Coil) SetOffset(x, y float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if x < -c.maxOffsetMM || x > c.maxOffsetMM {
		return fmt.Errorf("x offset %.2f mm out of range", x)
	}
	if y < -c.maxOffsetMM || y > c.maxOffsetMM {
		return fmt.Errorf("y offset %.2f mm out of range", y)
	}
	c.offsetX = x
	c.offsetY = y
	return nil
}

// Trim applies a small delta to current offsets.
func (c *Coil) Trim(dx, dy float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setOffsetLocked(c.offsetX+dx, c.offsetY+dy)
}

func (c *Coil) setOffsetLocked(x, y float64) error {
	if x < -c.maxOffsetMM || x > c.maxOffsetMM {
		return fmt.Errorf("x offset %.2f mm out of range", x)
	}
	if y < -c.maxOffsetMM || y > c.maxOffsetMM {
		return fmt.Errorf("y offset %.2f mm out of range", y)
	}
	c.offsetX = x
	c.offsetY = y
	return nil
}

// Reset clears steering offsets.
func (c *Coil) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offsetX = 0
	c.offsetY = 0
}

// Rack holds steering coils for one etch line section.
type Rack struct {
	mu    sync.RWMutex
	coils map[string]*Coil
}

// NewRack creates an empty steering rack.
func NewRack() *Rack {
	return &Rack{coils: make(map[string]*Coil)}
}

// Register adds a coil.
func (r *Rack) Register(c *Coil) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.coils[c.id] = c
}

// AllVectors returns steering state for all coils.
func (r *Rack) AllVectors() []model.SteeringVector {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]model.SteeringVector, 0, len(r.coils))
	for _, c := range r.coils {
		out = append(out, c.Vector())
	}
	return out
}

// CenterAll resets all coils to zero offset.
func (r *Rack) CenterAll() {
	r.mu.RLock()
	list := make([]*Coil, 0, len(r.coils))
	for _, c := range r.coils {
		list = append(list, c)
	}
	r.mu.RUnlock()
	for _, c := range list {
		c.Reset()
	}
}

// NetOffset returns combined X/Y offset magnitude.
func (r *Rack) NetOffset() (x, y float64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, c := range r.coils {
		v := c.Vector()
		x += v.OffsetX * v.Gain
		y += v.OffsetY * v.Gain
	}
	return x, y
}
