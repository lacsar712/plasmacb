package interlock_test

import (
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/interlock"
	"github.com/lacsar712/plasmacb/internal/model"
)

func TestDwellMonitorUsesProcessClockNotWall(t *testing.T) {
	clk := clock.NewProcessClock(time.Unix(0, 0).UTC())
	mon := interlock.NewDwellMonitor(clk, config.DwellWindow{ConfirmAfter: 50 * time.Millisecond, WindowSpan: 200 * time.Millisecond})
	mon.Open()
	time.Sleep(120 * time.Millisecond)
	confirmed, closed := mon.Tick()
	if confirmed || closed {
		t.Fatal("dwell advanced on wall clock alone")
	}
	clk.Advance(60 * time.Millisecond)
	confirmed, _ = mon.Tick()
	if !confirmed {
		t.Fatal("expected confirmed after process advance")
	}
	clk.Advance(200 * time.Millisecond)
	_, closed = mon.Tick()
	if !closed {
		t.Fatal("expected closed after process span")
	}
}

func TestChambersEStopDenies(t *testing.T) {
	c := interlock.NewChambers(true)
	c.SetEStop(true)
	d := c.Evaluate(model.EtchProfileSnapshot{Profiles: map[model.RoomID]model.EtchProfile{
		"vault-a": {RoomID: "vault-a", Samples: map[string]model.ProfileSample{"k": {}}, MeanPlasmaGy: 200},
	}}, 0.5, 200, true)
	if d.Allowed || d.Code != "ESTOP" {
		t.Fatalf("decision=%+v", d)
	}
}
