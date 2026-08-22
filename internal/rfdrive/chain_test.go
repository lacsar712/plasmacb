package rfdrive_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/rfdrive"
)

func TestWarmupHonoursCancel(t *testing.T) {
	u := rfdrive.NewUnit("KLY-1", 85)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- u.Warmup(ctx, 200*time.Millisecond)
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	err := <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if u.Warmed() {
		t.Fatal("warmup completed after cancel")
	}
}
