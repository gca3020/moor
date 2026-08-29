# Moor

Moor is a GitOps application for reconciling Docker Compose workloads on a single Docker host.

## Language

**Operator**:
The self-hoster who configures Moor and owns the Docker host it manages.
_Avoid_: Administrator, platform team

**Desired state**:
The declarative Mooring configuration accepted from the configured Git repository.
_Avoid_: Deployment instructions, release script

**Reconciliation**:
The repeatable comparison and convergence of a Docker host toward the desired state, including correction of observable drift.
_Avoid_: Deployment, synchronization

**Source of truth**:
The configured Git repository and revision from which Moor accepts desired state.
_Avoid_: Control plane database

**Mooring**:
An independently reconciled Docker Compose project explicitly declared by Moor configuration in the source-of-truth repository.
_Avoid_: Application, stack, workload

**Repository manifest**:
The required root YAML document that defines the repository-level desired state by pointing to explicit Mooring manifests.
_Avoid_: Kustomization, recursive discovery

**Mooring manifest**:
A `mooring.yaml` document declaring the identity, Compose location, and lifecycle policy of one Mooring.
_Avoid_: Application manifest, Compose file, deployment script

**Managed host**:
The single Linux Docker Engine whose Compose applications one Moor installation reconciles.
_Avoid_: Cluster, fleet

**Ownership metadata**:
Durable Moor identity recorded on managed Docker resources so responsibility and applied state can be reconstructed without a controller database.
_Avoid_: Controller state, inventory database

**Suspension**:
A desired-state declaration that prevents Moor from mutating a Mooring while continuing to validate and observe it.
_Avoid_: Disablement, deletion
