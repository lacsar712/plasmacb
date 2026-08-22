package etch

import (
	"errors"
	"fmt"
)

// ErrMatchDrift indicates RF matching capacitors drifted beyond retune band.
var ErrMatchDrift = errors.New("match drift beyond retune band")

// MatchDriftError wraps ErrMatchDrift for cross-layer errors.Is.
func MatchDriftError(detail string) error {
	return fmt.Errorf("%s: %w", detail, ErrMatchDrift)
}
