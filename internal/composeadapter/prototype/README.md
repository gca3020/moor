# Compose SDK adapter prototype

This is throwaway integration code for the Wayfinder ticket
“Prototype the pinned Compose SDK adapter.” It is not Moor's production adapter.

The spike asks whether a narrow adapter around the pinned Compose v5 SDK can
load a project from explicit inputs, apply and observe it, attach Moor ownership
metadata, reject ownership collisions, and map Moor's `down` and `destroy`
deletion policies without invoking the Compose CLI or inheriting ambient Docker
CLI configuration.

## Loading decision

Compose v5.5.0's `api.Compose.LoadProject` always imports `os.Environ()`. The
prototype reproduced interpolation from an unrelated process variable even
when explicit inputs were supplied. Moor therefore loads the same Compose
model through `compose-go` directly, adds the operational metadata required by
Compose and Moor, and reserves `api.Compose` for runtime operations. Mutating
the process environment around `LoadProject` was rejected because it cannot be
isolated from concurrent goroutines.

Compose's native build path is allowed to execute the maintained Buildx plugin.
Moor itself does not construct CLI commands or invoke `docker compose`; Buildx
discovery is explicit, and Moorings without `build:` do not need the plugin.
The deprecated classic-builder fallback is not an integration strategy.

Run it only against a disposable Docker Engine. The scenario harness and its
fixtures will be added incrementally as each integration boundary is exercised.

## Run

Each Docker-backed scenario requires an explicit Engine URL. `pull-build` also
requires an explicit directory containing `docker-buildx`.

```sh
go run ./internal/composeadapter/prototype \
  --fixture ./internal/composeadapter/prototype/fixtures/environment \
  environment

go run ./internal/composeadapter/prototype \
  --docker-host unix:///path/to/docker.sock \
  lifecycle

go run ./internal/composeadapter/prototype \
  --docker-host unix:///path/to/docker.sock \
  --fixture ./internal/composeadapter/prototype/fixtures/observation \
  observation

go run ./internal/composeadapter/prototype \
  --docker-host unix:///path/to/docker.sock \
  --fixture ./internal/composeadapter/prototype/fixtures/changes \
  changes

go run ./internal/composeadapter/prototype \
  --docker-host unix:///path/to/docker.sock \
  --buildx-plugin-dir /path/to/docker/cli-plugins \
  --fixture ./internal/composeadapter/prototype/fixtures/pull-build \
  pull-build

go run ./internal/composeadapter/prototype \
  --docker-host unix:///path/to/docker.sock \
  --fixture ./internal/composeadapter/prototype/fixtures/external \
  external
```

See [RESULTS.md](RESULTS.md) for the captured evidence and adapter constraints.
