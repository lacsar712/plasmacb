// Package store persists etch profile maps and exposes deep-copy snapshots across requests.
package store

import (
	"fmt"
	"sync"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// ProfileStore is the cross-request source of truth for etch profile aggregates.
type ProfileStore struct {
	mu         sync.RWMutex
	chamberID    string
	mode       model.ChamberMode
	activeRoom model.RoomID
	profiles   map[model.RoomID]model.EtchProfile
	meta       map[string]string
}

// NewProfileStore allocates an empty store for a chamber.
func NewProfileStore(chamberID string) *ProfileStore {
	return &ProfileStore{
		chamberID:  chamberID,
		mode:     model.ChamberModeStandby,
		profiles: make(map[model.RoomID]model.EtchProfile),
		meta:     make(map[string]string),
	}
}

// UpsertProfile replaces a room profile under write lock.
func (s *ProfileStore) UpsertProfile(p model.EtchProfile) error {
	if p.RoomID == "" {
		return fmt.Errorf("room id required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles[p.RoomID] = model.CloneProfile(p)
	return nil
}

// ReplaceAll atomically replaces the entire profile map from a registry view.
func (s *ProfileStore) ReplaceAll(profiles map[model.RoomID]model.EtchProfile, mode model.ChamberMode, active model.RoomID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles = model.CloneProfileMap(profiles)
	s.mode = mode
	s.activeRoom = active
}

// GetProfile returns one room profile copy.
func (s *ProfileStore) GetProfile(id model.RoomID) (model.EtchProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profiles[id]
	if !ok {
		return model.EtchProfile{}, false
	}
	return model.CloneProfile(p), true
}

// Snapshot returns a deep-copied etch profile snapshot safe for concurrent HTTP handlers.
// Callers mutating the returned Profiles map must not affect subsequent requests.
func (s *ProfileStore) Snapshot(now time.Time) model.EtchProfileSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return model.EtchProfileSnapshot{
		Profiles:   model.CloneProfileMap(s.profiles),
		CapturedAt: now,
		Mode:       s.mode,
		ChamberID:    s.chamberID,
		ActiveRoom: s.activeRoom,
	}
}

// SetMeta stores operator annotations without touching profile maps.
func (s *ProfileStore) SetMeta(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.meta[key] = value
}

// Meta returns a copy of annotation map.
func (s *ProfileStore) Meta() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.meta))
	for k, v := range s.meta {
		out[k] = v
	}
	return out
}

// ProfileCount reports how many rooms are currently tracked.
func (s *ProfileStore) ProfileCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.profiles)
}

// Clear removes all profiles (used on chamber reset).
func (s *ProfileStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles = make(map[model.RoomID]model.EtchProfile)
	s.mode = model.ChamberModeStandby
	s.activeRoom = ""
}

// DiffPlasmaTargets returns rooms whose mean plasma drifts beyond deadband.
func (s *ProfileStore) DiffPlasmaTargets(deadband, targetGyMin float64) []model.RoomID {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []model.RoomID
	for id, p := range s.profiles {
		if !model.WithinPlasmaBand(p, targetGyMin, deadband) {
			out = append(out, id)
		}
	}
	return out
}

// SetActiveRoom updates the routed room without replacing profiles.
func (s *ProfileStore) SetActiveRoom(room model.RoomID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeRoom = room
}

// ActiveRoom returns the currently routed room.
func (s *ProfileStore) ActiveRoom() model.RoomID {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeRoom
}

// Mode returns current chamber mode.
func (s *ProfileStore) Mode() model.ChamberMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}
