// Package fsm implements etch switching FSM with etch-on side effects.
package fsm

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/etch"
	"github.com/lacsar712/plasmacb/internal/model"
)

// allowed transitions for etch switching FSM.
var allowed = map[model.EtchPhase]map[model.EtchPhase]bool{
	model.EtchIdle: {
		model.EtchStandby: true,
		model.EtchFault:   true,
	},
	model.EtchStandby: {
		model.EtchPrep:  true,
		model.EtchFault: true,
		model.EtchIdle:  true,
	},
	model.EtchPrep: {
		model.EtchOn:    true,
		model.EtchFault: true,
		model.EtchStandby: true,
	},
	model.EtchOn: {
		model.EtchSwitch: true,
		model.EtchStandby: true,
		model.EtchFault:  true,
	},
	model.EtchSwitch: {
		model.EtchOn:     true,
		model.EtchStandby: true,
		model.EtchFault:  true,
	},
	model.EtchFault: {
		model.EtchIdle: true,
	},
}

// etchOnTransition lists transitions that may emit a etch-on pulse.
var etchOnTransition = map[model.EtchPhase]map[model.EtchPhase]bool{
	model.EtchPrep: {
		model.EtchOn: true,
	},
	model.EtchSwitch: {
		model.EtchOn: true,
	},
}

// Machine is the etch switching state machine for one chamber line.
type Machine struct {
	mu       sync.Mutex
	etchline model.EtchlineID
	phase    model.EtchPhase
	emitter  etch.Emitter
	history  []string
}

// NewMachine creates an idle etch FSM.
func NewMachine(etchline model.EtchlineID, emitter etch.Emitter) *Machine {
	return &Machine{
		etchline: etchline,
		phase:    model.EtchIdle,
		emitter:  emitter,
		history:  nil,
	}
}

// Phase returns current etch phase.
func (m *Machine) Phase() model.EtchPhase {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.phase
}

// CanTransition reports legality without side effects.
func CanTransition(from, to model.EtchPhase) bool {
	next, ok := allowed[from]
	if !ok {
		return false
	}
	return next[to]
}

// Transition attempts an FSM move. Illegal transitions must NOT emit etch-on.
func (m *Machine) Transition(req model.SwitchRequest) (model.SwitchResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.Etchline != "" && req.Etchline != m.etchline {
		return model.SwitchResult{
			Etchline: m.etchline, Phase: m.phase, Accepted: false,
			Reason: "etchline id mismatch",
		}, fmt.Errorf("etchline id mismatch")
	}
	from := m.phase
	to := req.To
	if req.From != "" && req.From != from {
		return model.SwitchResult{
			Etchline: m.etchline, Phase: m.phase, Accepted: false,
			Reason: fmt.Sprintf("expected from=%s have=%s", req.From, from),
		}, fmt.Errorf("from-phase mismatch")
	}
	if from == to {
		return model.SwitchResult{Etchline: m.etchline, Phase: m.phase, Accepted: true, Reason: "noop"}, nil
	}
	if !CanTransition(from, to) {
		m.history = append(m.history, fmt.Sprintf("reject %s->%s", from, to))
		return model.SwitchResult{
			Etchline:    m.etchline,
			Phase:         m.phase,
			Accepted:      false,
			EtchEmitted:   false,
			Reason:        fmt.Sprintf("illegal transition %s -> %s", from, to),
		}, fmt.Errorf("illegal etch transition %s -> %s", from, to)
	}

	shouldEmit := etchOnTransition[from][to]
	emitted := false
	if shouldEmit && m.emitter != nil {
		cmd := model.EtchCommand{
			SessionID: model.SessionID(fmt.Sprintf("fsm-%s-%s", m.etchline, to)),
			RoomID:    req.RoomID,
			EnergyMeV: req.EnergyMeV,
			PlasmaGy:    0.1,
			RateGyMin: 200,
			IssuedAt:  time.Now().UTC(),
			Operator:  req.Operator,
		}
		if cmd.Operator == "" {
			cmd.Operator = "etch-fsm"
		}
		if cmd.EnergyMeV == 0 {
			cmd.EnergyMeV = 6
		}
		if err := m.emitter.Emit(context.Background(), cmd); err != nil {
			return model.SwitchResult{
				Etchline: m.etchline, Phase: m.phase, Accepted: false, Reason: err.Error(),
			}, err
		}
		emitted = true
	}

	m.phase = to
	m.history = append(m.history, fmt.Sprintf("%s->%s etch=%v", from, to, emitted))
	return model.SwitchResult{
		Etchline:    m.etchline,
		Phase:       m.phase,
		Accepted:    true,
		EtchEmitted: emitted,
		Reason:      "ok",
	}, nil
}

// History returns transition log copy.
func (m *Machine) History() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.history))
	copy(out, m.history)
	return out
}

// Reset forces idle (operator clear after fault).
func (m *Machine) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = model.EtchIdle
}

// SetEtchline replaces active etchline identifier after maintenance.
func (m *Machine) SetEtchline(id model.EtchlineID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.etchline = id
	m.phase = model.EtchIdle
}
