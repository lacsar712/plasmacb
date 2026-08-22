package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/app"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/model"
)

func TestAppSeedAndStatus(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.SeedProfiles(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	st := a.Status()
	if st.ChamberID != cfg.ChamberID {
		t.Fatalf("chamber id: %s", st.ChamberID)
	}
	if len(st.Profile.Profiles) == 0 {
		t.Fatal("expected seeded profiles")
	}
}

func TestAppEtchInterlockDeniedWhenEStop(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	_ = a.SeedProfiles(time.Now().UTC())
	_ = a.EmergencyStop()
	_, err = a.RequestEtch(model.EtchCommand{
		SessionID: "s1", RoomID: "vault-a", EnergyMeV: 6, PlasmaGy: 0.1, RateGyMin: 200, Operator: "op",
	})
	if err == nil {
		t.Fatal("expected interlock denial under estop")
	}
}

func TestPlasmaPollerExitsOnResetCancel(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	cfg.PollInterval = 20 * time.Millisecond
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	a.StartPlasmaPoll("vault-a")
	time.Sleep(60 * time.Millisecond)
	before := a.PlasmaDelivered("vault-a")
	if before <= 0 {
		t.Fatal("expected plasma accumulation before reset")
	}
	a.ResetPlasmaSession("vault-a")
	afterReset := a.PlasmaDelivered("vault-a")
	if afterReset != 0 {
		t.Fatalf("plasma not cleared after reset: %.3f", afterReset)
	}
	time.Sleep(80 * time.Millisecond)
	if got := a.PlasmaDelivered("vault-a"); got != 0 {
		t.Fatalf("old room plasma still accumulating after reset cancel: %.3f", got)
	}
}

func TestMagnetQuenchErrorsIsInOrchestration(t *testing.T) {
	cfg := config.Default()
	cfg.JournalPath = ""
	a, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.QuenchMagnet("BM-01", "coil voltage spike"); err == nil {
		t.Fatal("expected quench error from magnet")
	}
	err = a.PrepareRoom("vault-a", 6)
	if err == nil {
		t.Fatal("expected prepare failure after quench")
	}
	if !errors.Is(err, model.MagnetQuench) {
		t.Fatalf("errors.Is MagnetQuench failed: %v", err)
	}
}
