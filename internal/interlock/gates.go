// Package interlock evaluates pre-etch safety gates on the chamber etch line.
package interlock

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Gates collects boolean plant conditions required before etch-on.
type Gates struct {
	mu            sync.RWMutex
	estop         bool
	doorClosed    bool
	rfReady       bool
	magnetOK      bool
	matcherOK  bool
	rfdriveOK    bool
	strict        bool
	lastEval      time.Time
	lastDecision  model.InterlockDecision
}

// NewGates constructs interlock gates.
func NewGates(strict bool) *Gates {
	return &Gates{
		doorClosed:   true,
		rfReady:      true,
		magnetOK:     true,
		matcherOK: true,
		rfdriveOK:   true,
		strict:       strict,
	}
}

// SetEStop latches emergency stop.
func (g *Gates) SetEStop(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.estop = v
}

// EStop reports emergency stop latch.
func (g *Gates) EStop() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.estop
}

// SetDoorClosed updates recipe vault door state.
func (g *Gates) SetDoorClosed(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.doorClosed = v
}

// SetRFReady marks RF chain readiness.
func (g *Gates) SetRFReady(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rfReady = v
}

// SetMagnetOK marks magnet rack health.
func (g *Gates) SetMagnetOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.magnetOK = v
}

// SetMatcherOK marks matcher readiness.
func (g *Gates) SetMatcherOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.matcherOK = v
}

// SetRFDriveOK marks rfdrive plant health.
func (g *Gates) SetRFDriveOK(v bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rfdriveOK = v
}

// Evaluate checks etch profile balance + plant gates for a etch permit.
func (g *Gates) Evaluate(snap model.EtchProfileSnapshot, deadband, targetGyMin float64, plasmaHealthy bool) model.InterlockDecision {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastEval = time.Now().UTC()
	d := model.InterlockDecision{Allowed: true, Code: "OK", Reasons: nil}

	if g.estop {
		d.Allowed = false
		d.Code = "ESTOP"
		d.Reasons = append(d.Reasons, "emergency stop latched")
	}
	if !g.doorClosed {
		d.Allowed = false
		d.Code = "DOOR"
		d.Reasons = append(d.Reasons, "vault door open")
	}
	if !g.rfReady {
		d.Allowed = false
		d.Code = "RF"
		d.Reasons = append(d.Reasons, "RF chain not ready")
	}
	if !g.magnetOK {
		d.Allowed = false
		d.Code = "MAGNET"
		d.Reasons = append(d.Reasons, "magnet rack fault")
	}
	if g.strict && !g.matcherOK {
		d.Allowed = false
		d.Code = "MLC"
		d.Reasons = append(d.Reasons, "matcher not ready")
	}
	if g.strict && !g.rfdriveOK {
		d.Allowed = false
		d.Code = "KLYSTRON"
		d.Reasons = append(d.Reasons, "rfdrive plant unhealthy")
	}
	if !plasmaHealthy {
		d.Allowed = false
		d.Code = "DOSE"
		d.Reasons = append(d.Reasons, "plasma monitor unhealthy")
	}
	if snap.Mode == model.ChamberModeInterlock {
		d.Allowed = false
		d.Code = "LINAC_INTERLOCK"
		d.Reasons = append(d.Reasons, "chamber interlock mode")
	}
	for id, p := range snap.Profiles {
		if len(p.Samples) == 0 {
			d.Allowed = false
			d.Code = "PROFILE"
			d.Reasons = append(d.Reasons, fmt.Sprintf("room %s has no profile samples", id))
			continue
		}
		if !model.WithinPlasmaBand(p, targetGyMin, deadband) {
			d.Allowed = false
			d.Code = "DOSE_BAND"
			d.Reasons = append(d.Reasons, fmt.Sprintf("room %s off target by %.2f Gy/min", id, model.PlasmaErrorGy(p, targetGyMin)))
		}
	}
	if len(snap.Profiles) == 0 {
		d.Allowed = false
		d.Code = "EMPTY"
		d.Reasons = append(d.Reasons, "no etch profiles available")
	}
	g.lastDecision = d
	return d
}

// LastDecision returns the most recent evaluation.
func (g *Gates) LastDecision() model.InterlockDecision {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.lastDecision
}

// SnapshotGates returns a diagnostic copy of gate bits.
func (g *Gates) SnapshotGates() map[string]bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return map[string]bool{
		"estop":        g.estop,
		"doorClosed":   g.doorClosed,
		"rfReady":      g.rfReady,
		"magnetOK":     g.magnetOK,
		"matcherOK": g.matcherOK,
		"rfdriveOK":   g.rfdriveOK,
		"strict":       g.strict,
	}
}

// Explain formats the last decision for operator display.
func Explain(d model.InterlockDecision) string {
	if d.Allowed {
		return "interlock clear"
	}
	return fmt.Sprintf("%s: %v", d.Code, d.Reasons)
}
