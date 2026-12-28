# ANS-03 — CLI Foundation & Repository Status

## Assignment

Implement the first executable increment of Anslag.

Product Owner: Lars Nysom
Scope approved: 2026-12-28
Process level: Standard

Repository:
https://github.com/smedje-online/anslag

Expected baseline:
871a6092c0646f2afa25706ffcfbc7ec9169c445

## 1. Preparation

Read:

- AGENTS.md
- STATUS.md
- README.md
- docs/project-foundation.md
- docs/architecture.md
- docs/cli.md
- Published Smedje Development Guide v0.1.0

Establish the actual repository and working tree state.

Preserve unrelated work.

If the baseline differs, determine whether the difference
affects this assignment before proceeding.

Create and switch to the branch:

feature/ans-03-cli-foundation

Save this complete assignment verbatim as:

assignments/ANS-03.md

Preserve the assignment throughout implementation and
subsequent remediation.

## 2. Objective

Deliver a working Anslag executable that provides CLI
infrastructure, version information and read-only Git
repository inspection.

The result must be suitable for practical evaluation in
Anslag and other Git repositories, including Glimt.

## 3. Approved technical decisions

- Language: Go.
- Module: github.com/smedje-online/anslag
- Development version: 0.1.0-dev
- JSON schema version: 1
- Target operating systems: Linux and Windows.
- Go standard library only for this iteration.
- Installed Git CLI for repository inspection.
- No external Go dependencies.

Use the installed stable Go toolchain where suitable.
Record the selected Go version and justify any specific
minimum version requirement.

Follow the approved modular monolith architecture.

Choose a proportionate, idiomatic Go package structure.
Logical architecture responsibilities do not require
individual packages.

Avoid speculative abstractions and infrastructure for
future functionality.

## 4. CLI functionality

Implement:

    anslag --help
    anslag version
    anslag version --help
    anslag version --json
    anslag status
    anslag status --help
    anslag status --verbose
    anslag status --json

Support the approved common CLI options wherever applicable.

Provide clear usage information and actionable errors.

Reject unknown commands, unsupported options and invalid
arguments consistently.

Do not advertise unimplemented functionality as available.

Help and version information must work independently of
Git availability and repository location.

## 5. Repository status

Implement read-only repository inspection using the
installed Git CLI.

Support execution from:

- The repository root.
- A repository subdirectory.
- A repository without commits.
- A detached HEAD working tree.

Identify where available:

- Repository name or suitable local identity.
- Repository root.
- Current branch.
- Full HEAD commit SHA.
- Short revision for human-readable output.
- Working tree cleanliness.
- Staged changes.
- Unstaged modifications.
- Deleted files.
- Untracked, non-ignored files.
- Renames and other relevant Git status conditions.
- Presence of anslag.yaml at repository root.

Handle files with both staged and unstaged changes
accurately.

Define and document counting semantics to avoid misleading
totals and ambiguous classifications.

Handle unusual filenames correctly, including spaces,
Unicode and Git-supported special characters.

Do not assume GitHub hosting or require a configured remote.

Do not expose credentials embedded in remote URLs.

Git inspection must not require network access.

Do not parse anslag.yaml or require it to exist.

Evidence management is not implemented in this iteration.
Do not report unavailable evidence functionality as a
successful verification or as confirmed missing evidence.

## 6. Human-readable output

Default output must be compact, predictable and suitable
for AI-assisted workflows.

Illustrative example:

    Repository     smedje-online/anslag
    Branch         main
    Revision       871a609
    Working tree   dirty

    Changes
      Staged       2
      Modified     3
      Deleted      0
      Untracked    1

    Configuration  Not found
    Evidence       Not supported yet

The example illustrates intent rather than mandatory
spacing or field arrangement.

Verbose status output must provide additional useful
information, including:

- Full repository root path.
- Full revision where available.
- Individual changed file paths and their classifications.

Avoid unnecessary output and duplicated information.

## 7. JSON output

Implement versioned, machine-readable JSON output.

Use schema version 1.

Provide a consistent structure across implemented commands.

Include sufficient information for consumers to identify:

- Schema version.
- Command.
- Operation outcome.
- Relevant command-specific data.
- Errors where applicable.

Ensure valid JSON output for successful and unsuccessful
JSON-mode operations where the invocation can be identified
as requesting JSON.

Do not mix human-readable diagnostics with JSON on stdout.

Define and document the implemented JSON structure and
option combination behaviour.

Keep the schema proportionate to the current functionality.

## 8. Exit codes

Follow the approved CLI contract:

- 0: Successful operation.
- 1: Verification or technical validation failure.
- 2: Invalid invocation, configuration or missing prerequisite.
- 3: Internal Anslag error.

A dirty working tree is a valid repository condition and
must not cause an unsuccessful status operation.

A repository without commits and a detached HEAD are valid
repository conditions.

Missing Git and execution outside a Git working tree must
produce actionable errors and exit code 2.

Distinguish inspection failures from clean repository
states.

Never silently convert failed inspection into a successful
empty result.

## 9. Mandatory authorisation and inspection safeguard

Repository inspection must not inadvertently execute
repository-controlled commands outside the approved
authorisation boundary.

This is a mandatory acceptance criterion carried forward
from ANS-02.

Investigate the relevant Git behaviour before selecting
the inspection commands.

Account for Git facilities that may trigger external
execution during inspection, including configured filesystem
monitors, filters and other applicable helpers.

Use direct process execution with explicit arguments.

Do not construct shell command strings.

Avoid unnecessary Git index writes and other repository
side effects.

Do not weaken Git ownership or repository safety checks.

Do not modify repository configuration to achieve isolation.

Document the implemented safeguards, assumptions and
remaining limitations accurately.

Include automated regression tests using harmless local
fixtures to demonstrate that relevant repository-controlled
commands are not executed.

If the mandatory safeguard cannot be satisfied reliably
within the approved architecture, report the specific
limitation for a Product Owner decision.

Do not silently relax the requirement.

## 10. Testing

Implement automated unit and integration tests using the
Go standard library and isolated temporary repositories.

Cover at minimum:

- Help and version.
- Valid and invalid CLI arguments.
- Human-readable output.
- JSON output and schema version.
- Exit codes.
- Clean repository.
- Staged changes.
- Unstaged changes.
- Combined staged and unstaged changes.
- Deleted files.
- Untracked files.
- Ignored files.
- Renames.
- Unusual filenames.
- Detached HEAD.
- Repository without commits.
- Execution from a subdirectory.
- Repository without a remote.
- Missing Git executable.
- Execution outside a repository.
- Presence and absence of anslag.yaml.
- Inspection failures.
- Mandatory repository execution safeguards.

Test observable behaviour rather than implementation
details where practical.

Ensure tests do not depend on the developer's personal Git
configuration, identity, network access or existing projects.

Do not modify Glimt or any other external repository.

## 11. Verification

Run the applicable verification commands:

    gofmt
    go build ./...
    go test ./...
    go vet ./...
    git diff --check

Build a runnable local executable.

Perform practical CLI smoke tests against the Anslag
repository and isolated temporary repositories.

Cross-compile for Windows using the Go toolchain if
supported by the available environment.

Distinguish successful cross-compilation from actual
Windows runtime testing.

Where available, run additional appropriate checks without
introducing external dependencies.

Inspect new and untracked files explicitly, including
whitespace checks not covered by git diff.

Keep generated review material under:

    review/ANS-03/

Keep generated binaries and temporary artifacts outside
version control.

Do not create a standalone review archive unless required
by an actual review access limitation.

## 12. Documentation

Update relevant documentation proportionately.

Include:

- Build instructions.
- Development prerequisites.
- Implemented commands and examples.
- Current implementation limitations.
- JSON output contract.
- Repository status classification semantics.
- Relevant inspection safeguards.
- Verification commands.

Update STATUS.md to reflect implementation progress and
pending independent review.

Clearly distinguish implemented functionality from the
remaining approved MVP scope.

Preserve approved architecture decisions, historical
records and previous assignments.

Do not introduce a separate documentation framework.

## 13. Out of scope

Do not implement:

- YAML parsing or configuration validation.
- Verification command execution.
- Persistent authorisation.
- Evidence generation or reuse.
- Working tree content fingerprinting.
- Review preparation.
- Export functionality.
- Baseline comparison.
- Git staging, committing, pushing or merging as product
  functionality.
- AI integrations.
- CI workflows.
- Release automation.
- Plugin infrastructure.

Do not add placeholder implementations of future commands.

Do not expand scope to address unrelated observations.

## 14. Acceptance criteria

AC-01:
The Go module builds successfully using the approved module
identity and development version.

AC-02:
Help, version and status commands are functional.

AC-03:
Repository status accurately represents supported Git
working tree conditions.

AC-04:
Status works without anslag.yaml and identifies its
presence when available.

AC-05:
Human-readable output is compact and verbose output
provides useful additional detail.

AC-06:
JSON output is valid, versioned and documented.

AC-07:
Exit codes comply with the approved CLI contract.

AC-08:
Repository inspection does not inadvertently execute
repository-controlled commands outside the authorisation
boundary. Relevant safeguards are documented and tested.

AC-09:
Repository inspection does not intentionally modify source
files, Git configuration, staging state or history.

AC-10:
Automated tests cover normal operation, relevant edge cases
and failure conditions.

AC-11:
The implementation remains compatible with Linux and
Windows to the extent verifiable in the current environment.

AC-12:
No external Go dependencies or out-of-scope functionality
are introduced.

AC-13:
Documentation accurately describes the implemented
functionality and limitations.

AC-14:
The original assignment is preserved and historical
decisions remain intact.

## 15. Execution authority

You are authorised to:

- Create the specified feature branch.
- Create and modify files within the assignment scope.
- Initialise the Go module.
- Implement and refactor the authorised functionality.
- Run relevant local builds, tests and verification.
- Create isolated temporary test repositories.
- Correct defects discovered during your own verification.
- Produce local review evidence under review/ANS-03/.

Proceed autonomously within these boundaries.

Do not stop for routine implementation decisions.

Escalate only material ambiguities, architectural conflicts,
unresolvable blockers or required scope changes.

Do not:

- Commit or push.
- Create a pull request.
- Modify unrelated repositories.
- Record independent review conclusions.
- Record Product Owner acceptance.
- Create a release or tag.
- Begin ANS-04.

## 16. Completion report

Return a concise implementation report containing:

- Implementation summary.
- Go version and package structure.
- Files created and modified.
- Verification results and test counts.
- Acceptance criteria assessment.
- Inspection safeguards and limitations.
- Platform verification status.
- Outstanding decisions or deviations.
- Exact local executable path.
- Commands for manual evaluation.
- Final branch and working tree state.

Keep detailed verification evidence available locally.
Avoid reproducing complete build and test logs in the
completion report.

Stop when the implementation is ready for independent
review.
