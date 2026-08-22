package rf

import (
	"errors"
	"fmt"

	"github.com/lacsar712/plasmacb/internal/model"
)

// ErrRFReflect indicates reflected power exceeded the guard threshold.
var ErrRFReflect = errors.New("rf reflect power exceeded")

// ReflectGuard enforces reflected-power limits on the RF chain.
type ReflectGuard struct {
	maxReflectW float64
}

// NewReflectGuard creates a reflect-power guard.
func NewReflectGuard(maxReflectW float64) *ReflectGuard {
	return &ReflectGuard{maxReflectW: maxReflectW}
}

// Check returns ErrRFReflect wrapped with EtchRecoverable when over limit.
func (g *ReflectGuard) Check(reflectW float64) error {
	if reflectW <= g.maxReflectW {
		return nil
	}
	return fmt.Errorf("%.2f W reflected exceeds %.2f W limit: %v: %w",
		reflectW, g.maxReflectW, ErrRFReflect, model.EtchRecoverable)
}
