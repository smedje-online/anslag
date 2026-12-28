# ANS-02 — MVP Architecture & CLI Contract

## Objective

Document the approved MVP architecture and CLI contract
for Anslag.

Product Owner: Lars Nysom
Decision date: 2026-12-28

The four decision groups below have been approved.
Implementation has not yet been authorised.

## Preparation

Read:

- AGENTS.md
- STATUS.md
- README.md
- docs/project-foundation.md
- Published Smedje Development Guide v0.1.0

Repository:
https://github.com/smedje-online/anslag

Expected baseline:
1a2beddf5ad934cf0351554671ac6099945ceeae

Establish the actual repository state before making changes.
Preserve unrelated work.

## ANS-02.1 — Architecture

Approved decisions:

- Modular monolith.
- Single executable per target platform.
- Go standard library preferred.
- External dependencies require a concrete justification.
- Installed Git CLI for Git operations.
- Existing project tools for build, test and analysis.
- Local filesystem storage.
- No database.
- No background service.
- No network dependency for Anslag core operations.
- No plugin architecture in the MVP.
- No direct AI model integration.

Project-defined commands may have their own external
dependencies.

Document the following logical responsibilities:

- CLI
- Application coordination
- Git operations
- Verification
- Evidence management
- Export
- Reporting

These are logical responsibilities, not a mandatory
Go package structure.

## ANS-02.2 — Project configuration

Approved decisions:

- One version-controlled anslag.yaml at repository root.
- Independently versioned configuration schema.
- Minimal configuration with sensible defaults.
- Separate command and argument definitions.
- Validate configuration before execution.
- Reject unknown configuration fields.
- No global user-defined project configuration in MVP.
- Status must work without anslag.yaml.
- Configuration does not constitute execution authorisation.

Illustrative configuration:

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

The YAML library remains undecided.

## ANS-02.3 — Evidence and reuse

Approved decisions:

- File-based evidence under review/anslag/.
- Separate evidence and export directories.
- Unique verification run identifiers.
- Preserve previous verification results.
- JSON manifests and detailed local logs.
- Automatic reuse of valid evidence.
- Explicit forced re-execution using --force.
- Support committed and uncommitted changes.
- Clearly distinguish executed and reused results.
- Reuse requires an equivalent verified state.
- Uncertain validity prevents automatic reuse.
- Dependency-aware selective invalidation is deferred.

Evidence must capture or reference:

- Repository identity.
- Git revision.
- Working tree state.
- Configuration checksum.
- Executed command and arguments.
- Operating system and architecture.
- Anslag version.
- Execution timestamps and duration.
- Exit code.
- Log files and integrity checksums.

Working tree identity must account for:

- Current revision.
- Modified and staged content.
- Deleted files.
- New non-ignored files.
- Verification configuration.

Relevant environmental and dependency changes must be
considered when determining evidence validity.

Do not claim that matching Git revisions alone establishes
equivalent verification conditions.

Do not invent a complete fingerprint implementation.
Identify unresolved technical details explicitly.

## ANS-02.4 — CLI contract and authorisation

Approved command surface:

    anslag status
    anslag verify
    anslag verify --force
    anslag verify --only <id>
    anslag review --base <ref>
    anslag review --base <ref> --verify
    anslag export --base <ref>
    anslag version

Common options:

    --json
    --verbose
    --help

Command responsibilities:

- status inspects repository state and available evidence.
- verify runs required checks and reuses valid evidence.
- review prepares review material from existing evidence.
- review --verify additionally performs required checks.
- export creates a standalone review package.

Review and export must support committed and uncommitted
changes.

Default output must be compact and human-readable.
Machine-readable JSON output must be versioned.

Detailed logs remain available separately.

Exit codes:

- 0: Successful operation.
- 1: Verification or technical validation failure.
- 2: Invalid invocation, configuration or missing prerequisite.
- 3: Internal Anslag error.

A successful operation never constitutes product acceptance.

### Authorisation

- Read-only repository inspection is permitted.
- Diff generation is permitted.
- Local evidence creation under review/ is permitted.
- Verification command execution requires authorisation.
- Export requires explicit invocation.
- Direct source modification, staging, committing, pushing,
  merging and releasing are outside the MVP.
- Product acceptance is never an automated responsibility.

Use persistent local authorisation for project configuration.

- Store trust decisions outside the repository.
- Bind trust to repository location and configuration checksum.
- Invalidate trust when configuration changes.
- Support explicit revocation.
- Support explicit non-interactive CI authorisation.
- Never silently grant trust.
- Never treat repository-controlled configuration as proof
  of authorisation.

Document that trusted commands may execute changed project
code and that configuration trust is not a sandbox.

The precise trust storage format, revocation command and CI
authorisation mechanism remain open implementation details.

## Deliverables

Create:

- docs/architecture.md
- docs/cli.md
- assignments/ANS-02.md

Preserve this original assignment verbatim in
assignments/ANS-02.md.

Update as necessary:

- README.md
- docs/project-foundation.md
- STATUS.md

Maintain consistent terminology and avoid duplicating
authoritative content across documents.

Retain the distinction between approved decisions,
illustrative examples and unresolved implementation details.

Do not retrospectively alter historical ANS-01 decisions
or acceptance records.

## Acceptance criteria

1. All four approved decision groups are documented.
2. The CLI contract is consistent with the architecture.
3. Evidence reuse and invalidation boundaries are explicit.
4. Authorisation boundaries and limitations are explicit.
5. The original assignment is preserved.
6. Existing project documentation is consistent.
7. No unapproved implementation decisions are introduced.
8. Remaining technical decisions are identifiable.
9. Documentation is proportionate and actionable.

## Constraints

- Documentation only.
- No application implementation.
- No Go module initialisation.
- No dependency installation.
- No CI workflows.
- No additional architecture decisions.
- No Product Owner acceptance recording for ANS-02.
- No commit or push.

## Verification and completion

Verify documentation consistency, relative links,
whitespace, preservation of existing decisions and
compliance with all acceptance criteria.

Report:

- Files created and modified.
- Verification results.
- Outstanding technical decisions.
- Any contradictions or ambiguities discovered.
- Any deviations from this assignment.

Stop and await independent review.
