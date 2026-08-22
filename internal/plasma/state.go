// Package plasma tracks ionization chamber readings and profile aggregates.
package plasma

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// Registry aggregates profile samples into per-room etch profiles.
type Registry struct {
	mu         sync.RWMutex
	chamberID  string
	mode       model.ChamberMode
	activeRoom model.RoomID
	profiles   map[model.RoomID]model.EtchProfile
	targetGy   float64
}

// NewRegistry creates an empty profile registry.
func NewRegistry(chamberID string, targetGyMin float64) *Registry {
	return &Registry{
		chamberID: chamberID,
		mode:      model.ChamberModeStandby,
		profiles:  make(map[model.RoomID]model.EtchProfile),
		targetGy:  targetGyMin,
	}
}

func (r *Registry) SetMode(m model.ChamberMode) {
	r.mu.Lock()
	r.mode = m
	r.mu.Unlock()
}

func (r *Registry) SetActiveRoom(room model.RoomID) {
	r.mu.Lock()
	r.activeRoom = room
	r.mu.Unlock()
}

func (r *Registry) UpdateSample(sample model.ProfileSample) error {
	if err := model.ValidateProfileSample(sample); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	room := model.RoomID(sample.RowID)
	p, ok := r.profiles[room]
	if !ok {
		p = model.EtchProfile{RoomID: room, Leaves: map[string]model.LeafPosition{}, Samples: map[string]model.ProfileSample{}}
	}
	if p.Samples == nil {
		p.Samples = make(map[string]model.ProfileSample)
	}
	key := fmt.Sprintf("%s:%s", sample.RowID, sample.LeafID)
	p.Samples[key] = sample
	p.MeanPlasmaGy = model.AggregateProfileMean(p.Samples)
	p.UpdatedAt = sample.At
	r.profiles[room] = p
	return nil
}

func (r *Registry) AllProfiles() map[model.RoomID]model.EtchProfile {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return model.CloneProfileMap(r.profiles)
}

func (r *Registry) Balanced(deadband float64) (bool, []model.RoomID) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var bad []model.RoomID
	for id, p := range r.profiles {
		if !model.WithinPlasmaBand(p, r.targetGy, deadband) {
			bad = append(bad, id)
		}
	}
	return len(bad) == 0, bad
}

func (r *Registry) Mode() model.ChamberMode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.mode
}

func (r *Registry) ActiveRoom() model.RoomID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.activeRoom
}

func (r *Registry) SeedRoom(room model.RoomID, leaves int, energy model.EnergyMeV, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := model.EtchProfile{
		RoomID: room, EnergyMeV: energy, MeanPlasmaGy: r.targetGy, UpdatedAt: now,
		Leaves: make(map[string]model.LeafPosition), Samples: make(map[string]model.ProfileSample),
	}
	for i := 1; i <= leaves; i++ {
		id := fmt.Sprintf("L%02d", i)
		p.Leaves[id] = model.LeafPosition{LeafID: id, Bank: "A"}
		p.Samples[id] = model.ProfileSample{RowID: string(room), LeafID: id, PlasmaRate: r.targetGy, Quality: 0.99, At: now, Source: "seed"}
	}
	r.profiles[room] = p
}
