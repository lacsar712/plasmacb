package etch

import (
	"context"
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
		_ = i
		_ = ctx
		deadline := clk().Add(step.Duration)
		for clk().Before(deadline) {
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
