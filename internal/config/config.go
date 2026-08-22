// Package config loads chamber etch switching runtime settings.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// DwellWindow bounds process-clock chamber dwell confirmation.
type DwellWindow struct {
	ConfirmAfter time.Duration `json:"confirmAfter"`
	WindowSpan   time.Duration `json:"windowSpan"`
}

// Config holds chamber control parameters.
type Config struct {
	ChamberID              string        `json:"chamberId"`
	ListenAddr           string        `json:"listenAddr"`
	DefaultEnergyMeV     float64       `json:"defaultEnergyMeV"`
	PlasmaDeadbandGyMin    float64       `json:"plasmaDeadbandGyMin"`
	SampleStaleAfter     time.Duration `json:"sampleStaleAfter"`
	PathLeaseTTL         time.Duration `json:"pathLeaseTtl"`
	RFMaxPowerKW         float64       `json:"rfMaxPowerKw"`
	RFMaxReflectW        float64       `json:"rfMaxReflectW"`
	PlasmaSessionLimitGy   float64       `json:"plasmaSessionLimitGy"`
	MagnetMaxFieldT      float64       `json:"magnetMaxFieldT"`
	RoomIDs              []string      `json:"roomIds"`
	LeavesPerBank        int           `json:"leavesPerBank"`
	TelemetryBuffer      int           `json:"telemetryBuffer"`
	AlarmCapacity        int           `json:"alarmCapacity"`
	InterlockStrict      bool          `json:"interlockStrict"`
	JournalPath          string        `json:"journalPath"`
	PollInterval         time.Duration `json:"pollInterval"`
	RecipeWindow      time.Duration `json:"recipeWindow"`
	HTTPClientTimeout    time.Duration `json:"httpClientTimeout"`
	Dwell                DwellWindow   `json:"dwellWindow"`
}

// Default returns production-safe chamber defaults.
func Default() Config {
	return Config{
		ChamberID:             "LINAC-01",
		ListenAddr:          ":8090",
		DefaultEnergyMeV:    6,
		PlasmaDeadbandGyMin:   0.5,
		SampleStaleAfter:    3 * time.Second,
		PathLeaseTTL:        45 * time.Second,
		RFMaxPowerKW:        5000,
		RFMaxReflectW:       50,
		PlasmaSessionLimitGy:  20,
		MagnetMaxFieldT:     1.8,
		RoomIDs:             []string{"vault-a", "vault-b", "physics-cave"},
		LeavesPerBank:       40,
		TelemetryBuffer:     4096,
		AlarmCapacity:       256,
		InterlockStrict:     true,
		JournalPath:         "plasmacb.journal",
		PollInterval:        500 * time.Millisecond,
		RecipeWindow:     30 * time.Minute,
		HTTPClientTimeout:   5 * time.Second,
		Dwell: DwellWindow{ConfirmAfter: 2 * time.Second, WindowSpan: 30 * time.Second},
	}
}

// Validate checks configuration bounds before chamber start.
func (c Config) Validate() error {
	if c.ChamberID == "" {
		return fmt.Errorf("chamberId required")
	}
	if c.ListenAddr == "" {
		return fmt.Errorf("listenAddr required")
	}
	if c.DefaultEnergyMeV <= 0 || c.DefaultEnergyMeV > 250 {
		return fmt.Errorf("defaultEnergyMeV out of range")
	}
	if c.PlasmaDeadbandGyMin < 0 {
		return fmt.Errorf("plasmaDeadbandGyMin must be >= 0")
	}
	if c.SampleStaleAfter <= 0 {
		return fmt.Errorf("sampleStaleAfter must be positive")
	}
	if c.PathLeaseTTL <= 0 {
		return fmt.Errorf("pathLeaseTtl must be positive")
	}
	if c.RFMaxPowerKW <= 0 {
		return fmt.Errorf("rfMaxPowerKw must be positive")
	}
	if c.RFMaxReflectW <= 0 {
		return fmt.Errorf("rfMaxReflectW must be positive")
	}
	if c.PlasmaSessionLimitGy <= 0 {
		return fmt.Errorf("plasmaSessionLimitGy must be positive")
	}
	if c.MagnetMaxFieldT <= 0 {
		return fmt.Errorf("magnetMaxFieldT must be positive")
	}
	if len(c.RoomIDs) == 0 {
		return fmt.Errorf("at least one room required")
	}
	if c.LeavesPerBank < 1 {
		return fmt.Errorf("leavesPerBank must be >= 1")
	}
	if c.TelemetryBuffer < 64 {
		return fmt.Errorf("telemetryBuffer too small")
	}
	if c.AlarmCapacity < 16 {
		return fmt.Errorf("alarmCapacity too small")
	}
	if c.PollInterval <= 0 {
		return fmt.Errorf("pollInterval must be positive")
	}
	if c.RecipeWindow <= 0 {
		return fmt.Errorf("recipeWindow must be positive")
	}
	if c.HTTPClientTimeout <= 0 {
		return fmt.Errorf("httpClientTimeout must be positive")
	}
	if c.Dwell.ConfirmAfter <= 0 || c.Dwell.WindowSpan <= 0 {
		return fmt.Errorf("dwellWindow must be positive")
	}
	return nil
}

// LoadJSON reads config from a JSON file; missing file yields Default.
func LoadJSON(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return Config{}, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	stale := durationOr(raw, "sampleStaleAfter", cfg.SampleStaleAfter)
	lease := durationOr(raw, "pathLeaseTtl", cfg.PathLeaseTTL)
	poll := durationOr(raw, "pollInterval", cfg.PollInterval)
	window := durationOr(raw, "recipeWindow", cfg.RecipeWindow)
	httpTO := durationOr(raw, "httpClientTimeout", cfg.HTTPClientTimeout)
	delete(raw, "sampleStaleAfter")
	delete(raw, "pathLeaseTtl")
	delete(raw, "pollInterval")
	delete(raw, "recipeWindow")
	delete(raw, "httpClientTimeout")
	trimmed, err := json.Marshal(raw)
	if err != nil {
		return Config{}, err
	}
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	cfg.SampleStaleAfter = stale
	cfg.PathLeaseTTL = lease
	cfg.PollInterval = poll
	cfg.RecipeWindow = window
	cfg.HTTPClientTimeout = httpTO
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func durationOr(raw map[string]json.RawMessage, key string, fallback time.Duration) time.Duration {
	v, ok := raw[key]
	if !ok {
		return fallback
	}
	var asStr string
	if err := json.Unmarshal(v, &asStr); err == nil {
		d, err := time.ParseDuration(asStr)
		if err == nil {
			return d
		}
	}
	var asNs int64
	if err := json.Unmarshal(v, &asNs); err == nil && asNs > 0 {
		return time.Duration(asNs)
	}
	return fallback
}

// RoomList returns configured room identifiers.
func (c Config) RoomList() []string {
	out := make([]string, len(c.RoomIDs))
	copy(out, c.RoomIDs)
	return out
}

// ClampEnergyMeV clamps requested energy to chamber band.
func (c Config) ClampEnergyMeV(v float64) float64 {
	if v < 1 {
		return 1
	}
	if v > 250 {
		return 250
	}
	return v
}

// ClampPlasmaGy clamps requested plasma to session limit.
func (c Config) ClampPlasmaGy(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > c.PlasmaSessionLimitGy {
		return c.PlasmaSessionLimitGy
	}
	return v
}
