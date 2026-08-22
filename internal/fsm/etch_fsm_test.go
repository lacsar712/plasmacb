package fsm_test

import (
	"testing"

	"github.com/lacsar712/plasmacb/internal/etch"
	"github.com/lacsar712/plasmacb/internal/fsm"
	"github.com/lacsar712/plasmacb/internal/model"
)

func TestIllegalTransitionNoEmit(t *testing.T) {
	em := etch.NewCountingEmitter(0)
	m := fsm.NewEtchMachine("BL-1", em)
	_, err := m.Transition(model.SwitchRequest{To: model.EtchOn})
	if err == nil {
		t.Fatal("expected illegal transition error")
	}
	if em.Count() != 0 {
		t.Fatalf("illegal transition emitted etch: count=%d", em.Count())
	}
}

func TestLegalPrepToOnEmits(t *testing.T) {
	em := etch.NewCountingEmitter(0)
	m := fsm.NewEtchMachine("BL-1", em)
	if _, err := m.Transition(model.SwitchRequest{To: model.EtchStandby}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Transition(model.SwitchRequest{To: model.EtchPrep}); err != nil {
		t.Fatal(err)
	}
	res, err := m.Transition(model.SwitchRequest{To: model.EtchOn, RoomID: "vault-a"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.EtchEmitted {
		t.Fatal("expected etch emission")
	}
	if em.Count() != 1 {
		t.Fatalf("emitter count=%d", em.Count())
	}
}
