package app

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/lacsar712/plasmacb/internal/model"
)

// pollRF periodically samples RF health using the context-aware HTTP client.
func (a *App) pollRF(ctx context.Context) {
	ticker := time.NewTicker(a.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.tickRF(ctx)
		}
	}
}

func (a *App) tickRF(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:1/healthz", nil)
	if err != nil {
		return
	}
	resp, err := a.httpClient.Do(req)
	if err == context.Canceled || err == context.DeadlineExceeded {
		return
	}
	if resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	st := a.rf.Status()
	a.telem.RecordRF(st)
	ready := st.Online && (st.Phase == model.RFReady || st.Phase == model.RFDeliver)
	a.gates.SetRFReady(ready)
	a.gates.SetRFDriveOK(a.rfdrive.Healthy())
}

// pollRecipe advances recipe window ticks on the process clock cadence.
func (a *App) pollRecipe(ctx context.Context) {
	ticker := time.NewTicker(a.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.tickRecipe()
		}
	}
}

func (a *App) tickRecipe() {
	if !a.window.IsOpen() {
		return
	}
	a.mu.Lock()
	plasma := a.delivered
	a.mu.Unlock()
	closed, alarmed, err := a.window.Tick(plasma)
	if err != nil {
		return
	}
	if alarmed {
		a.alarms.Raise("WINDOW_DOSE", "recipe window plasma alarm", a.cfg.ChamberID, model.SeverityCritical)
	}
	if closed {
		a.registry.SetMode(model.ChamberModeStandby)
		a.SyncStoreFromRegistry()
	}
}

// StartPlasmaPoll starts a room plasma accumulation loop bound to a cancellable context.
func (a *App) StartPlasmaPoll(room model.RoomID) {
	a.mu.Lock()
	if a.plasmaCancel != nil {
		a.plasmaCancel()
		a.mu.Unlock()
		a.plasmaWG.Wait()
		a.mu.Lock()
	}
	ctx, cancel := context.WithCancel(a.rootCtx)
	a.plasmaCancel = cancel
	a.plasmaRoom = room
	a.plasmaWG.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.plasmaWG.Done()
		a.pollPlasma(ctx, room)
	}()
}

// ResetPlasmaSession cancels the active plasma poller and clears delivered plasma for the room.
func (a *App) ResetPlasmaSession(room model.RoomID) {
	a.mu.Lock()
	if a.plasmaCancel != nil {
		a.plasmaCancel()
		a.plasmaCancel = nil
	}
	a.plasmaRoom = ""
	a.mu.Unlock()
	a.plasmaWG.Wait()
	a.plasmaMon.Reset(room)
}

// pollPlasma periodically records chamber plasma for a room until ctx is cancelled.
func (a *App) pollPlasma(ctx context.Context, room model.RoomID) {
	interval := a.cfg.PollInterval
	if interval <= 0 {
		interval = 50 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			select {
			case <-ctx.Done():
				return
			default:
			}
			_ = a.plasmaMon.Record(model.PlasmaReading{
				ChamberID: "poll",
				RoomID:    room,
				PlasmaGy:    0.01,
				RateGyMin: 1,
				At:        time.Now().UTC(),
			})
		}
	}
}

// PlasmaDelivered exposes cumulative room plasma for diagnostics/tests.
func (a *App) PlasmaDelivered(room model.RoomID) float64 {
	return a.plasmaMon.Delivered(room)
}
