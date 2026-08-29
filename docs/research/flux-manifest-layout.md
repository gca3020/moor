# Flux repository layout patterns relevant to Moor

Research scope: current first-party Flux documentation and Flux-owned example repositories. This note describes patterns; it does not choose Moor's design.

## How Flux splits the concerns

Flux has three distinct layers that are easy to conflate:

1. **Bootstrap/installation manifests.** Bootstrap writes the controller installation to `<cluster-path>/flux-system/gotk-components.yaml`, the Git sync configuration to `gotk-sync.yaml`, and a Kustomize aggregator to `kustomization.yaml`. The cluster path is the reconciliation entry point and is unique per cluster in a multi-cluster repository. ([Flux bootstrap customization](https://fluxcd.io/flux/installation/configuration/bootstrap-customization/), [Flux upgrade](https://fluxcd.io/flux/installation/upgrade/))
2. **Source objects.** A Flux `GitRepository` declares where and what revision to fetch. The source controller materializes the fetched revision as an immutable artifact whose status includes its commit revision and digest. ([Flux GitRepository documentation](https://fluxcd.io/flux/components/source/gitrepositories/))
3. **Reconciliation objects.** A Flux `Kustomization` selects a path within a source artifact and owns reconciliation policy such as interval, pruning, waiting/health checks, timeout, and dependencies. It builds and applies the Kubernetes manifests below that path. ([Flux Kustomization documentation](https://fluxcd.io/flux/components/kustomize/kustomizations/), [Flux Kustomization API](https://fluxcd.io/flux/components/kustomize/api/v1/))

Thus Flux's `kustomization.yaml` and Flux `Kustomization` are different things: the former is a Kustomize file that aggregates resources; the latter is a controller resource selecting and reconciling a source path.

## Flux's monorepo organization

The official monorepo guide shows three top-level areas:

```text
apps/
  base/
  production/
  staging/
infrastructure/
  base/
  production/
  staging/
clusters/
  production/
  staging/
```

Each `clusters/<environment>` directory is an entry point that references the app and infrastructure overlays for that target. Splitting apps from infrastructure lets Flux express ordering—for example, controllers/add-ons before applications—and the `base` plus environment directories are Kustomize's reuse/overlay model. ([Flux repository structure guide](https://fluxcd.io/flux/guides/repository-structure/))

The simpler getting-started example keeps bootstrap output and per-application `GitRepository`/`Kustomization` declarations together under `clusters/<cluster>/`; each reconciliation object points at the actual application manifests via `sourceRef` plus `path`. This demonstrates that a cluster entry point can be an index of independently reconciled units rather than a directory scanner. ([Flux getting started](https://fluxcd.io/flux/get-started/))

Flux does not prescribe one universal repository shape. Its first-party guide also documents repo-per-environment, repo-per-team, and repo-per-app patterns. Those variants mainly address access boundaries, team ownership, and promotion across environments. ([Flux repository structure guide](https://fluxcd.io/flux/guides/repository-structure/))

## Patterns Moor could borrow

- **Keep bootstrap configuration separate from Git desired state.** Flux bootstrap identifies the repository/ref/path and installs the reconciler; repository content describes what that reconciler should manage. For Moor, this suggests not mixing daemon/Docker connection credentials with application manifests.
- **Use a small explicit entry point.** Flux's cluster path is the root of a target's desired state, while individual reconciliation objects point to workload paths. Moor could similarly have one repository manifest enumerate or reference independently reconciled application manifests.
- **Separate identity/policy from workload format.** A Flux `Kustomization` does not replace Kubernetes manifests; it points at them and attaches reconciliation policy. Analogously, a Moor application manifest can identify a Compose directory and carry Moor policy without copying the Compose service model.
- **Treat a fetched commit as one candidate snapshot.** Flux source artifacts carry commit revision and digest. Moor can borrow the immutable-snapshot boundary even if it does not need a separate artifact-serving controller.
- **Make directory names communicate responsibility.** Flux's `apps/`, `infrastructure/`, and target entry-point directories are organizational conventions, not required object discovery. Moor may benefit from an `apps/` convention while keeping paths explicit.
- **Preserve room for later sources without modeling them now.** Flux separates source acquisition from reconciliation, enabling additional repositories and OCI/Helm sources. Moor's MVP can keep one bootstrap-configured Git source while choosing a manifest shape that does not fuse application identity to a Git URL.

## Kubernetes-specific complexity Moor should not copy into a single-host MVP

- **Generated self-management manifests.** `gotk-components.yaml` and `gotk-sync.yaml` exist because Flux installs and upgrades several controllers inside Kubernetes. A native `moord` daemon does not need Git-managed copies of its own installation manifests.
- **Kustomize bases, overlays, patches, and recursive resource aggregation.** These solve Kubernetes manifest composition and environment promotion. Compose already supplies its own file-merging and interpolation model; adding Kustomize-like composition would create a second workload configuration language.
- **A CRD-shaped `apiVersion`/`kind`/`metadata` envelope solely for Kubernetes familiarity.** Flux needs Kubernetes API objects, namespaces, status subresources, and controller conventions. Moor can version its schema without copying Kubernetes object machinery.
- **Source objects per application in the MVP.** Flux needs `GitRepository`, `OCIRepository`, `HelmRepository`, and related references because it supports many sources and controllers. Moor's agreed MVP has one repository and one host, so separately declared source resources add indirection without current capability.
- **Cluster/environment overlay trees.** Flux's `clusters/production` and `clusters/staging` exist to target multiple Kubernetes clusters/environments. Moor's single managed host has no equivalent target dimension yet.
- **Kubernetes ordering machinery by default.** Flux `dependsOn`, readiness expressions, service accounts, namespaces, and health gates address CRDs/controllers and Kubernetes authorization. Compose already defines service dependencies; cross-application ordering should be added only if Moor demonstrates a distinct need.
- **Multi-tenancy and RBAC topology.** Flux's repo-per-team layout, namespace boundaries, service-account impersonation, and cross-namespace controls are designed for shared Kubernetes clusters. They are outside a single trusted operator/single Docker Engine MVP. ([Flux multi-tenancy example](https://github.com/fluxcd/flux2-multi-tenancy))

## A useful translation boundary

The closest conceptual translation is not “copy Flux manifests.” It is:

```text
Flux bootstrap repo/ref/path       -> moord bootstrap configuration
Flux target entry point           -> Moor repository manifest
Flux Kustomization                -> Moor application manifest
Kustomization.spec.path           -> path to the application's Compose directory
Kustomization reconciliation policy -> Moor-owned deletion/reconciliation policy
Kubernetes manifests at that path -> Compose project files at that path
```

That translation borrows Flux's separation of source, index, policy, and workload while avoiding its Kubernetes execution model.
