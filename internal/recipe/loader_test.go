package recipe_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/interlock"
	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/recipe"
	"github.com/lacsar712/plasmacb/internal/store"
)

func TestErrStaleRecipeErrorsIsThroughInterlock(t *testing.T) {
	st := store.NewRecipeStore("C-1")
	room := model.RoomID("vault-a")
	stale := time.Now().UTC().Add(-2 * time.Hour)
	_ = st.Upsert(store.RecipeRecord{RoomID: room, Profile: model.EtchProfile{RoomID: room, Samples: map[string]model.ProfileSample{"k": {}}, MeanPlasmaGy: 200, UpdatedAt: stale}, UpdatedAt: stale})
	loader := recipe.NewLoader(st, time.Minute)
	_, err := loader.Load(room, time.Now().UTC())
	wrapped := fmt.Errorf("recipe gate: %w", err)
	if !errors.Is(wrapped, recipe.ErrStaleRecipe) {
		t.Fatalf("errors.Is failed: %v", wrapped)
	}
	ch := interlock.NewChambers(true)
	decision := ch.EvaluateRecipe(st.Snapshot(time.Now().UTC()), 0.5, 200, true, wrapped)
	if decision.Code != "STALE_RECIPE" {
		t.Fatalf("code=%s", decision.Code)
	}
}
