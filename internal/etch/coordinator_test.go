package etch_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/etch"
	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/bias"
)

func TestCoordinatorDeferUnlocksOnEarlyReturn(t *testing.T) {
	dmon := plasma.NewMonitor(1, "c1")
	dsvc := plasma.NewService("L", dmon)
	coord := etch.NewCoordinator(time.Second, rf.NewAmplifier(100, 50), dsvc, "vault-a")
	cmd := model.EtchCommand{
		SessionID: "s1", RoomID: "vault-a", EnergyMeV: 6, PlasmaGy: 5, RateGyMin: 200, Operator: "op",
	}
	_, err := coord.RunDelivery(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected plasma limit error")
	}
	if !errors.Is(err, model.PlasmaLimit) {
		t.Fatalf("errors.Is PlasmaLimit failed: %v", err)
	}
	if coord.TryBusy() {
		t.Fatal("lease still held after early return — defer unlock failed")
	}
}

func TestCoordinatorContextCancel(t *testing.T) {
	coord := etch.NewCoordinator(time.Second, rf.NewAmplifier(100, 50), nil, "vault-a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := model.EtchCommand{SessionID: "s2", RoomID: "vault-a", Operator: "op"}
	_, err := coord.RunDelivery(ctx, cmd)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if coord.TryBusy() {
		t.Fatal("lease held after cancel")
	}
}
