# Docker Compose SDK boundary for Moor

Research date: 2026-08-28. Sources are current first-party Docker and Compose documentation and source.

## Conclusion

Moor should pin a stable `github.com/docker/compose/v5` release and place it behind a narrow internal adapter. Compose v5 is the first major release explicitly supported as an SDK for third-party software; its release notes say it introduced SDK-oriented construction that does not require the Docker CLI. Moor therefore does not need to shell out or build a parallel Compose/Docker execution model. ([Compose v5 release notes](https://github.com/docker/compose/releases/tag/v5.0.0))

Use the SDK as both the model-loading and workload-operation boundary:

- `api.Compose.LoadProject` for standard Compose discovery/loading and validation.
- `api.Compose.Up` for build, pull-policy handling, creation, recreation, and start.
- `api.Compose.Ps` for project-scoped container state and Docker health status.
- `api.Compose.Down` for project-scoped removal, optionally including volumes.

The public `api.Compose` interface explicitly describes third-party use and exposes these operations. ([Compose SDK API](https://github.com/docker/compose/blob/main/pkg/api/api.go))

## Project loading and environment isolation

`api.ProjectLoadOptions` exposes the project name, explicit Compose paths, working directory, environment files, profiles, offline mode, and lower-level compose-go project options. This is enough for Moor to set a deterministic working directory and project identity rather than relying on the daemon process current directory. ([ProjectLoadOptions](https://github.com/docker/compose/blob/main/pkg/api/api.go#L44-L82))

Compose-go normally supports OS environment and `.env` convenience loading, but Moor must not blindly use ambient daemon values. Build project options from explicit inputs and test precedence. The Compose specification documents that a project `.env` participates in interpolation and that the local project environment can override it. ([compose-go usage](https://github.com/compose-spec/compose-go), [Compose specification](https://github.com/compose-spec/compose-spec/blob/main/spec.md))

MVP implication: decide the allowed interpolation inputs in the manifest/bootstrap ticket, pass them explicitly, and add tests proving unrelated `moord` environment variables cannot enter the resolved model.

## Apply, build, and pull policy

`Up` accepts `api.UpOptions`, whose create phase supports build options and recreation policy. `api.RecreateForce` forces service-container recreation. The SDK convergence code also evaluates each service's Compose `pull_policy`; Moor should preserve the resolved model policy instead of adding its own implicit registry-pull behavior. ([Compose SDK API](https://github.com/docker/compose/blob/main/pkg/api/api.go), [Compose pull implementation](https://github.com/docker/compose/blob/main/pkg/compose/pull.go), [Compose create behavior](https://docs.docker.com/reference/cli/docker/compose/create/))

Compose v5 delegates builds to Docker Bake rather than maintaining a separate internal builder. Moor can support Compose `build` through the SDK, but the exact host dependencies and progress plumbing need an integration spike against the pinned release. ([Compose v5 release notes](https://github.com/docker/compose/releases/tag/v5.0.0))

Recommended MVP call shape:

- Load the complete project using explicit working directory, config paths, project name, and allowed interpolation inputs.
- Call `Up` in detached mode.
- Set forced recreation only when Moor's tracked-input digest changes; otherwise allow Compose convergence to repair drift.
- Do not independently call `Pull` unless a later design proves `Up` does not honor the model policy needed by Moor.
- Keep service pruning opt-in; the create API distinguishes ignoring and removing orphans.

## Observation and health

`Ps(projectName, api.PsOptions{All: true})` returns project-scoped container summaries including service, state, status, health, exit code, and labels. That is sufficient for an MVP snapshot of structural presence and workload health. ([Compose SDK API](https://github.com/docker/compose/blob/main/pkg/api/api.go#L2807-L2878))

Compose also exposes event and log streams, but Moor should translate observations into Moor-domain conditions/events. Raw Compose/Docker streams are not a durable controller event store.

## Ownership labels

Compose's loaded model contains `CustomLabels` for services and project resources, and the SDK merges custom labels into created Docker objects. Compose itself applies project/service labels. Moor can inject its ownership labels into the resolved project before `Up`, but must verify label coverage experimentally for containers, networks, and volumes in the pinned release. ([Compose loader](https://github.com/docker/compose/blob/main/pkg/compose/loader.go), [Compose create implementation](https://github.com/docker/compose/blob/main/pkg/compose/create.go), [Compose network labels](https://docs.docker.com/reference/compose-file/networks/), [Compose volume labels](https://docs.docker.com/reference/compose-file/volumes/))

Do not assume labels alone make a colliding project safe. Before mutation, observe all resources in the target Compose project and reject any resource lacking the exact repository and Mooring ownership identity.

## Removal-policy mapping

The agreed policies map cleanly to Compose SDK behavior:

- `retain`: do not call a destructive Compose operation; stop managing the project.
- `remove`: call `Down` with `Volumes: false` and `Images: ""`.
- `destroy`: call `Down` with `Volumes: true` and `Images: ""`.

Compose down removes project containers and networks by default, preserves named and anonymous volumes unless volume removal is requested, never removes external networks or volumes, and supports independent image removal. Moor should always leave image removal disabled. ([Compose down documentation](https://docs.docker.com/reference/cli/docker/compose/down/), [Compose SDK DownOptions](https://github.com/docker/compose/blob/main/pkg/api/api.go#L2492-L2517))

One semantic caveat must be explicit in the product spec: `destroy` cannot delete resources declared `external`, because Compose treats their lifecycle as operator-owned. ([Compose volumes](https://docs.docker.com/reference/compose-file/volumes/), [Compose networks](https://docs.docker.com/reference/compose-file/networks/))

## What still needs a prototype

Before implementation commits to the adapter, build a gated Docker integration spike against the pinned stable Compose v5 release to verify:

1. SDK construction using the Docker Engine connection without ambient Docker CLI configuration.
2. Strictly explicit interpolation inputs and `.env` precedence.
3. `pull_policy` and local build behavior through detached `Up`.
4. Forced whole-project recreation when the Mooring digest changes.
5. Custom ownership-label coverage on containers, networks, and volumes.
6. Collision detection before `Up` and `Down`.
7. `Ps` health/state reporting for running, exited, restarting, and unhealthy containers.
8. `remove` versus `destroy`, including external resources.

These are verification risks, not reasons to reimplement Compose. Pinning is important because Moor is compiling a substantial operational dependency into the daemon, and minor SDK behavior can change independently of Moor.
