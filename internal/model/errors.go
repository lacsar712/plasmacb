package model

import "errors"

// EtchRecoverable indicates a transient etch delivery fault that may retry.
var EtchRecoverable = errors.New("etch delivery recoverable fault")

// MagnetQuench indicates a superconducting magnet quench requiring etch abort.
var MagnetQuench = errors.New("magnet quench detected")

// PlasmaLimit indicates cumulative plasma exceeded the configured limit.
var PlasmaLimit = errors.New("plasma limit exceeded")
