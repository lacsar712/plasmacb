// Package recipe opens recipe windows timed by process clock.
package recipe

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/model"
)

// WindowMonitor opens a recipe delivery window and tracks plasma closure.
// Window lifetime must be measured with the process clock, not wall time, so
// a processing pause that freezes process time cannot spuriously close the window.
type WindowMonitor struct {
	mu       sync.Mutex
	clk      clock.Clock
	window   model.RecipeWindow
	open     bool
	closed   bool
	alarmed  bool
	lastPlasma float64
}

// NewWindowMonitor binds a clock (normally a ProcessClock).
func NewWindowMonitor(clk clock.Clock) *WindowMonitor {
	if clk == nil {
		clk = clock.NewProcessClock(time.Now().UTC())
	}
	return &WindowMonitor{clk: clk}
}

// Open starts a recipe window of the given process-time duration.
func (m *WindowMonitor) Open(session model.SessionID, room model.RoomID, window time.Duration, maxPlasmaGy float64) error {
	if window <= 0 {
		return fmt.Errorf("recipe window duration must be positive")
	}
	if maxPlasmaGy <= 0 {
		return fmt.Errorf("max plasma must be positive")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clk.Now()
	m.window = model.RecipeWindow{
		SessionID: session,
		RoomID:    room,
		OpenedAt:  now,
		Duration:  window,
		MaxPlasmaGy: maxPlasmaGy,
	}
	m.open = true
	m.closed = false
	m.alarmed = false
	m.lastPlasma = 0
	return nil
}

// Tick samples delivered plasma. Uses process clock to decide window close.
func (m *WindowMonitor) Tick(deliveredGy float64) (closed bool, overAlarm bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.open && !m.closed {
		return false, false, fmt.Errorf("recipe window not open")
	}
	m.lastPlasma = deliveredGy

	now := m.clk.Now()
	if m.open && !m.closed && !now.Before(m.window.OpenedAt.Add(m.window.Duration)) {
		m.open = false
		m.closed = true
		m.window.Closed = true
		if deliveredGy > m.window.MaxPlasmaGy {
			m.alarmed = true
		}
	}

	if m.open && deliveredGy > m.window.MaxPlasmaGy {
		m.alarmed = true
	}
	return m.closed, m.alarmed, nil
}

// Closed reports whether the recipe window has closed.
func (m *WindowMonitor) Closed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// Open reports whether window is still accepting delivery.
func (m *WindowMonitor) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

// Alarmed reports whether plasma overrun was observed.
func (m *WindowMonitor) Alarmed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.alarmed
}

// Window returns a copy of the active window metadata.
func (m *WindowMonitor) Window() model.RecipeWindow {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.window
}

// LastPlasma returns last tick plasma sample.
func (m *WindowMonitor) LastPlasma() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastPlasma
}

// AdvanceClock moves the process clock forward (operator resume).
func (m *WindowMonitor) AdvanceClock(d time.Duration) {
	if pc, ok := m.clk.(*clock.ProcessClock); ok {
		pc.Advance(d)
	}
}
