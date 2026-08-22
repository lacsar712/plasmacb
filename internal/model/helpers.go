package model

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// ValidateProfileSample checks monitor payload sanity.
func ValidateProfileSample(s ProfileSample) error {
	if s.RowID == "" {
		return fmt.Errorf("row id required")
	}
	if s.LeafID == "" {
		return fmt.Errorf("leaf id required")
	}
	if s.PlasmaRate < 0 || s.PlasmaRate > 500 {
		return fmt.Errorf("plasma rate out of range: %.2f Gy/min", s.PlasmaRate)
	}
	if s.Quality < 0 || s.Quality > 1 {
		return fmt.Errorf("quality must be in [0,1]")
	}
	if s.At.IsZero() {
		return fmt.Errorf("sample timestamp required")
	}
	return nil
}

// ValidateEtchCommand checks delivery command bounds.
func ValidateEtchCommand(c EtchCommand) error {
	if c.SessionID == "" {
		return fmt.Errorf("session id required")
	}
	if c.RoomID == "" {
		return fmt.Errorf("room id required")
	}
	if c.EnergyMeV < 1 || c.EnergyMeV > 250 {
		return fmt.Errorf("energy out of range: %.1f MeV", c.EnergyMeV)
	}
	if c.PlasmaGy < 0 || c.PlasmaGy > 50 {
		return fmt.Errorf("plasma out of range: %.3f Gy", c.PlasmaGy)
	}
	if c.RateGyMin < 0 || c.RateGyMin > 600 {
		return fmt.Errorf("plasma rate out of range: %.2f Gy/min", c.RateGyMin)
	}
	if strings.TrimSpace(c.Operator) == "" {
		return fmt.Errorf("operator required")
	}
	return nil
}

// PlasmaErrorGy returns absolute deviation from target mean plasma rate.
func PlasmaErrorGy(profile EtchProfile, targetGyMin float64) float64 {
	return math.Abs(profile.MeanPlasmaGy - targetGyMin)
}

// WithinPlasmaBand reports whether profile mean plasma is inside tolerance band.
func WithinPlasmaBand(profile EtchProfile, targetGyMin, band float64) bool {
	if band < 0 {
		band = 0
	}
	return PlasmaErrorGy(profile, targetGyMin) <= band
}

// AggregateProfileMean computes a quality-weighted mean plasma rate from samples.
func AggregateProfileMean(samples map[string]ProfileSample) float64 {
	if len(samples) == 0 {
		return 0
	}
	var wsum, w float64
	for _, s := range samples {
		q := s.Quality
		if q <= 0 {
			q = 0.01
		}
		wsum += s.PlasmaRate * q
		w += q
	}
	if w == 0 {
		return 0
	}
	return wsum / w
}

// CloneProfileMap deep-copies etch profile map including nested maps.
func CloneProfileMap(src map[RoomID]EtchProfile) map[RoomID]EtchProfile {
	if src == nil {
		return map[RoomID]EtchProfile{}
	}
	dst := make(map[RoomID]EtchProfile, len(src))
	for k, v := range src {
		dst[k] = CloneProfile(v)
	}
	return dst
}

// CloneProfile deep-copies one etch profile.
func CloneProfile(p EtchProfile) EtchProfile {
	out := p
	out.Leaves = make(map[string]LeafPosition, len(p.Leaves))
	for k, v := range p.Leaves {
		out.Leaves[k] = v
	}
	out.Samples = make(map[string]ProfileSample, len(p.Samples))
	for k, v := range p.Samples {
		out.Samples[k] = v
	}
	return out
}

// CloneLeafMap deep-copies leaf positions.
func CloneLeafMap(src map[string]LeafPosition) map[string]LeafPosition {
	if src == nil {
		return map[string]LeafPosition{}
	}
	dst := make(map[string]LeafPosition, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// ChamberModeActive reports whether etch delivery is permitted.
func ChamberModeActive(m ChamberMode) bool {
	return m == ChamberModeTreat || m == ChamberModePhysics
}

// FormatPlasmaRate renders Gy/min for operator displays.
func FormatPlasmaRate(gyMin float64) string {
	return fmt.Sprintf("%.2f Gy/min", gyMin)
}

// Age reports duration since t relative to now.
func Age(t, now time.Time) time.Duration {
	if t.IsZero() || now.IsZero() {
		return 0
	}
	if now.Before(t) {
		return 0
	}
	return now.Sub(t)
}

// StaleSample reports whether a profile sample exceeded maxAge.
func StaleSample(s ProfileSample, now time.Time, maxAge time.Duration) bool {
	if maxAge <= 0 {
		return false
	}
	return Age(s.At, now) > maxAge
}

// SumDeliveredPlasma returns cumulative plasma from readings.
func SumDeliveredPlasma(readings []PlasmaReading) float64 {
	var sum float64
	for _, r := range readings {
		sum += r.PlasmaGy
	}
	return sum
}
