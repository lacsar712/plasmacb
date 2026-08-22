// Package plasma tracks ionization chamber readings and session plasma budgets.
package plasma

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Monitor accumulates plasma readings per room and enforces session limits.
type Monitor struct {
	mu         sync.Mutex
	limitGy    float64
	delivered  map[model.RoomID]float64
	readings   []model.PlasmaReading
	chamberIDs []string
}

// NewMonitor creates a plasma monitor with a session limit.
func NewMonitor(limitGy float64, chambers ...string) *Monitor {
	return &Monitor{
		limitGy:    limitGy,
		delivered:  make(map[model.RoomID]float64),
		chamberIDs: chambers,
	}
}

// Record ingests one chamber reading.
func (m *Monitor) Record(r model.PlasmaReading) error {
	if r.ChamberID == "" || r.RoomID == "" {
		return fmt.Errorf("chamber and room id required")
	}
	if r.PlasmaGy < 0 {
		return fmt.Errorf("negative plasma not allowed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.readings = append(m.readings, r)
	m.delivered[r.RoomID] += r.PlasmaGy
	if m.delivered[r.RoomID] > m.limitGy {
		return fmt.Errorf("room %s plasma %.3f Gy exceeds limit %.3f: %w",
			r.RoomID, m.delivered[r.RoomID], m.limitGy, model.PlasmaLimit)
	}
	return nil
}

// Delivered returns cumulative plasma for a room.
func (m *Monitor) Delivered(room model.RoomID) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.delivered[room]
}

// Remaining returns plasma budget left for a room.
func (m *Monitor) Remaining(room model.RoomID) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	left := m.limitGy - m.delivered[room]
	if left < 0 {
		return 0
	}
	return left
}

// Readings returns a copy of recent readings.
func (m *Monitor) Readings() []model.PlasmaReading {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.PlasmaReading, len(m.readings))
	copy(out, m.readings)
	return out
}

// Reset clears delivered plasma for a room after QA sign-off.
func (m *Monitor) Reset(room model.RoomID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.delivered, room)
}

// Service is the cross-package façade used by etch coordinator layers.
type Service struct {
	monitor *Monitor
	chamberID string
}

// NewService binds a monitor to a chamber id.
func NewService(chamberID string, monitor *Monitor) *Service {
	return &Service{monitor: monitor, chamberID: chamberID}
}

// EnsureBudget checks whether a etch command fits remaining plasma budget.
func (s *Service) EnsureBudget(cmd model.EtchCommand) error {
	if s.monitor == nil {
		return nil
	}
	remaining := s.monitor.Remaining(cmd.RoomID)
	if cmd.PlasmaGy > remaining {
		return fmt.Errorf("chamber %s room %s need %.3f Gy have %.3f Gy: %w",
			s.chamberID, cmd.RoomID, cmd.PlasmaGy, remaining, model.PlasmaLimit)
	}
	return nil
}

// RecordDelivery records plasma after successful etch-on.
func (s *Service) RecordDelivery(room model.RoomID, plasmaGy, rateGyMin float64) error {
	if s.monitor == nil {
		return nil
	}
	ch := "primary"
	if len(s.monitor.chamberIDs) > 0 {
		ch = s.monitor.chamberIDs[0]
	}
	return s.monitor.Record(model.PlasmaReading{
		ChamberID: ch,
		RoomID:    room,
		PlasmaGy:    plasmaGy,
		RateGyMin: rateGyMin,
		At:        time.Now().UTC(),
	})
}

// Monitor exposes underlying monitor for tests.
func (s *Service) Monitor() *Monitor { return s.monitor }

// Classify maps plasma errors to operator categories.
func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, model.PlasmaLimit) {
		return "limit"
	}
	return "fault"
}
