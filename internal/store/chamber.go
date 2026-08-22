package store

import "github.com/lacsar712/plasmacb/internal/model"

// ChamberView exposes chamber routing metadata from the recipe store.
type ChamberView struct {
	store *RecipeStore
}

// Chamber returns a read-only chamber view.
func (s *RecipeStore) Chamber() *ChamberView {
	return &ChamberView{store: s}
}

// Mode returns current chamber mode.
func (v *ChamberView) Mode() model.ChamberMode {
	v.store.mu.RLock()
	defer v.store.mu.RUnlock()
	return v.store.mode
}

// ActiveRoom returns the currently routed room.
func (v *ChamberView) ActiveRoom() model.RoomID {
	v.store.mu.RLock()
	defer v.store.mu.RUnlock()
	return v.store.activeRoom
}

// ChamberID returns the bound chamber identifier.
func (v *ChamberView) ChamberID() string {
	v.store.mu.RLock()
	defer v.store.mu.RUnlock()
	return v.store.chamberID
}
