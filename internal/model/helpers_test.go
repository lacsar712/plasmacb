package model_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

func TestCloneProfileMapIsolation(t *testing.T) {
	src := map[model.RoomID]model.EtchProfile{
		"vault-a": {
			RoomID: "vault-a",
			Samples: map[string]model.ProfileSample{
				"L01": {RowID: "vault-a", LeafID: "L01", PlasmaRate: 200, Quality: 1, At: time.Now().UTC()},
			},
		},
	}
	dst := model.CloneProfileMap(src)
	dst["vault-a"].Samples["L01"] = model.ProfileSample{PlasmaRate: 999}
	if src["vault-a"].Samples["L01"].PlasmaRate == 999 {
		t.Fatal("snapshot alias mutated source map")
	}
}

func TestErrorSentinels(t *testing.T) {
	wrapped := errors.Join(errors.New("outer"), model.EtchRecoverable)
	if !errors.Is(wrapped, model.EtchRecoverable) {
		t.Fatal("EtchRecoverable chain broken")
	}
}

func TestWithinPlasmaBand(t *testing.T) {
	p := model.EtchProfile{MeanPlasmaGy: 200.2}
	if !model.WithinPlasmaBand(p, 200, 0.5) {
		t.Fatal("expected within band")
	}
}
