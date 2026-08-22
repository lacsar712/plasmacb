package plasma_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/model"
)

func TestPlasmaLimitErrorsIsAcrossWrap(t *testing.T) {
	m := plasma.NewMonitor(0.05, "ion-1")
	svc := plasma.NewService("LINAC-01", m)
	err := svc.EnsureBudget(model.EtchCommand{
		SessionID: "s1", RoomID: "vault-a", EnergyMeV: 6, PlasmaGy: 1, RateGyMin: 200, Operator: "op",
	})
	if err == nil {
		t.Fatal("expected plasma limit")
	}
	wrapped := fmt.Errorf("etch plasma precheck: %w", err)
	if !errors.Is(wrapped, model.PlasmaLimit) {
		t.Fatalf("errors.Is PlasmaLimit failed: %v", wrapped)
	}
	if plasma.Classify(wrapped) != "limit" {
		t.Fatalf("classify=%q", plasma.Classify(wrapped))
	}
	_ = time.Now()
}
