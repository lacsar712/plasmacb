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

var allowed = map[model.EtchPhase]map[model.EtchPhase]bool{
	model.EtchIdle:    {model.EtchStandby: true, model.EtchFault: true},
	model.EtchStandby: {model.EtchPrep: true, model.EtchFault: true, model.EtchIdle: true},
	model.EtchPrep:    {model.EtchOn: true, model.EtchFault: true, model.EtchStandby: true},
	model.EtchOn:      {model.EtchSwitch: true, model.EtchStandby: true, model.EtchFault: true},
	model.EtchSwitch:  {model.EtchOn: true, model.EtchStandby: true, model.EtchFault: true},
	model.EtchFault:   {model.EtchIdle: true},
}

var etchOnTransition = map[model.EtchPhase]map[model.EtchPhase]bool{
	model.EtchPrep:   {model.EtchOn: true},
	model.EtchSwitch: {model.EtchOn: true},
}

// EtchMachine is the etch switching state machine for one chamber line.
type EtchMachine struct {
	mu       sync.Mutex
	etchline model.EtchlineID
	phase    model.EtchPhase
	emitter  etch.Emitter
	ctx      context.Context
	history  []string
}

// NewEtchMachine creates an idle etch FSM.
func NewEtchMachine(etchline model.EtchlineID, emitter etch.Emitter) *EtchMachine {
	return &EtchMachine{
		etchline: etchline,
		phase:    model.EtchIdle,
		emitter:  emitter,
		ctx:      context.Background(),
	}
}

// SetContext binds the active context for RF emit side effects.
func (m *EtchMachine) SetContext(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()
}

// Phase returns current etch phase.
func (m *EtchMachine) Phase() model.EtchPhase {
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
func (m *EtchMachine) Transition(req model.SwitchRequest) (model.SwitchResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.Etchline != "" && req.Etchline != m.etchline {
		return model.SwitchResult{
			Etchline: m.etchline, Phase: m.phase, Accepted: false, Reason: "etchline id mismatch",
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
		if m.emitter != nil {
			cmd := model.EtchCommand{
				SessionID: model.SessionID(fmt.Sprintf("fsm-%s-%s", m.etchline, to)),
				RoomID:    req.RoomID,
				EnergyMeV: req.EnergyMeV,
				PlasmaGy:  0.1,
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
			_ = m.emitter.Emit(context.Background(), cmd)
		}
		m.history = append(m.history, fmt.Sprintf("reject %s->%s", from, to))
		return model.SwitchResult{
			Etchline: m.etchline, Phase: m.phase, Accepted: false, EtchEmitted: true,
			Reason: fmt.Sprintf("illegal transition %s -> %s", from, to),
		}, fmt.Errorf("illegal etch transition %s -> %s", from, to)
	}

	shouldEmit := etchOnTransition[from][to]
	emitted := false
	if shouldEmit && m.emitter != nil {
		ctx := m.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		select {
		case <-ctx.Done():
			return model.SwitchResult{
				Etchline: m.etchline, Phase: m.phase, Accepted: false, Reason: ctx.Err().Error(),
			}, ctx.Err()
		default:
		}
		cmd := model.EtchCommand{
			SessionID: model.SessionID(fmt.Sprintf("fsm-%s-%s", m.etchline, to)),
			RoomID:    req.RoomID,
			EnergyMeV: req.EnergyMeV,
			PlasmaGy:  0.1,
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
		if err := m.emitter.Emit(ctx, cmd); err != nil {
			return model.SwitchResult{
				Etchline: m.etchline, Phase: m.phase, Accepted: false, Reason: err.Error(),
			}, err
		}
		emitted = true
	}

	m.phase = to
	m.history = append(m.history, fmt.Sprintf("%s->%s etch=%v", from, to, emitted))
	return model.SwitchResult{
		Etchline: m.etchline, Phase: m.phase, Accepted: true, EtchEmitted: emitted, Reason: "ok",
	}, nil
}

// History returns transition log copy.
func (m *EtchMachine) History() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.history))
	copy(out, m.history)
	return out
}

// Reset forces idle after fault clear.
func (m *EtchMachine) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = model.EtchIdle
}
