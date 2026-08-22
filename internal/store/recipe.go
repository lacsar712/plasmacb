// Package store persists recipe maps and exposes deep-copy snapshots across requests.
package store

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// RecipeStep is one ordered step in a chamber recipe sequence.
type RecipeStep struct {
	Index  int               `json:"index"`
	Action string            `json:"action"`
	Params map[string]string `json:"params"`
}

// RecipeRecord aggregates profile and step sequence for one room.
type RecipeRecord struct {
	RoomID    model.RoomID      `json:"roomId"`
	Profile   model.EtchProfile `json:"profile"`
	Steps     []RecipeStep      `json:"steps"`
	EnergyMeV model.EnergyMeV   `json:"energyMeV"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// RecipeStore is the cross-request source of truth for chamber recipes.
type RecipeStore struct {
	mu         sync.RWMutex
	chamberID  string
	mode       model.ChamberMode
	activeRoom model.RoomID
	records    map[model.RoomID]RecipeRecord
}

// NewRecipeStore allocates an empty store for a chamber.
func NewRecipeStore(chamberID string) *RecipeStore {
	return &RecipeStore{
		chamberID: chamberID,
		mode:      model.ChamberModeStandby,
		records:   make(map[model.RoomID]RecipeRecord),
	}
}

// Upsert replaces one room recipe under write lock.
func (s *RecipeStore) Upsert(rec RecipeRecord) error {
	if rec.RoomID == "" {
		return fmt.Errorf("room id required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[rec.RoomID] = cloneRecord(rec)
	return nil
}

// ReplaceAll atomically replaces all records from a registry view.
func (s *RecipeStore) ReplaceAll(profiles map[model.RoomID]model.EtchProfile, mode model.ChamberMode, active model.RoomID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[model.RoomID]RecipeRecord, len(profiles))
	for id, p := range profiles {
		prev := s.records[id]
		prev.RoomID = id
		prev.Profile = model.CloneProfile(p)
		prev.EnergyMeV = p.EnergyMeV
		prev.UpdatedAt = p.UpdatedAt
		prev.Steps = cloneSteps(prev.Steps)
		next[id] = prev
	}
	s.records = next
	s.mode = mode
	s.activeRoom = active
}

// Snapshot returns a deep-copied profile view safe for concurrent HTTP handlers.
func (s *RecipeStore) Snapshot(now time.Time) model.EtchProfileSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	profiles := make(map[model.RoomID]model.EtchProfile, len(s.records))
	for id, rec := range s.records {
		profiles[id] = model.CloneProfile(rec.Profile)
	}
	return model.EtchProfileSnapshot{
		Profiles: profiles, CapturedAt: now, Mode: s.mode,
		ChamberID: s.chamberID, ActiveRoom: s.activeRoom,
	}
}

// RecipeSnapshot returns a deep copy including step slices.
func (s *RecipeStore) RecipeSnapshot() map[model.RoomID]RecipeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[model.RoomID]RecipeRecord, len(s.records))
	for id, rec := range s.records {
		out[id] = cloneRecord(rec)
	}
	return out
}

// Steps returns a deep copy of steps for a room.
func (s *RecipeStore) Steps(room model.RoomID) ([]RecipeStep, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[room]
	if !ok {
		return nil, false
	}
	return cloneSteps(rec.Steps), true
}

// SetActiveRoom updates routed room.
func (s *RecipeStore) SetActiveRoom(room model.RoomID) {
	s.mu.Lock()
	s.activeRoom = room
	s.mu.Unlock()
}

func cloneRecord(rec RecipeRecord) RecipeRecord {
	out := rec
	out.Profile = model.CloneProfile(rec.Profile)
	out.Steps = cloneSteps(rec.Steps)
	return out
}

func cloneSteps(steps []RecipeStep) []RecipeStep {
	if steps == nil {
		return nil
	}
	out := make([]RecipeStep, len(steps))
	for i, st := range steps {
		out[i] = st
		if st.Params != nil {
			out[i].Params = make(map[string]string, len(st.Params))
			for k, v := range st.Params {
				out[i].Params[k] = v
			}
		}
	}
	return out
}
