package store_test

import (
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/store"
)

func TestRecipeSnapshotDeepCopySteps(t *testing.T) {
	st := store.NewRecipeStore("C-1")
	now := time.Now().UTC()
	room := model.RoomID("vault-a")
	_ = st.Upsert(store.RecipeRecord{
		RoomID: room,
		Profile: model.EtchProfile{RoomID: room, Leaves: map[string]model.LeafPosition{}, Samples: map[string]model.ProfileSample{}, MeanPlasmaGy: 200, UpdatedAt: now},
		Steps: []store.RecipeStep{{Index: 0, Action: "dwell", Params: map[string]string{"gas": "Ar"}}},
		UpdatedAt: now,
	})
	snap := st.RecipeSnapshot()
	mut := snap[room]
	mut.Steps[0].Params["gas"] = "mutated"
	again, _ := st.Steps(room)
	if again[0].Params["gas"] != "Ar" {
		t.Fatalf("step slice alias leaked: %q", again[0].Params["gas"])
	}
}
