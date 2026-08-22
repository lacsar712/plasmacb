package recipe_test

import (
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/recipe"
)

func TestWindowUsesProcessClockNotWall(t *testing.T) {
	pc := clock.NewProcessClock(time.Unix(0, 0).UTC())
	m := recipe.NewWindowMonitor(pc)
	if err := m.Open("sess-1", "vault-a", time.Minute, 10); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	closed, _, err := m.Tick(1)
	if err != nil {
		t.Fatal(err)
	}
	if closed {
		t.Fatal("wall time alone closed window")
	}
	pc.Advance(time.Minute)
	closed, _, err = m.Tick(1)
	if err != nil {
		t.Fatal(err)
	}
	if !closed {
		t.Fatal("process clock advance should close window")
	}
	_ = model.SessionID("sess-1")
}
