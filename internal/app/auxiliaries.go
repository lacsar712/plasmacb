package app

import (
	"fmt"

	"github.com/lacsar712/plasmacb/internal/matcher"
	"github.com/lacsar712/plasmacb/internal/config"
	"github.com/lacsar712/plasmacb/internal/journal"
	"github.com/lacsar712/plasmacb/internal/magnet"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/steering"
)

// AuxPlant bundles optional chamber auxiliaries used by the control desk.
type AuxPlant struct {
	Matcher map[model.RoomID]*matcher.System
	Magnets    *magnet.Rack
	Steering   *steering.Rack
	Journal    *journal.Writer
}

// InitAux constructs default auxiliaries for a chamber.
func InitAux(chamberID, journalPath string, cfg config.Config) (*AuxPlant, error) {
	mrack := magnet.NewRack()
	mrack.Register(magnet.NewBendMagnet("BM-01", cfg.MagnetMaxFieldT))
	mrack.Register(magnet.NewBendMagnet("BM-02", cfg.MagnetMaxFieldT))
	srack := steering.NewRack()
	srack.Register(steering.NewCoil("ST-01", cfg.SteeringMaxOffsetMM, 1.0))
	srack.Register(steering.NewCoil("ST-02", cfg.SteeringMaxOffsetMM, 0.8))
	coll := make(map[model.RoomID]*matcher.System)
	for _, room := range cfg.RoomList() {
		rid := model.RoomID(room)
		sys := matcher.NewSystem(rid)
		sys.AddBank(matcher.NewBank("A", cfg.LeavesPerBank, 20))
		sys.AddBank(matcher.NewBank("B", cfg.LeavesPerBank, 20))
		coll[rid] = sys
	}
	var jw *journal.Writer
	var err error
	if journalPath != "" {
		jw, err = journal.Open(journalPath, chamberID, 128)
		if err != nil {
			return nil, err
		}
	}
	return &AuxPlant{
		Matcher: coll,
		Magnets:    mrack,
		Steering:   srack,
		Journal:    jw,
	}, nil
}

// CloseAux closes journal if open.
func CloseAux(a *AuxPlant) error {
	if a == nil || a.Journal == nil {
		return nil
	}
	return a.Journal.Close()
}

// PrepareRoom runs matcher + magnet + steering checks before etch delivery.
func (a *AuxPlant) PrepareRoom(room model.RoomID, energy model.EnergyMeV) error {
	field := float64(energy) / 100.0
	if err := a.Magnets.SetAllFields(field); err != nil {
		return fmt.Errorf("prepare room %s magnets: %w", room, err)
	}
	sys, ok := a.Matcher[room]
	if !ok {
		return fmt.Errorf("unknown room %s", room)
	}
	if err := sys.ApplyField(15); err != nil {
		return err
	}
	a.Steering.CenterAll()
	return nil
}

// MagnetStates returns bending magnet telemetry.
func (a *AuxPlant) MagnetStates() []model.MagnetState {
	if a.Magnets == nil {
		return nil
	}
	return a.Magnets.AllStates()
}

// MatcherLeaves returns merged leaf positions for a room.
func (a *AuxPlant) MatcherLeaves(room model.RoomID) map[string]model.LeafPosition {
	sys, ok := a.Matcher[room]
	if !ok || sys == nil {
		return nil
	}
	return sys.AllLeaves()
}
