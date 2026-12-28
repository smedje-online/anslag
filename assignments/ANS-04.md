# ANS-04 — Configuration, Authorisation & Verification

## 1. Assignment

Implement project configuration, persistent local
authorisation and verification execution for Anslag.

Product Owner: Lars Nysom
Scope approved: 2026-12-28
Process level: Standard

Repository:
https://github.com/smedje-online/anslag

Expected baseline:
7845b4657daf666c55569ccb17761ec91bebfd27

## 2. Preparation

Read:

- AGENTS.md
- STATUS.md
- README.md
- CHANGELOG.md
- docs/project-foundation.md
- docs/architecture.md
- docs/cli.md
- Published Smedje Development Guide v0.1.0

Establish the actual repository and working tree state.
Preserve unrelated work.

If the baseline differs, assess whether the difference
affects this assignment before proceeding.

Create and switch to:

feature/ans-04-configuration-verification

Save this complete assignment verbatim as:

assignments/ANS-04.md

Preserve the original assignment throughout implementation
and subsequent remediation.

## 3. Objective

Enable an authorised user or development assistant to
execute project-defined verification commands through
a single Anslag invocation.

Provide compact, reliable results while retaining detailed
command output locally.

Preserve technology-stack independence, the existing
inspection safeguards and the approved MVP architecture.

Maintain compatibility with Linux and Windows.

Retain development version 0.1.0-dev.

## 4. ANS-04.1 — Project configuration

Implement configuration loading from anslag.yaml at
the repository root.

Approved configuration example:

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

      - id: race
        command: go
        args: ["test", "-race", "./..."]
        timeout: 300

### Configuration schema

version:
- Required integer.
- Supported version: 1.

verification:
- Required non-empty list.

Each verification contains:

id:
- Required non-empty string.
- Unique within the configuration.
- Lowercase ASCII letters, digits, hyphens and
  underscores only.

command:
- Required non-empty string.
- Identifies the executable.

args:
- Optional list of strings.
- Default: empty list.

timeout:
- Optional positive integer in seconds.
- Default: 120.
- Reject values that cannot be represented safely by
  the execution implementation.

### Validation

- Validate the complete configuration before executing
  any verification, including when --only is supplied.
- Reject unsupported schema versions.
- Reject unknown fields.
- Reject duplicate YAML mapping keys.
- Reject duplicate verification IDs.
- Reject invalid field types.
- Reject empty or whitespace-only commands.
- Reject malformed or ambiguous configuration documents.
- Provide actionable English diagnostics.
- Return exit code 2 for invalid configuration.

Status must continue to work without anslag.yaml.

When configuration is present, status must expose its
validation and authorisation state without executing
configured commands.

### YAML dependency

Select a suitable maintained YAML library compatible
with the project's Go version and licensing requirements.

Evaluate existing options before selecting one.

Prefer a small, well-supported dependency with adequate
strict-validation capabilities.

Document the selection and justification concisely.

Use the standard library for other functionality wherever
practical.

Do not introduce a general configuration framework.

## 5. ANS-04.2 — Authorisation and trust

Implement persistent local authorisation for project
verification configurations.

### Trust identity

Bind each persistent authorisation to:

- Canonical absolute repository root.
- SHA-256 checksum of the complete configuration file.
- Authorisation timestamp.

Changes to configuration contents, including comments,
invalidate the existing authorisation.

Authorisation applies to the complete configuration.

Ensure that the configuration presented for approval,
the configuration whose checksum is authorised and the
commands actually selected for execution correspond to
the same validated contents.

Do not silently execute changed configuration contents.

### Trust storage

Store trust information outside the repository in the
current user's configuration directory.

Linux:

    $XDG_CONFIG_HOME/anslag/trust.json

Fallback:

    ~/.config/anslag/trust.json

Windows:

    %AppData%\anslag\trust.json

Use appropriate platform facilities for locating the
user configuration directory.

Protect trust records against accidental corruption,
partial writes and unintended modification.

Use appropriate user-local permissions where supported.

A missing, invalid or unreadable trust record must never
silently grant authorisation.

Do not introduce a database or background service.

### Trust commands

Implement:

    anslag trust
    anslag trust --revoke
    anslag trust --list

anslag trust:
- Display the repository and all configured commands,
  arguments and relevant execution limits.
- Request explicit confirmation.
- Default to rejection.
- Persist authorisation only after confirmation.

anslag trust --revoke:
- Remove the current repository's authorisation.
- Do not require the original configuration to remain valid.

anslag trust --list:
- List locally recorded project authorisations.
- Do not execute project commands.

### Verification authorisation

For interactive verification without valid trust:

- Display the repository and configured commands.
- Explain whether authorisation is absent or outdated.
- Request explicit confirmation with a negative default.
- Persist trust following explicit approval.
- Proceed only with authorised configuration contents.

For non-interactive execution:

- Never implicitly approve commands.
- Return exit code 2 when authorisation is required
  and unavailable.
- Never prompt in JSON mode.

Implement:

    anslag verify --trust-once

This explicitly authorises the current configuration
for the current invocation only.

It must not create, renew or modify persistent trust.

Support its combination with --only and --json.

### Authority boundaries

Configuration authorisation is not a sandbox.

Approved commands may execute changed project code.
Document this limitation clearly.

Preserve ANS-03 repository inspection safeguards.

Status, configuration inspection and trust listing must
not execute project-defined verification commands.

Update AGENTS.md to establish that development assistants:

- May use existing valid authorisations.
- May propose configuration changes.
- Require explicit user authority to create or expand
  authorisations.
- Must not independently grant themselves trust through
  interactive approval, --trust-once or direct modification
  of trust records.

These workflow rules complement the CLI mechanisms.

## 6. ANS-04.3 — Verification execution

Implement:

    anslag verify
    anslag verify --only <id>
    anslag verify --verbose
    anslag verify --json
    anslag verify --json --verbose
    anslag verify --trust-once

Support applicable combinations and command-specific help.

Reject invalid option combinations and unknown IDs
with exit code 2.

### Execution semantics

- Execute selected verifications sequentially.
- Preserve configuration order.
- Use the repository root as the working directory.
- Execute the configured executable directly with
  separate arguments.
- Do not introduce implicit shell interpretation.
- Respect the configured timeout for each verification.
- Continue with subsequent verifications after individual
  command failures or timeouts.
- Stop the current verification and remaining execution
  upon user cancellation.
- Ensure timeout and cancellation handling does not leave
  the runner indefinitely blocked by child processes.
- Handle platform differences explicitly.
- Record actual duration and process exit information.

Do not interpret framework-specific test output.

Determine command success from its technical execution
outcome.

Do not infer test counts, test coverage or product quality.

### Result classifications

PASS:
Command completed with exit code zero.

FAIL:
Command completed with a non-zero exit code.

ERROR:
Command could not be executed or completed normally.

TIMEOUT:
Configured execution time was exceeded.

CANCELLED:
Execution was interrupted by the user.

SKIPPED:
A selected verification was not started because execution
was interrupted.

Do not classify verifications excluded through --only
as skipped.

### Exit codes

0:
All selected verifications passed.

1:
At least one verification failed, timed out or was
cancelled, or technical validation failed.

2:
Invalid invocation, invalid configuration, unknown
verification ID, missing authorisation or missing
prerequisite.

3:
Internal Anslag error.

Apply the distinction between missing prerequisites,
individual command errors and internal runner failures
consistently.

Document deterministic aggregate exit-code behaviour,
including mixed failure cases.

Never convert incomplete or unsuccessful verification
into success.

## 7. Logging

Create a unique directory for each verification run:

    review/anslag/evidence/<run-id>/

Store separate stdout and stderr logs per verification:

    build.stdout.log
    build.stderr.log
    test.stdout.log
    test.stderr.log

Requirements:

- Preserve command output for subsequent inspection.
- Do not overwrite previous runs.
- Keep generated artifacts outside version control.
- Prevent output paths from escaping the intended
  evidence directory.
- Handle output-storage failures explicitly.
- Avoid retaining unnecessarily large command output
  entirely in memory.
- Keep log streams separate from machine-readable
  CLI output.

Detailed evidence manifests, checksums of verification
artifacts and evidence reuse belong to ANS-05.

Do not implement them prematurely.

## 8. Reporting

All CLI output must use English.

### Compact human-readable output

Illustrative successful result:

    Verification

      build       PASS       1.24s
      test        PASS       3.87s
      vet         PASS       0.63s

    Passed        3/3
    Duration      5.74s

Illustrative unsuccessful result:

    Verification

      build       PASS       1.24s
      test        FAIL       3.87s
      vet         PASS       0.63s

    Passed        2/3
    Failed        1
    Duration      5.74s

    Failures
      test        exit code 1

Include relevant log locations for failed verifications.

Provide a bounded diagnostic excerpt for each unsuccessful
executed verification where useful.

Maximum excerpt per verification:

- 10 lines.
- 2,000 characters.

Respect both limits.

Avoid reproducing complete logs in compact mode.

### Verbose human-readable output

Provide live command output and execution details while
retaining local logs.

### JSON output

Preserve the existing schema-version-1 envelope.

Compact JSON must provide:

- Command and operation outcome.
- Aggregate verification counts.
- Individual verification IDs and results.
- Durations.
- Relevant exit codes.
- Bounded failure diagnostics.
- Relevant log references.

Verbose JSON may include additional structured execution
details.

Never mix live subprocess output, interactive prompts or
human-readable progress with JSON on stdout.

Do not include unlimited log contents in JSON responses.

### Status integration

Extend status to report configuration and trust state.

Preserve the compact and verbose distinction established
in ANS-03-R1.

Preserve existing repository status functionality and
machine-readable fields where applicable.

Do not introduce misleading evidence availability or
reuse indicators.

## 9. Anslag self-adoption

Add a version-controlled anslag.yaml to the Anslag
repository.

Include the following portable verification commands:

    go build ./...
    go test ./...
    go vet ./...

Include race detection in the default configuration only
if its prerequisites and compatibility are appropriate
across the supported development environments.

Otherwise retain race detection as a separately documented
development verification.

Demonstrate the implemented verification workflow against
Anslag itself using the newly built executable.

For this assignment, the Product Owner authorises
--trust-once solely for the three Anslag verification
commands explicitly listed above.

This authority does not include unrelated commands,
additional project configurations or persistent changes
to the user's actual trust store.

Use isolated temporary user configuration directories
when testing trust creation, invalidation and revocation.

Do not modify Glimt or any other external project.

## 10. Testing

Provide automated unit and integration tests covering
normal operation, relevant edge cases and failure paths.

### Configuration

- Valid minimal configuration.
- Default timeout.
- Individual timeout overrides.
- Missing configuration.
- Malformed YAML.
- Unknown fields.
- Duplicate mapping keys and IDs.
- Unsupported versions.
- Invalid field types and timeout values.
- Invalid verification identifiers.
- Complete validation before execution.

### Authorisation

- Initial untrusted configuration.
- Explicit approval and rejection.
- Persistent authorisation.
- Configuration checksum invalidation.
- Comment-only modifications.
- Repository path separation.
- Revocation.
- Trust listing.
- One-time authorisation without persistence.
- Non-interactive execution without trust.
- JSON-mode authorisation behaviour.
- Invalid trust storage.
- Configuration changes between approval and execution.

### Verification

- Successful commands.
- Non-zero process exit.
- Missing executable.
- Command execution order.
- Repository-root working directory.
- Argument preservation.
- Individual command timeout.
- Continued execution after failure.
- Continued execution after timeout.
- Cancellation and remaining skipped commands.
- --only selection and unknown IDs.
- Mixed execution outcomes.
- Correct aggregate exit codes.

### Logging and reporting

- Separate stdout and stderr logs.
- Unique run directories.
- Preserved previous results.
- Bounded diagnostic excerpts.
- Large command output.
- Compact and verbose text.
- Compact and verbose JSON.
- Valid JSON on unsuccessful operations.
- Output storage errors.

### Regression

Preserve all applicable ANS-03 functionality, including
repository inspection accuracy and execution safeguards.

Use harmless isolated test fixtures.

Do not rely on the developer's personal trust decisions,
external projects or unrelated installed tools.

## 11. Documentation

Update proportionately:

- README.md
- AGENTS.md
- STATUS.md
- CHANGELOG.md
- docs/architecture.md
- docs/cli.md

Document:

- Configuration schema and examples.
- YAML dependency and selection rationale.
- Trust storage and invalidation.
- Interactive and non-interactive authorisation.
- User and AI-assistant responsibilities.
- Execution semantics.
- Timeout and cancellation behaviour.
- Result classification and exit codes.
- Logging layout and limitations.
- JSON output.
- Self-verification instructions.
- Remaining implementation limitations.

A separate configuration document may be introduced
if needed to keep existing documentation concise.

Preserve historical decisions and assignments.

Distinguish implemented verification from future evidence
reuse.

Update STATUS.md to indicate implementation completed
and independent review pending when appropriate.

Do not record Product Owner acceptance.

## 12. Acceptance criteria

AC-01:
Versioned YAML configuration loads and validates according
to the approved schema.

AC-02:
Invalid configuration prevents all verification execution.

AC-03:
Persistent authorisation is tied to repository location
and complete configuration checksum.

AC-04:
Trust creation, listing, invalidation and revocation
operate correctly.

AC-05:
Non-interactive execution requires valid authorisation
and one-time trust does not persist.

AC-06:
Verification commands execute sequentially from the
repository root without implicit shell interpretation.

AC-07:
Verification selection, timeout and cancellation
behave as specified.

AC-08:
Individual failures do not prevent subsequent authorised
verifications unless execution is cancelled.

AC-09:
Technical results and aggregate exit codes accurately
represent execution outcomes.

AC-10:
Separate local logs are retained without overwriting
previous runs.

AC-11:
Human-readable output is compact and unsuccessful
verification diagnostics are bounded.

AC-12:
JSON output is valid, versioned and free of interactive
or subprocess-output contamination.

AC-13:
Status reflects configuration and authorisation state
without executing project verification commands.

AC-14:
Existing ANS-03 functionality and safeguards remain
intact.

AC-15:
The repository contains a working anslag.yaml and the
new executable can verify Anslag itself.

AC-16:
Automated tests cover normal operation, material failure
paths and relevant authorisation boundaries.

AC-17:
Linux and Windows compatibility is preserved to the
extent verifiable in the current environment.

AC-18:
Documentation reflects implemented behaviour, approved
limitations and remaining MVP work.

AC-19:
The original assignment is preserved and no out-of-scope
functionality is introduced.

## 13. Out of scope

Do not implement:

- Automatic evidence reuse.
- Evidence manifests.
- Working tree fingerprints.
- Verification artifact integrity manifests.
- The --force option.
- Review preparation.
- Export.
- Parallel verification.
- Verification dependency graphs.
- Project-defined environment variables.
- Configuration templates.
- Platform-specific configuration sections.
- Global project configuration.
- AI integrations.
- CI workflows or release automation.

## 14. Verification and handoff

Perform applicable checks including:

- Go formatting.
- go build ./...
- go test ./...
- go vet ./...
- Race detection where supported.
- Windows cross-compilation.
- Repository whitespace checks.
- Documentation link verification.
- Executable smoke tests.
- Self-verification using the implemented Anslag CLI.

Use the newly built executable for practical verification
where appropriate.

Avoid unnecessary duplicate verification when the same
valid result already establishes the required outcome.

Store assignment-specific review evidence under:

    review/ANS-04/

Keep actual Anslag-generated verification logs under:

    review/anslag/evidence/

Build the Linux executable at:

    review/ANS-04/bin/anslag

Build the Windows executable at:

    review/ANS-04/bin/anslag.exe

Record exact verification outcomes, relevant tool
versions and limitations in:

    review/ANS-04/verification.md

Keep review artifacts and generated binaries untracked.

Do not create a standalone review archive.

## 15. Execution authority

You are authorised to:

- Create the specified feature branch.
- Create and modify files within scope.
- Select and install the justified YAML dependency.
- Implement and refactor the authorised functionality.
- Execute relevant local build and verification commands.
- Create isolated test repositories and trust stores.
- Use one-time authorisation for the explicitly approved
  Anslag self-verification commands.
- Correct defects discovered during implementation.
- Produce local verification and review evidence.

Proceed autonomously within the approved boundaries.

Do not interrupt implementation for routine technical
choices.

Escalate material product decisions, architecture
conflicts, authorisation concerns or unresolvable blockers.

Do not:

- Modify unrelated repositories.
- Modify the user's persistent trust decisions.
- Expand authorisation beyond the explicit mandate.
- Commit or push.
- Create a pull request.
- Record independent review conclusions.
- Record Product Owner acceptance.
- Begin ANS-05.

## 16. Completion report

Return a concise report containing:

- Implementation summary.
- Selected YAML dependency and rationale.
- Configuration and trust behaviour.
- Verification execution and cancellation behaviour.
- Test and verification results.
- Acceptance criteria assessment.
- Platform verification status.
- Outstanding decisions or deviations.
- Exact local executable path.
- Actual compact output from Anslag verifying itself.
- Actual compact JSON verification output.
- Final branch and working tree state.

Keep detailed diagnostic output available locally.

Stop when ready for independent review.
