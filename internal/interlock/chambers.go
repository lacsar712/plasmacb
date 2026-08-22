// Package interlock evaluates pre-etch safety gates on the chamber etch line.
package interlock

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/recipe"
)

// Chambers collects boolean plant conditions required before etch-on.
type Chambers struct {
	mu           sync.RWMutex
	estop        bool
	doorClosed   bool
	rfReady      bool
	biasOK       bool
	matcherOK    bool
	strict       bool
	lastEval     time.Time
	lastDecision model.InterlockDecision
}

// NewChambers constructs interlock gates.
func NewChambers(strict bool) *Chambers {
	return &Chambers{
		doorClosed: true,
		rfReady:    true,
		biasOK:     true,
		matcherOK:  true,
		strict:     strict,
	}
}

// SetEStop latches emergency stop.
func (c *Chambers) SetEStop(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.estop = v
}

// SetDoorClosed updates recipe vault door state.
func (c *Chambers) SetDoorClosed(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.doorClosed = v
}

// SetRFReady marks RF chain readiness.
func (c *Chambers) SetRFReady(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rfReady = v
}

// SetBiasOK marks bias plant health.
func (c *Chambers) SetBiasOK(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.biasOK = v
}

// SetMatcherOK marks matcher readiness.
func (c *Chambers) SetMatcherOK(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.matcherOK = v
}

// Evaluate checks etch profile balance + plant gates for a etch permit.
func (c *Chambers) Evaluate(snap model.EtchProfileSnapshot, deadband, targetGyMin float64, plasmaHealthy bool) model.InterlockDecision {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastEval = time.Now().UTC()
	d := model.InterlockDecision{Allowed: true, Code: "OK"}

	if c.estop {
		d.Allowed = false
		d.Code = "ESTOP"
		d.Reasons = append(d.Reasons, "emergency stop latched")
	}
	if !c.doorClosed {
		d.Allowed = false
		d.Code = "DOOR"
		d.Reasons = append(d.Reasons, "vault door open")
	}
	if !c.rfReady {
		d.Allowed = false
		d.Code = "RF"
		d.Reasons = append(d.Reasons, "RF chain not ready")
	}
	if !c.biasOK {
		d.Allowed = false
		d.Code = "BIAS"
		d.Reasons = append(d.Reasons, "bias plant fault")
	}
	if c.strict && !c.matcherOK {
		d.Allowed = false
		d.Code = "MATCHER"
		d.Reasons = append(d.Reasons, "matcher not ready")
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
	c.lastDecision = d
	return d
}

// EvaluateRecipe runs interlock with recipe loader errors surfaced via errors.Is.
func (c *Chambers) EvaluateRecipe(snap model.EtchProfileSnapshot, deadband, targetGyMin float64, plasmaHealthy bool, loadErr error) model.InterlockDecision {
	d := c.Evaluate(snap, deadband, targetGyMin, plasmaHealthy)
	if loadErr != nil && errors.Is(loadErr, recipe.ErrStaleRecipe) {
		d.Allowed = false
		d.Code = "STALE_RECIPE"
		d.Reasons = append(d.Reasons, loadErr.Error())
	}
	return d
}

// DwellMonitor tracks chamber dwell confirmation using the process clock.
type DwellMonitor struct {
	mu        sync.Mutex
	clk       clock.Clock
	dwell     config.DwellWindow
	openedAt  time.Time
	confirmed bool
	closed    bool
}

// NewDwellMonitor binds a process clock and dwell window config.
func NewDwellMonitor(clk clock.Clock, dwell config.DwellWindow) *DwellMonitor {
	if clk == nil {
		clk = clock.WallClock{}
	}
	return &DwellMonitor{clk: clk, dwell: dwell}
}

// Open starts a dwell confirmation window at the current process instant.
func (d *DwellMonitor) Open() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.openedAt = d.clk.Now()
	d.confirmed = false
	d.closed = false
}

// Tick advances dwell state; closure uses process time only.
func (d *DwellMonitor) Tick() (confirmed, closed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return d.confirmed, true
	}
	elapsed := d.clk.Since(d.openedAt)
	if elapsed >= d.dwell.ConfirmAfter {
		d.confirmed = true
	}
	if elapsed >= d.dwell.WindowSpan {
		d.closed = true
	}
	return d.confirmed, d.closed
}

// Closed reports whether the dwell window has ended.
func (d *DwellMonitor) Closed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}
