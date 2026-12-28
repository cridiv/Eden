# platform (Engineer 2 / Joshua)

This folder owns the Virtax platform pieces:

- `cmd/eden` — the `eden` CLI
- `cmd/virtax-sessiond` — the in-machine guest service
- `internal/cli` — CLI commands
- `internal/virtax` — Virtax control API client
- `internal/capture` — file, package, and service capture
- `internal/hooks` — `before-capture`, `after-start-from-point`, `after-wake`
- `internal/sessiond` — guest service handlers
- `examples/` — canonical `eden.yaml` and the runnable Node + Postgres demo app
  (`examples/demo-app`)
- `image/`, `deploy/`, `scripts/` — oci image, `cluster.toml` example, and build/install/demo scripts

See `BUILD_PLAN.md` for the detailed day-by-day build plan, Virtax constraints,
contract gaps to settle with James, and testing strategy.

Contracts live in `../shared/` and are shared with `../history/` (Engineer 1 / James).
Build everything from the repo root with `go build ./...`.
