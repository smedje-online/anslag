# MVP architecture

Lars Nysom approved these architecture, configuration and evidence decisions
on 2026-12-28. The [CLI contract](cli.md) defines command behaviour, output
and authorisation. [ANS-02](../assignments/ANS-02.md) records the assignment.

## Application structure

Anslag is a modular monolith, distributed as a single executable per target
platform. Prefer the Go standard library; external dependencies require a
concrete justification. Anslag uses an installed Git CLI for Git operations
and existing project tools for build, test and analysis. Storage is on the
local filesystem. The MVP has no database, background service, network
dependency for core operations, plugin architecture or direct AI model
integration. Project-defined commands may have their own external
dependencies.

| Responsibility | Role |
| --- | --- |
| CLI | Parse invocations and options and present command results and exit codes. |
| Application coordination | Coordinate the operations needed for each command and enforce its authorisation boundary. |
| Git operations | Inspect repository state and generate diffs through the Git CLI. |
| Verification | Determine required checks, reuse valid evidence and run authorised checks when execution is needed. |
| Evidence management | Store and retrieve run manifests and logs, and assess their validity for the current verification state. |
| Export | Assemble a standalone review package when explicitly requested. |
| Reporting | Summarise repository state and verification results for human-readable and versioned JSON output. |

These are logical responsibilities, not a required Go package structure.

## Project configuration

A project has one version-controlled `anslag.yaml` at the repository root.
The configuration schema is versioned independently of Anslag. Keep
configuration minimal with sensible defaults, define each command separately
from its arguments, reject unknown fields and validate configuration before
execution. There is no global user-defined project configuration in the MVP.
`anslag status` must work in the absence of `anslag.yaml`. Configuration
defines what to run; execution requires
[authorisation](cli.md#authorisation).

ANS-04 implements schema 1 with the YAML organisation's `go.yaml.in/yaml/v4`.
The loader uses the library's syntax tree for explicit schema validation and
keeps an in-memory snapshot of the validated commands and the checksum of
their exact source bytes. See the [verification guide](verification.md) for
the dependency rationale and supported schema.

Illustrative configuration:

```yaml
version: 1

verification:
  - id: build
    command: go
    args: ["build", "./..."]

  - id: test
    command: go
    args: ["test", "./..."]

  - id: vet
    command: go
    args: ["vet", "./..."]
```

## Evidence and reuse

Store evidence as files under `review/anslag/`, with separate directories for
evidence and exports. Assign each verification run a unique identifier and
preserve previous results. Use JSON manifests and detailed local logs.

ANS-05 implements versioned manifests, working-tree and input identity, and
automatic reuse. The CLI handles authority. The runner receives an authorised
selection and uses the same validated command snapshot for execution. The
evidence reader evaluates original executions independently of presentation.
See the [evidence guide](evidence.md) for storage, validity and limitations.

Evidence must capture or reference:

- Repository identity, current Git revision and working tree state.
- Configuration checksum and the executed command and arguments.
- Operating system, architecture and Anslag version.
- Execution timestamps, duration and exit code.
- Log files and their integrity checksums.

Working tree identity must account for the current revision, modified and
staged content, deleted files, new non-ignored files and the verification
configuration. This supports verification of committed and uncommitted changes.

Reuse only successful verification results automatically, and only when the
evidence is valid for an equivalent verified state. Matching Git revisions
alone do not establish equivalence.
Assess the working tree and verification configuration, consider relevant
environmental and dependency changes, and check the integrity of the evidence.
A non-equivalent state or uncertainty about validity prevents automatic reuse.
Retain failed, errored, timed-out and cancelled results as historical evidence.
These results never satisfy automatic reuse; run the check again when it is
required and no successful, valid result can be reused.
`anslag verify --force` explicitly bypasses reuse and requires authorised
execution. Keep executed and reused results clearly distinguishable.
Explicit inputs apply project-wide; dependency-aware selective invalidation
is deferred.

### Current reference decision

On 2026-12-29, Lars Nysom approved [ANS-05-R4](../assignments/ANS-05-R4.md).
The historical equivalent-state search, its chronological reconstruction
and its recovery procedure are superseded. Those mechanisms let damaged
history affect candidate ordering even when a newer actual result had
already occurred. Historical manifests and logs now serve traceability;
automatic reuse considers only the latest authoritative actual execution
for each check, named by `review/anslag/current.json`.

This supersedes the earlier prohibition on a persistent reference index.
The map is a single replacement file, with no database or history scan.
Clearing a reference before launch and publishing its replacement only
after evidence publication prevents a failed or interrupted run
from exposing an obsolete success. See [current execution references](evidence.md#current-execution-references)
for locking, upgrade and validity rules.

### Working tree identity decision

The original [ANS-05.2](../assignments/ANS-05.md#6-ans-052--working-tree-identity)
used Git's clean/changed classification to decide which tracked files to
hash. ANS-05-REV F-01 demonstrated a same-size tracked rewrite with its
original modification time restored: the fingerprint stayed the same,
Anslag reused an obsolete PASS, and forced execution failed.

On 2026-12-29, after the [R1A investigation](../assignments/ANS-05-R1A.md),
Lars Nysom approved Model B with Model C as the fallback in
[ANS-05-R1B](../assignments/ANS-05-R1B.md). Git still provides protected
repository, revision, path and index discovery; Anslag hashes actual
working-tree bytes even where Git reports no change. Unreliable identity
prevents reuse while otherwise authorised execution remains possible.
Evidence from the superseded fingerprint algorithm cannot qualify.

R1A measured median complete fingerprint times of **5.52 ms versus 7.11 ms**
for Anslag and **5.37 ms versus 8.36 ms** for Glimt: adds of **1.59 ms** and
**2.99 ms** per scan, respectively. Nine warm repetitions per method on
Linux amd64, local ext4/NVMe. Additional cost was approximately **24 ms**
for 4,096 small tracked files and **29 ms** for a clean tracked 64 MiB file.
Stricter Git stat settings still missed the same-second rewrite. These
measurements do not characterise cold storage, network filesystems or
untested platforms, and verification may require two scans.

## Open implementation details

- Baseline comparison, review and export formats and layout.
