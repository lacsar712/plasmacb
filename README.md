# plasmacb

Plasma etch chamber control service for RF impedance matching, bias interlock, and recipe-driven delivery.

## Build

```bash
go build ./...
go test ./...
```

## Run

```bash
go run ./cmd/plasmacb -addr :8090
```

## Architecture

- `app.RequestEtch` → `etch.Coordinator.Run` → `matcher.Tuner.Adjust`
- `fsm.EtchMachine.Transition` → `etch.Emitter.Emit(ctx)`
- `store.RecipeStore.Snapshot` — deep copy of profiles and recipe steps
- `config.DwellWindow` + `clock.ProcessClock` — dwell confirmation on process time
- `interlock.Chambers` + `DwellMonitor` — pre-etch safety and dwell windows

Module: `github.com/lacsar712/plasmacb` (Go 1.22)
