package etch

import (
	"context"
	"fmt"
	"time"
)

// SequenceStep is one dwell step in a chamber recipe sequence.
type SequenceStep struct {
	Name     string
	Duration time.Duration
}

// RunSequence executes dwell steps bound to ctx; each step honours cancellation.
func RunSequence(ctx context.Context, steps []SequenceStep, clk func() time.Time) error {
	if clk == nil {
		clk = func() time.Time { return time.Now().UTC() }
	}
	for i, step := range steps {
		select {
		case <-ctx.Done():
			return fmt.Errorf("dwell sequence step %d (%s) cancelled: %w", i, step.Name, ctx.Err())
		default:
		}
		deadline := clk().Add(step.Duration)
		for clk().Before(deadline) {
			select {
			case <-ctx.Done():
				return fmt.Errorf("dwell sequence step %d (%s) cancelled: %w", i, step.Name, ctx.Err())
			default:
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	return nil
}

// DefaultDwellSteps returns standard pre-etch dwell choreography.
func DefaultDwellSteps() []SequenceStep {
	return []SequenceStep{
		{Name: "pump-down", Duration: 10 * time.Millisecond},
		{Name: "gas-stabilize", Duration: 10 * time.Millisecond},
	}
}
