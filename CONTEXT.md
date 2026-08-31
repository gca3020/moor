# Moor

Moor is a GitOps application for reconciling Docker Compose workloads on a single Docker host.

## Language

**Operator**:
The self-hoster who configures Moor and owns the Docker host it manages.
_Avoid_: Administrator, platform team

**Desired state**:
The declarative Mooring configuration accepted from the configured Git repository.
_Avoid_: Deployment instructions, release script

**Desired-state change**:
A change in accepted declarative state. At repository scope, it occurs when a new Candidate revision is accepted; for one Mooring, it occurs when that Mooring's recursive tracked-directory digest differs from its last successfully applied digest. A pushed commit that is not selected, does not validate, or does not affect a Mooring's digest is not a desired-state change for that Mooring.
_Avoid_: Git drift, any Git push

**Active-checkout drift**:
A local modification or deletion of a Git-tracked file in the active checkout relative to the Accepted repository revision, whether made by an operator, a process, or a container with access to the path.
_Avoid_: Desired-state change, Docker drift

**Docker drift**:
A divergence between an accepted, previously applied Mooring and its current Moor-managed Docker resources while that Mooring's desired-state digest is unchanged, such as a managed container being stopped or deleted.
_Avoid_: Desired-state change, active-checkout drift, health-check failure

**Repository run**:
One serialized end-to-end daemon cycle that fetches and validates a Candidate revision, accepts and promotes it when valid, repairs the active checkout, and then reconciles Moorings without advancing the checkout mid-run.
_Avoid_: Mooring reconciliation, Git sync

**Reconciliation**:
The repeatable comparison and convergence of a Docker host toward the desired state, including correction of observable drift.
_Avoid_: Deployment, synchronization

**Mooring reconciliation**:
The Docker-facing phase of a Repository run for one current or removed Mooring, performed only after repository validation and active-checkout promotion succeed. It observes ownership, invokes the required Compose convergence or removal operation, and records the outcome; it excludes Git acquisition, validation, acceptance, and active-checkout reset.
_Avoid_: Repository run, Git synchronization

**Source of truth**:
The configured Git repository and revision from which Moor accepts desired state.
_Avoid_: Control plane database

**Repository ID**:
The stable, operator-chosen identity of the configured repository within a Moor installation. Together with a Mooring ID, it identifies Moor-owned Docker resources and remains unchanged when the Git URL, Revision selector, credentials, Moor root, or Mooring path changes.
_Avoid_: Git URL, repository name, checkout path

**Revision selector**:
The operator-configured Git revision expression that Moor resolves after fetching the source-of-truth repository. It may move over time, as a branch does, or remain pinned, as a tag or commit hash does.
_Avoid_: Branch, version

**Candidate revision**:
The immutable Git commit identified by resolving the Revision selector after a successful fetch and considered for acceptance as desired state.
_Avoid_: Latest commit, branch head

**Accepted repository revision**:
The most recent Candidate revision whose Repository manifest and every declared Mooring validated successfully. It is materialized in the durable active checkout and remains the repository's desired state until a newer Candidate revision is accepted.
_Avoid_: Applied revision, accepted Mooring revision

**Applied Mooring revision**:
The Accepted repository revision most recently applied successfully for one Mooring. It may lag behind the active desired state after that Mooring's apply failure.
_Avoid_: Desired revision, latest revision

**Candidate checkout**:
The process-private, disposable repository checkout used to fetch, resolve, and validate a Candidate revision before it can affect the durable active checkout.
_Avoid_: Active checkout, linked worktree

**Active checkout**:
The single durable repository checkout at a stable host-visible path from which all accepted Moorings are reconciled. Moor advances it only after accepting a Candidate revision for the repository as a whole.
_Avoid_: Candidate checkout, linked worktree, per-Mooring checkout

**Moor root**:
The configured directory within the source-of-truth repository that contains the Repository manifest and bounds all repository-managed Mooring directories. It is the repository root when no subdirectory is configured.
_Avoid_: Working directory, checkout root

**Mooring**:
An independently reconciled Docker Compose project explicitly declared by Moor configuration in the source-of-truth repository.
_Avoid_: Application, stack, workload

**Mooring ID**:
The stable, operator-chosen identity assigned to a Mooring directory by the Repository manifest. It is never inferred from a directory name or repeated in the Mooring manifest. Reintroducing the same Mooring ID under the same Repository ID resumes the same Mooring and its surviving owned resources; an unrelated replacement requires a new ID.
_Avoid_: Project name, directory name

**Repository manifest**:
The required `moor.yaml` document at the Moor root that defines repository-level desired state by assigning each Mooring ID to an explicit Mooring directory.
_Avoid_: Kustomization, recursive discovery

**Mooring directory**:
The repository directory declared for one Mooring. It contains a conventionally named Compose file and may contain a Mooring manifest.
_Avoid_: Project directory, application directory

**Mooring-local input**:
A Git-managed file or directory used to resolve, build, or run one Mooring. It must resolve recursively within that Mooring's directory so the Mooring remains independently reconcilable.
_Avoid_: Shared repository input, global configuration

**Mooring manifest**:
An optional `mooring.yaml` document declaring lifecycle policy for one Mooring. Its identity and directory come from the Repository manifest.
_Avoid_: Application manifest, Compose file, deployment script

**Deletion policy**:
The action Moor takes when a previously accepted Mooring leaves desired state: `orphan` leaves its resources in place, `down` removes its runtime resources while preserving volumes, and `destroy` additionally removes its non-external volumes.
_Avoid_: Cleanup level, garbage collection

**Managed host**:
The single Linux Docker Engine whose Compose applications one Moor installation reconciles.
_Avoid_: Cluster, fleet

**Ownership metadata**:
Durable Repository ID and Mooring ID, plus associated applied state, recorded on managed Docker resources so responsibility can be distinguished and reconstructed without a controller database.
_Avoid_: Controller state, inventory database

**Mooring state record**:
The versioned, Docker-resident ownership-metadata record that identifies one Mooring's latest successfully applied state and last accepted lifecycle policy across daemon restarts. It is separate from the Mooring's Compose resources and contains no application data.
_Avoid_: Database row, host state file, application volume

**Health snapshot**:
The daemon's transient current assessment of whether Moor requires operator attention, with a bounded list of current Repository- or Mooring-scoped problems. It contains no history and is rebuilt after every daemon restart.
_Avoid_: Condition set, event history, status database

**Suspension**:
A desired-state declaration that prevents Moor from mutating a Mooring while continuing to validate and observe it.
_Avoid_: Disablement, deletion
