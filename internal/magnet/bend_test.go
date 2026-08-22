package magnet_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lacsar712/plasmacb/internal/magnet"
	"github.com/lacsar712/plasmacb/internal/model"
)

func TestMagnetQuenchErrorsIsAcrossPackages(t *testing.T) {
	r := magnet.NewRack()
	r.Register(magnet.NewBendMagnet("BM-01", 1.8))
	err := r.Quench("BM-01", "helium boil-off")
	if err == nil {
		t.Fatal("expected quench error")
	}
	orch := fmt.Errorf("prepare room vault-a magnets: %w", err)
	if !errors.Is(orch, model.MagnetQuench) {
		t.Fatalf("errors.Is MagnetQuench failed: %v", orch)
	}
	if magnet.Classify(orch) != "quench" {
		t.Fatalf("classify=%q", magnet.Classify(orch))
	}
}
