package config_test

import (
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/config"
)

func TestDefaultValidates(t *testing.T) {
	cfg := config.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
}

func TestClampPlasmaGy(t *testing.T) {
	cfg := config.Default()
	if got := cfg.ClampPlasmaGy(999); got != cfg.PlasmaSessionLimitGy {
		t.Fatalf("clamp plasma: got %v want %v", got, cfg.PlasmaSessionLimitGy)
	}
}

func TestLoadJSONMissing(t *testing.T) {
	cfg, err := config.LoadJSON("nonexistent-plasmacb.json")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr == "" {
		t.Fatal("expected default listen addr")
	}
	if cfg.PollInterval <= 0 {
		t.Fatalf("poll interval: %v", cfg.PollInterval)
	}
	_ = time.Second
}
