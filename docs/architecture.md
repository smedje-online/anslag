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

ANS-04 implements the per-run directory and per-command stream logs only.
Manifest generation, working-tree identity and reuse below describe future
work. The verification runner takes an already authorised command selection;
the CLI handles approval and uses the same validated snapshot for execution.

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
Dependency-aware selective invalidation is deferred.

## Open implementation details

- Configuration schema extensions beyond the ANS-04 implementation.
- How repository and working tree identity are represented and compared,
  including how staged and unstaged content is captured.
- Which environmental and dependency inputs must be tracked, how equivalence
  and evidence integrity are established, and how to handle changes during a
  run when determining validity.
- Exact evidence and export directory names, run identifier format, checksum
  choices, JSON manifest schema and log format.
