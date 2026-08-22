// Package app wires chamber etch switching subsystems into an operable controller.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/alarm"
	"github.com/lacsar712/plasmacb/internal/api"
	"github.com/lacsar712/plasmacb/internal/etch"
	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/fsm"
	"github.com/lacsar712/plasmacb/internal/interlock"
	"github.com/lacsar712/plasmacb/internal/rfdrive"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/bias"
	"github.com/lacsar712/plasmacb/internal/store"
	"github.com/lacsar712/plasmacb/internal/telemetry"
	"github.com/lacsar712/plasmacb/internal/recipe"
)

// App is the root chamber controller.
type App struct {
	cfg       config.Config
	registry  *etch.Registry
	store     *store.ProfileStore
	plasmaMon   *plasma.Monitor
	plasmaSvc   *plasma.Service
	emitter   *etch.CountingEmitter
	rf        *rf.Amplifier
	etchFSM   *fsm.Machine
	gates     *interlock.Gates
	coord     *etch.Coordinator
	alarms    *alarm.Bus
	telem     *telemetry.Buffer
	procClk   *clock.ProcessClock
	window    *recipe.WindowMonitor
	rfdrive  *rfdrive.Plant
	aux       *AuxPlant
	cancel     context.CancelFunc
	rootCtx    context.Context
	plasmaCancel context.CancelFunc
	plasmaRoom   model.RoomID
	plasmaWG     sync.WaitGroup
	mu         sync.Mutex
	delivered  float64
	server     *api.Server
	httpClient *http.Client
}

// New constructs a fully wired App.
func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	targetGy := 200.0
	reg := etch.NewRegistry(cfg.ChamberID, targetGy)
	st := store.NewProfileStore(cfg.ChamberID)
	dmon := plasma.NewMonitor(cfg.PlasmaSessionLimitGy, "ion-1", "ion-2")
	dsvc := plasma.NewService(cfg.ChamberID, dmon)
	em := etch.NewCountingEmitter(0)
	rfAmp := rf.NewAmplifier(cfg.RFMaxPowerKW, cfg.RFMaxReflectW)
	etchline := model.EtchlineID("BL-PRIMARY")
	rg := fsm.NewMachine(etchline, em)
	gates := interlock.NewGates(cfg.InterlockStrict)
	activeRoom := model.RoomID(cfg.RoomList()[0])
	coord := etch.NewCoordinator(cfg.PathLeaseTTL, rfAmp, dsvc, activeRoom)
	procClk := clock.NewProcessClock(time.Now().UTC())
	win := recipe.NewWindowMonitor(procClk)
	kplant := rfdrive.NewPlant()
	kplant.Register(rfdrive.NewUnit("KLY-1", 85))
	kplant.Register(rfdrive.NewUnit("KLY-2", 85))
	root, cancel := context.WithCancel(context.Background())
	aux, err := InitAux(cfg.ChamberID, cfg.JournalPath, cfg)
	if err != nil {
		cancel()
		return nil, err
	}
	a := &App{
		cfg: cfg, registry: reg, store: st, plasmaMon: dmon, plasmaSvc: dsvc,
		emitter: em, rf: rfAmp, etchFSM: rg, gates: gates, coord: coord,
		alarms: alarm.NewBus(cfg.AlarmCapacity), telem: telemetry.NewBuffer(cfg.TelemetryBuffer),
		procClk: procClk, window: win, rfdrive: kplant, aux: aux,
		rootCtx: root, cancel: cancel,
		httpClient: &http.Client{Timeout: cfg.HTTPClientTimeout},
	}
	return a, nil
}

// Close releases background context and aux resources.
func (a *App) Close() error {
	a.cancel()
	return CloseAux(a.aux)
}

// Config returns a copy of runtime config.
func (a *App) Config() config.Config { return a.cfg }

// AttachHTTP builds the API server with optional static file server.
func (a *App) AttachHTTP(static http.Handler) http.Handler {
	a.server = api.NewServer(a, static)
	return a.server.Handler()
}

// HTTPClient returns the context-aware outbound client used by pollers.
func (a *App) HTTPClient() *http.Client { return a.httpClient }

// SeedProfiles writes initial balanced profiles for all rooms.
func (a *App) SeedProfiles(now time.Time) error {
	energy := model.EnergyMeV(a.cfg.DefaultEnergyMeV)
	for _, room := range a.cfg.RoomList() {
		rid := model.RoomID(room)
		a.registry.SeedRoom(rid, a.cfg.LeavesPerBank, energy, now)
		for i := 0; i < 3; i++ {
			sample := model.ProfileSample{
				RowID:    room,
				LeafID:   fmt.Sprintf("L%02d", i+1),
				PlasmaRate: 200,
				Quality:  0.98,
				At:       now,
				Source:   "seed",
			}
			if err := a.IngestProfile(sample); err != nil {
				return err
			}
		}
	}
	a.registry.SetActiveRoom(model.RoomID(a.cfg.RoomList()[0]))
	a.registry.SetMode(model.ChamberModeStandby)
	a.SyncStoreFromRegistry()
	return nil
}

// StartPollers launches background monitor loops respecting root context.
func (a *App) StartPollers() {
	go a.pollRF(a.activeCtx())
	go a.pollRecipe(a.activeCtx())
}

// IngestProfile updates registry and store snapshot.
func (a *App) IngestProfile(sample model.ProfileSample) error {
	if err := a.registry.UpdateSample(sample); err != nil {
		return err
	}
	a.SyncStoreFromRegistry()
	snap := a.store.Snapshot(time.Now().UTC())
	a.telem.RecordProfile(snap)
	ok, bad := a.registry.Balanced(a.cfg.PlasmaDeadbandGyMin)
	if !ok {
		a.alarms.RaiseProfileImbalance(a.cfg.ChamberID, bad)
	} else {
		_ = a.alarms.Clear("PROFILE_IMBALANCE")
	}
	return nil
}

// Status builds operator status.
func (a *App) Status() model.ChamberStatus {
	now := time.Now().UTC()
	snap := a.ProfileSnapshot()
	a.mu.Lock()
	delivered := a.delivered
	a.mu.Unlock()
	plasmaOK := a.plasmaMon.Remaining(snap.ActiveRoom) > 0
	decision := a.gates.Evaluate(snap, a.cfg.PlasmaDeadbandGyMin, 200, plasmaOK)
	return model.ChamberStatus{
		ChamberID:      a.cfg.ChamberID,
		Mode:         a.registry.Mode(),
		EtchPhase:    a.etchFSM.Phase(),
		RF:           a.rf.Status(),
		ActiveRoom:   snap.ActiveRoom,
		Profile:      snap,
		InterlockOK:  decision.Allowed || decision.Code == "OK",
		ActiveAlarms: a.alarms.ActiveCount(),
		DeliveredGy:  delivered,
		WindowOpen:   a.window.IsOpen(),
		UpdatedAt:    now,
	}
}

// ProfileSnapshot returns a deep-copied profile view from the store.
func (a *App) ProfileSnapshot() model.EtchProfileSnapshot {
	return a.store.Snapshot(time.Now().UTC())
}

// Alarms lists active alarms.
func (a *App) Alarms() []model.AlarmEvent { return a.alarms.ListActive() }

// Telemetry returns recent points.
func (a *App) Telemetry(n int) []model.TelemetryPoint { return a.telem.Recent(n) }

// EmergencyStop cancels root context and latches interlock / chamber mode.
func (a *App) EmergencyStop() error {
	a.gates.SetEStop(true)
	a.registry.SetMode(model.ChamberModeInterlock)
	a.rf.Abort()
	a.alarms.RaiseEStop(a.cfg.ChamberID)
	a.cancel()
	a.mu.Lock()
	a.rootCtx, a.cancel = context.WithCancel(context.Background())
	a.mu.Unlock()
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append("estop", map[string]string{"chamber": a.cfg.ChamberID})
	}
	return nil
}

// ClearEmergencyStop clears estop latch after operator acknowledgment.
func (a *App) ClearEmergencyStop() error {
	a.gates.SetEStop(false)
	a.registry.SetMode(model.ChamberModeStandby)
	a.rf.Idle()
	_ = a.alarms.Clear("ESTOP")
	return nil
}

func (a *App) activeCtx() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rootCtx
}

// RequestEtch evaluates interlocks then runs the etch path coordinator.
func (a *App) RequestEtch(cmd model.EtchCommand) (model.EtchResult, error) {
	if err := model.ValidateEtchCommand(cmd); err != nil {
		return model.EtchResult{}, err
	}
	if cmd.IssuedAt.IsZero() {
		cmd.IssuedAt = time.Now().UTC()
	}
	cmd.PlasmaGy = a.cfg.ClampPlasmaGy(cmd.PlasmaGy)
	cmd.EnergyMeV = model.EnergyMeV(a.cfg.ClampEnergyMeV(float64(cmd.EnergyMeV)))
	snap := a.ProfileSnapshot()
	plasmaOK := a.plasmaMon.Remaining(cmd.RoomID) >= cmd.PlasmaGy
	decision := a.gates.Evaluate(snap, a.cfg.PlasmaDeadbandGyMin, 200, plasmaOK)
	if !decision.Allowed {
		a.alarms.Raise("INTERLOCK", fmt.Sprintf("%s: %v", decision.Code, decision.Reasons), a.cfg.ChamberID, model.SeverityCritical)
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Message: decision.Code,
			CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("interlock denied: %s", decision.Code)
	}
	a.registry.SetMode(model.ChamberModeTreat)
	ctx := a.activeCtx()
	res, err := a.coord.RunDelivery(ctx, cmd)
	a.telem.RecordEtch(res)
	if err != nil {
		if plasma.Classify(err) == "limit" {
			a.alarms.RaisePlasmaLimit(a.cfg.ChamberID, cmd.RoomID)
		}
		if errors.Is(err, model.EtchRecoverable) {
			a.alarms.Raise("BEAM_RECOVERABLE", err.Error(), a.cfg.ChamberID, model.SeverityWarn)
		}
		return res, err
	}
	if res.Emitted {
		_ = a.plasmaSvc.RecordDelivery(cmd.RoomID, res.DeliveredGy, cmd.RateGyMin)
		a.mu.Lock()
		a.delivered += res.DeliveredGy
		a.mu.Unlock()
	}
	_ = a.alarms.Clear("INTERLOCK")
	_ = a.alarms.Clear("DOSE_LIMIT")
	if a.aux != nil && a.aux.Journal != nil {
		_ = a.aux.Journal.Append("etch", res)
	}
	return res, nil
}

// EtchSwitch forwards to etch FSM (illegal transitions do not emit etch-on).
func (a *App) EtchSwitch(req model.SwitchRequest) (model.SwitchResult, error) {
	if req.At.IsZero() {
		req.At = time.Now().UTC()
	}
	a.registry.SetMode(model.ChamberModeTreat)
	return a.etchFSM.Transition(req)
}

// EmitterCount exposes etch emission count for diagnostics.
func (a *App) EmitterCount() int64 { return a.emitter.Count() }

// SyncStoreFromRegistry refreshes store from registry aggregates.
func (a *App) SyncStoreFromRegistry() {
	a.store.ReplaceAll(a.registry.AllProfiles(), a.registry.Mode(), a.registry.ActiveRoom())
}

// OpenRecipeWindow opens a process-clock recipe window.
func (a *App) OpenRecipeWindow(session model.SessionID, room model.RoomID) error {
	return a.window.Open(session, room, a.cfg.RecipeWindow, a.cfg.PlasmaSessionLimitGy)
}

// ProcessClock exposes the recipe process clock.
func (a *App) ProcessClock() *clock.ProcessClock { return a.procClk }

// Gates exposes interlock gates for tests.
func (a *App) Gates() *interlock.Gates { return a.gates }

// EtchMachine exposes etch FSM for tests.
func (a *App) EtchMachine() *fsm.Machine { return a.etchFSM }

// Coordinator exposes etch path coordinator for tests.
func (a *App) Coordinator() *etch.Coordinator { return a.coord }

// Registry exposes profile registry for tests.
func (a *App) Registry() *etch.Registry { return a.registry }

// WindowMonitor exposes recipe window monitor for tests.
func (a *App) WindowMonitor() *recipe.WindowMonitor { return a.window }

// PrepareRoom runs auxiliary magnet/matcher prep used by orchestration.
func (a *App) PrepareRoom(room model.RoomID, energy model.EnergyMeV) error {
	if a.aux == nil {
		return fmt.Errorf("aux plant not initialized")
	}
	return a.aux.PrepareRoom(room, energy)
}

// QuenchMagnet latches a bend magnet quench for orchestration tests.
func (a *App) QuenchMagnet(id, reason string) error {
	if a.aux == nil || a.aux.Magnets == nil {
		return fmt.Errorf("magnet rack missing")
	}
	return a.aux.Magnets.Quench(id, reason)
}
