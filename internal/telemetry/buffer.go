// Package telemetry buffers chamber time-series points for dashboards.
package telemetry

import (
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Buffer is a ring-like telemetry store.
type Buffer struct {
	mu   sync.Mutex
	buf  []model.TelemetryPoint
	cap  int
	head int
	size int
	seq  uint64
}

// NewBuffer allocates a telemetry buffer.
func NewBuffer(capacity int) *Buffer {
	if capacity < 8 {
		capacity = 8
	}
	return &Buffer{
		buf: make([]model.TelemetryPoint, capacity),
		cap: capacity,
	}
}

// Record appends a point.
func (b *Buffer) Record(metric string, value float64, tags ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := model.TelemetryPoint{
		Metric: metric,
		Value:  value,
		Tags:   append([]string(nil), tags...),
		At:     time.Now().UTC(),
	}
	b.buf[b.head] = p
	b.head = (b.head + 1) % b.cap
	if b.size < b.cap {
		b.size++
	}
	b.seq++
}

// Recent returns up to n most recent points (oldest first among the window).
func (b *Buffer) Recent(n int) []model.TelemetryPoint {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= 0 || b.size == 0 {
		return nil
	}
	if n > b.size {
		n = b.size
	}
	out := make([]model.TelemetryPoint, 0, n)
	start := (b.head - n + b.cap) % b.cap
	for i := 0; i < n; i++ {
		out = append(out, b.buf[(start+i)%b.cap])
	}
	return out
}

// Seq returns monotonic record counter.
func (b *Buffer) Seq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// RecordProfile emits per-room mean plasma rates.
func (b *Buffer) RecordProfile(snap model.EtchProfileSnapshot) {
	for id, p := range snap.Profiles {
		b.Record("profile.mean_gy_min", p.MeanPlasmaGy, "room:"+string(id))
		b.Record("profile.energy_mev", float64(p.EnergyMeV), "room:"+string(id))
	}
}

// RecordEtch emits etch delivery cycle metrics.
func (b *Buffer) RecordEtch(res model.EtchResult) {
	v := 0.0
	if res.Emitted {
		v = 1
	}
	b.Record("etch.emitted", v, "session:"+string(res.SessionID))
	b.Record("etch.delivered_gy", res.DeliveredGy, "session:"+string(res.SessionID))
	c := 0.0
	if res.Cancelled {
		c = 1
	}
	b.Record("etch.cancelled", c, "session:"+string(res.SessionID))
}

// RecordRF emits RF chain metrics.
func (b *Buffer) RecordRF(st model.RFStatus) {
	b.Record("rf.power_kw", st.PowerKW)
	b.Record("rf.reflect_w", st.ReflectedW)
	on := 0.0
	if st.Online {
		on = 1
	}
	b.Record("rf.online", on)
}

// Stats returns buffer fill diagnostics.
func (b *Buffer) Stats() (size, capacity int, seq uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.size, b.cap, b.seq
}
