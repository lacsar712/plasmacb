package matcher_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/matcher"
)

func TestMovePairedAxesSecondaryHonoursCancel(t *testing.T) {
	sys := matcher.NewSystem("vault-a")
	sys.AddBank(matcher.NewBank("A", 4, 20))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- sys.MovePairedAxes(ctx, "A", "A-L01", "A-L02", 10, 12, 8)
	}()
	time.Sleep(25 * time.Millisecond)
	cancel()
	err := <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	leaves := sys.AllLeaves()
	sec := leaves["A-L02"].PositionMM
	if sec >= 11.5 {
		t.Fatalf("secondary axis finished after cancel: %.2f mm", sec)
	}
}
