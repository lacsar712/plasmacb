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
	"github.com/lacsar712/plasmacb/internal/bias"
	"github.com/lacsar712/plasmacb/internal/clock"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/etch"
	"github.com/lacsar712/plasmacb/internal/fsm"
	"github.com/lacsar712/plasmacb/internal/interlock"
	"github.com/lacsar712/plasmacb/internal/journal"
	"github.com/lacsar712/plasmacb/internal/matcher"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/plasma"
	"github.com/lacsar712/plasmacb/internal/recipe"
	"github.com/lacsar712/plasmacb/internal/rf"
	"github.com/lacsar712/plasmacb/internal/store"
	"github.com/lacsar712/plasmacb/internal/telemetry"
)

// App is the root chamber controller.
type App struct {
	cfg          config.Config
	registry     *plasma.Registry
	store        *store.RecipeStore
	plasmaMon    *plasma.Monitor
	plasmaSvc    *plasma.Service
	emitter      *etch.CountingEmitter
	rfAmp        *rf.Amplifier
	etchFSM      *fsm.EtchMachine
	chambers     *interlock.Chambers
	dwell        *interlock.DwellMonitor
	coord        *etch.Coordinator
	biasPlant    *bias.Plant
	biasMon      *bias.Monitor
	tuners       map[model.RoomID]*matcher.Tuner
	loader       *recipe.Loader
	alarms       *alarm.Bus
	telem        *telemetry.Buffer
	procClk      *clock.ProcessClock
	journal      *journal.Writer
	cancel       context.CancelFunc
	rootCtx      context.Context
	plasmaCancel context.CancelFunc
	plasmaWG     sync.WaitGroup
	mu           sync.Mutex
	delivered    float64
	server       *api.Server
	httpClient   *http.Client
}

// New constructs a fully wired App.
func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	targetGy := 200.0
	reg := plasma.NewRegistry(cfg.ChamberID, targetGy)
	st := store.NewRecipeStore(cfg.ChamberID)
	dmon := plasma.NewMonitor(cfg.PlasmaSessionLimitGy, "ion-1", "ion-2")
	dsvc := plasma.NewService(cfg.ChamberID, dmon)
	em := etch.NewCountingEmitter(0)
	rfAmp := rf.NewAmplifier(cfg.RFMaxPowerKW, cfg.RFMaxReflectW)
	fsmMachine := fsm.NewEtchMachine(model.EtchlineID("BL-PRIMARY"), em)
	ch := interlock.NewChambers(cfg.InterlockStrict)
	activeRoom := model.RoomID(cfg.RoomList()[0])
	bplant := bias.NewPlant(cfg.ChamberID)
	coord := etch.NewCoordinator(cfg.PathLeaseTTL, rfAmp, dsvc, activeRoom)
	coord.SetBias(bplant)
	tuners := make(map[model.RoomID]*matcher.Tuner)
	for _, room := range cfg.RoomList() {
		rid := model.RoomID(room)
		tuners[rid] = matcher.NewTuner(rid, matcher.NewCapBank("C1", 5), matcher.NewCapBank("C2", 5))
	}
	if t, ok := tuners[activeRoom]; ok {
		coord.SetTuner(t)
	}
	procClk := clock.NewProcessClock(time.Now().UTC())
	dwellMon := interlock.NewDwellMonitor(procClk, cfg.Dwell)
	loader := recipe.NewLoader(st, cfg.RecipeWindow)
	root, cancel := context.WithCancel(context.Background())
	fsmMachine.SetContext(root)

	var jw *journal.Writer
	var err error
	if cfg.JournalPath != "" {
		jw, err = journal.Open(cfg.JournalPath, cfg.ChamberID, 128)
		if err != nil {
			cancel()
			return nil, err
		}
	}

	return &App{
		cfg: cfg, registry: reg, store: st, plasmaMon: dmon, plasmaSvc: dsvc,
		emitter: em, rfAmp: rfAmp, etchFSM: fsmMachine, chambers: ch, dwell: dwellMon,
		coord: coord, biasPlant: bplant, biasMon: bias.NewMonitor(bplant), tuners: tuners,
		loader: loader, alarms: alarm.NewBus(cfg.AlarmCapacity), telem: telemetry.NewBuffer(cfg.TelemetryBuffer),
		procClk: procClk, journal: jw, rootCtx: root, cancel: cancel,
		httpClient: &http.Client{Timeout: cfg.HTTPClientTimeout},
	}, nil
}

// Close releases background context and journal resources.
func (a *App) Close() error {
	a.cancel()
	if a.journal != nil {
		return a.journal.Close()
	}
	return nil
}

// AttachHTTP builds the JSON API server.
func (a *App) AttachHTTP() http.Handler {
	a.server = api.NewServer(a)
	return a.server.Handler()
}

// SeedProfiles writes initial balanced profiles for all rooms.
func (a *App) SeedProfiles(now time.Time) error {
	energy := model.EnergyMeV(a.cfg.DefaultEnergyMeV)
	for _, room := range a.cfg.RoomList() {
		rid := model.RoomID(room)
		a.registry.SeedRoom(rid, a.cfg.LeavesPerBank, energy, now)
		for i := 0; i < 3; i++ {
			sample := model.ProfileSample{
				RowID: room, LeafID: fmt.Sprintf("L%02d", i+1),
				PlasmaRate: 200, Quality: 0.98, At: now, Source: "seed",
			}
			if err := a.IngestProfile(sample); err != nil {
				return err
			}
		}
		_ = a.store.Upsert(store.RecipeRecord{
			RoomID: rid, Profile: a.registry.AllProfiles()[rid], EnergyMeV: energy, UpdatedAt: now,
			Steps: []store.RecipeStep{{Index: 0, Action: "dwell", Params: map[string]string{"room": room}}},
		})
	}
	a.registry.SetActiveRoom(model.RoomID(a.cfg.RoomList()[0]))
	a.registry.SetMode(model.ChamberModeStandby)
	a.SyncStoreFromRegistry()
	return nil
}

// StartPollers launches background monitor loops.
func (a *App) StartPollers() {
	go a.pollRF(a.activeCtx())
	go a.pollDwell(a.activeCtx())
}

// IngestProfile updates registry and store snapshot.
func (a *App) IngestProfile(sample model.ProfileSample) error {
	if err := a.registry.UpdateSample(sample); err != nil {
		return err
	}
	a.SyncStoreFromRegistry()
	a.telem.RecordProfile(a.store.Snapshot(time.Now().UTC()))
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
	decision := a.chambers.Evaluate(snap, a.cfg.PlasmaDeadbandGyMin, 200, plasmaOK)
	return model.ChamberStatus{
		ChamberID: a.cfg.ChamberID, Mode: a.registry.Mode(), EtchPhase: a.etchFSM.Phase(),
		RF: a.rfAmp.Status(), ActiveRoom: snap.ActiveRoom, Profile: snap,
		InterlockOK: decision.Allowed || decision.Code == "OK", ActiveAlarms: a.alarms.ActiveCount(),
		DeliveredGy: delivered, WindowOpen: !a.dwell.Closed(), UpdatedAt: now,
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

// EmergencyStop cancels root context and latches interlock.
func (a *App) EmergencyStop() error {
	a.chambers.SetEStop(true)
	a.registry.SetMode(model.ChamberModeInterlock)
	a.rfAmp.Abort()
	a.alarms.RaiseEStop(a.cfg.ChamberID)
	a.cancel()
	a.mu.Lock()
	a.rootCtx, a.cancel = context.WithCancel(context.Background())
	a.etchFSM.SetContext(a.rootCtx)
	a.mu.Unlock()
	if a.journal != nil {
		_ = a.journal.Append("estop", map[string]string{"chamber": a.cfg.ChamberID})
	}
	return nil
}

// ClearEmergencyStop clears estop latch.
func (a *App) ClearEmergencyStop() error {
	a.chambers.SetEStop(false)
	a.registry.SetMode(model.ChamberModeStandby)
	a.rfAmp.Idle()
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
	_, loadErr := a.loader.Load(cmd.RoomID, cmd.IssuedAt)
	decision := a.chambers.EvaluateRecipe(snap, a.cfg.PlasmaDeadbandGyMin, 200, plasmaOK, loadErr)
	if !decision.Allowed {
		a.alarms.Raise("INTERLOCK", fmt.Sprintf("%s: %v", decision.Code, decision.Reasons), a.cfg.ChamberID, model.SeverityCritical)
		return model.EtchResult{
			SessionID: cmd.SessionID, Phase: model.EtchFault, Message: decision.Code, CompletedAt: time.Now().UTC(),
		}, fmt.Errorf("interlock denied: %s", decision.Code)
	}
	if t, ok := a.tuners[cmd.RoomID]; ok {
		a.coord.SetTuner(t)
	}
	a.registry.SetMode(model.ChamberModeTreat)
	res, err := a.coord.Run(a.activeCtx(), cmd)
	a.telem.RecordEtch(res)
	if err != nil {
		if plasma.Classify(err) == "limit" {
			a.alarms.RaisePlasmaLimit(a.cfg.ChamberID, cmd.RoomID)
		}
		if errors.Is(err, model.EtchRecoverable) || errors.Is(err, rf.ErrRFReflect) {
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
	if a.journal != nil {
		_ = a.journal.Append("etch", res)
	}
	return res, nil
}

// EtchSwitch forwards to etch FSM.
func (a *App) EtchSwitch(req model.SwitchRequest) (model.SwitchResult, error) {
	if req.At.IsZero() {
		req.At = time.Now().UTC()
	}
	a.etchFSM.SetContext(a.activeCtx())
	a.registry.SetMode(model.ChamberModeTreat)
	return a.etchFSM.Transition(req)
}

// SyncStoreFromRegistry refreshes store from registry aggregates.
func (a *App) SyncStoreFromRegistry() {
	a.store.ReplaceAll(a.registry.AllProfiles(), a.registry.Mode(), a.registry.ActiveRoom())
}

// PrepareRoom runs bias + matcher prep used by orchestration.
func (a *App) PrepareRoom(room model.RoomID, energy model.EnergyMeV) error {
	if err := a.biasPlant.Precheck(a.activeCtx(), room, energy); err != nil {
		return err
	}
	t, ok := a.tuners[room]
	if !ok {
		return fmt.Errorf("unknown room %s", room)
	}
	return t.Adjust(a.activeCtx(), energy, 200)
}

// QuenchMagnet latches a bias quench for orchestration tests.
func (a *App) QuenchMagnet(id, reason string) error {
	return a.biasPlant.Quench(id, reason)
}

// PlasmaDelivered exposes cumulative room plasma for diagnostics/tests.
func (a *App) PlasmaDelivered(room model.RoomID) float64 {
	return a.plasmaMon.Delivered(room)
}

// Coordinator exposes etch path coordinator for tests.
func (a *App) Coordinator() *etch.Coordinator { return a.coord }

// EtchMachine exposes etch FSM for tests.
func (a *App) EtchMachine() *fsm.EtchMachine { return a.etchFSM }
