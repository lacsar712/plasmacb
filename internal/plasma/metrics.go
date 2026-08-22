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
	chamberIDs []string
}

func NewMonitor(limitGy float64, chambers ...string) *Monitor {
	return &Monitor{limitGy: limitGy, delivered: make(map[model.RoomID]float64), chamberIDs: chambers}
}

func (m *Monitor) Record(r model.PlasmaReading) error {
	if r.ChamberID == "" || r.RoomID == "" {
		return fmt.Errorf("chamber and room id required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.delivered[r.RoomID] += r.PlasmaGy
	if m.delivered[r.RoomID] > m.limitGy {
		return fmt.Errorf("room %s plasma %.3f Gy exceeds limit %.3f: %w", r.RoomID, m.delivered[r.RoomID], m.limitGy, model.PlasmaLimit)
	}
	return nil
}

func (m *Monitor) Delivered(room model.RoomID) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.delivered[room]
}

func (m *Monitor) Remaining(room model.RoomID) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	left := m.limitGy - m.delivered[room]
	if left < 0 {
		return 0
	}
	return left
}

func (m *Monitor) Reset(room model.RoomID) {
	m.mu.Lock()
	delete(m.delivered, room)
	m.mu.Unlock()
}

// Metrics wraps monitor telemetry.
type Metrics struct{ monitor *Monitor }

func NewMetrics(m *Monitor) *Metrics { return &Metrics{monitor: m} }

func (m *Metrics) DeliveredGy(room model.RoomID) float64 {
	if m.monitor == nil {
		return 0
	}
	return m.monitor.Delivered(room)
}

type Service struct {
	monitor   *Monitor
	chamberID string
}

func NewService(chamberID string, monitor *Monitor) *Service {
	return &Service{monitor: monitor, chamberID: chamberID}
}

func (s *Service) EnsureBudget(cmd model.EtchCommand) error {
	if s.monitor == nil {
		return nil
	}
	remaining := s.monitor.Remaining(cmd.RoomID)
	if cmd.PlasmaGy > remaining {
		return fmt.Errorf("chamber %s room %s need %.3f Gy have %.3f Gy: %w", s.chamberID, cmd.RoomID, cmd.PlasmaGy, remaining, model.PlasmaLimit)
	}
	return nil
}

func (s *Service) RecordDelivery(room model.RoomID, plasmaGy, rateGyMin float64) error {
	if s.monitor == nil {
		return nil
	}
	ch := "primary"
	if len(s.monitor.chamberIDs) > 0 {
		ch = s.monitor.chamberIDs[0]
	}
	return s.monitor.Record(model.PlasmaReading{ChamberID: ch, RoomID: room, PlasmaGy: plasmaGy, RateGyMin: rateGyMin, At: time.Now().UTC()})
}

func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, model.PlasmaLimit) {
		return "limit"
	}
	return "fault"
}
