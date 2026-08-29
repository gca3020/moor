# Compose SDK adapter prototype findings

Verified on 2026-08-29 with Go 1.27.0, Docker Engine 29.7.2, Docker Desktop
4.88.1, Compose SDK v5.5.0, and Buildx v0.36.1-desktop.1.

## Verdict

A narrow Moor adapter is viable with two explicit seams:

1. Load and validate the project model directly with the Compose project's own
   `compose-go` dependency. Compose SDK's `LoadProject` always imports the
   process environment and cannot satisfy Moor's interpolation isolation.
2. Use `api.Compose` for `Up`, `Ps`, and `Down`. Construct its required
   in-process Docker CLI interface with an explicit Engine client and controlled
   configuration. For Moorings with `build:`, allow the SDK-maintained Buildx
   subprocess and discover its plugin path explicitly.

Moor does not invoke `docker compose`, translate its output, or reconstruct its
runtime behavior.

## Evidence

| Boundary | Observed behavior |
| --- | --- |
| Environment | `api.Compose.LoadProject` interpolated an unrelated process variable. Direct `compose-go` loading resolved the explicit value and left the ambient probe unset. |
| Docker construction | The SDK operated through an explicitly constructed API client using a supplied Engine URL and an otherwise empty Docker configuration. |
| Pull | Detached `Up` with `pull_policy: missing` pulled an image absent from the Engine. |
| Build | Detached `Up` built and tagged a local Dockerfile through explicitly discovered Buildx. Without plugin discovery Compose warned and fell back to the deprecated classic builder; Moor must not rely on that fallback. |
| Model inputs | The resolved model exposes absolute Compose-file, service `env_file`, config-file, bind-source, and build-context paths. It does not identify unrelated Mooring-local files, which remain covered by Moor's conservative tracked-directory digest. |
| Recreation | Normal convergence preserved container identity for an unchanged model and for unrelated-file and bind-content changes. It recreated for a Compose-model change and service `env_file` change. Config-file content did not trigger recreation. A changed build-context input rebuilt the image and recreated its service; an unrelated file outside the context did neither. Forced recreation always changed container identity. |
| Ownership metadata | Injected Moor repository/Mooring labels appeared on containers, managed networks, and managed volumes. |
| Collision safety | Preflight observation rejected a resource carrying the Compose project identity without exact Moor ownership and an unlabeled resource occupying an expected managed name. The same check must precede both `Up` and `Down`. |
| Observation | `Ps(All: true)` distinguished healthy, unhealthy, exited (including exit code), and restarting containers. |
| `down` | `Down(Volumes: false, Images: "")` removed runtime resources and preserved the named volume. |
| `destroy` | `Down(Volumes: true, Images: "")` additionally removed the managed named volume while preserving explicitly external networks and volumes. Images were never requested for removal. |

## Adapter constraints surfaced

- Pin Compose v5.5.0 and test the adapter on every dependency upgrade.
- Supply project name, Mooring directory, Compose paths, `.env` files, profiles,
  and interpolation inputs explicitly.
- Reproduce only the small operational post-processing that Compose's wrapper
  adds after `compose-go` loading: service selection/resource pruning where
  needed and Compose metadata labels alongside Moor ownership labels.
- Treat every tracked file recursively inside the Mooring directory as a digest
  input and force recreation when that digest changes. Compose's native config
  hash does not cover bind- or config-file contents.
- Observe both project-labelled resources and exact expected managed names
  before mutation. External resources remain operator-owned and are excluded
  from Moor ownership requirements.
- Require a compatible Buildx plugin only when the resolved project contains a
  build definition. Plugin discovery and registry authentication must come from
  explicit bootstrap configuration, not ambient Docker contexts.
- Preserve Compose pull policies. Do not add an independent pull step unless a
  later requirement demonstrates one is necessary.
