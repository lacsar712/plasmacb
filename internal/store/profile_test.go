package store_test

import (
	"testing"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
	"github.com/lacsar712/plasmacb/internal/store"
)

func TestSnapshotCopySafe(t *testing.T) {
	st := store.NewProfileStore("LINAC-01")
	p := model.EtchProfile{
		RoomID: "vault-a",
		Samples: map[string]model.ProfileSample{
			"L01": {RowID: "vault-a", LeafID: "L01", PlasmaRate: 200, Quality: 1, At: time.Now().UTC()},
		},
	}
	_ = st.UpsertProfile(p)
	snap := st.Snapshot(time.Now().UTC())
	snap.Profiles["vault-a"].Samples["L01"] = model.ProfileSample{PlasmaRate: 0}
	got, _ := st.GetProfile("vault-a")
	if got.Samples["L01"].PlasmaRate == 0 {
		t.Fatal("snapshot mutation affected store")
	}
}
