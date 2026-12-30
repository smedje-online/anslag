# ANS-05 — Evidence & Reuse

## 1. Assignment

Implement deterministic verification evidence management,
integrity validation and automatic reuse for Anslag.

Product Owner: Lars Nysom
Scope approved: 2026-12-28
Process level: Standard

Repository:
https://github.com/smedje-online/anslag

Expected baseline:
5d7af1e1dca9975d08360b69ce0138be0aaa0aef

## 2. Preparation

Read:

- AGENTS.md
- STATUS.md
- README.md
- CHANGELOG.md
- docs/project-foundation.md
- docs/architecture.md
- docs/cli.md
- docs/verification.md
- Published Smedje Development Guide v0.1.0

Establish the actual repository and working tree state.
Preserve unrelated work.

Create and switch to:

feature/ans-05-evidence-reuse

Save this complete assignment verbatim as:

assignments/ANS-05.md

Preserve the assignment throughout implementation and
subsequent remediation.

Use the existing user-local Go installation where
available.

Expected locations:

- ~/.local/go
- ~/.local/bin/go
- ~/.local/bin/gofmt
- ~/.local/bin/anslag

Inspect the installed toolchain before attempting any
additional installation.

## 3. Development workflow

The installed Anslag executable and the existing authorised
project configuration are available for routine verification.

Use:

    anslag status
    anslag verify

Prefer the existing authorised verification workflow
where applicable.

Inspect detailed logs only when necessary.

Avoid repeating equivalent verification activities
without a concrete reason.

Distinguish the installed executable from the newly
built ANS-05 candidate.

Additional targeted verification remains appropriate
for regression testing, race detection, platform checks
and candidate-specific behaviour.

Update AGENTS.md to establish this workflow for future
development.

Preserve manual verification as a fallback when Anslag
is unavailable or unsuitable for a particular check.

Do not modify the installed executable.

## 4. Objective

Enable Anslag to determine whether previously executed
verification results remain applicable to the current
project state.

Automatically reuse qualifying successful results.

Maintain reliable evidence, traceability, compact output
and existing execution authorisation boundaries.

Preserve technology-stack independence.

Retain development version 0.1.0-dev.

## 5. ANS-05.1 — Evidence model

Extend the existing evidence layout:

    review/anslag/evidence/<run-id>/
        manifest.json
        manifest.sha256
        <check-id>.stdout.log
        <check-id>.stderr.log

Use one independently versioned JSON manifest per
verification run.

Introduce evidence schema version 1.

Record the following information where applicable:

- Manifest schema version.
- Unique run identifier.
- Anslag version.
- Repository identity.
- Branch and full Git revision.
- Working tree identity.
- Configuration checksum.
- Environment identity.
- Execution start and completion timestamps.
- Total duration.
- Selected verification identifiers.
- Individual outcomes.
- Command and argument identity.
- Executable identity.
- Individual execution duration.
- Process exit information.
- Log references, sizes and checksums.
- Evidence completeness.
- Reuse eligibility and source references.
- Relevant warnings.

Reuse eligibility applies individually to each
verification.

Create a manifest even when all selected verifications
are reused.

Preserve previous evidence.

Never overwrite an existing run.

### Reused results

A reused result must reference the original actual
execution directly.

Do not create chains of reuse references.

Do not duplicate existing log files.

Ensure original log references remain resolvable.

A missing or invalid source execution must prevent reuse.

Automatic evidence retention and cleanup are deferred.

## 6. ANS-05.2 — Working tree identity

Implement a deterministic Git-based working tree
fingerprint.

Reuse the existing reliable Git inspection capabilities.

For clean working trees, use repository identity and
the full Git revision as the basis.

Avoid independently reading every tracked file in a
clean repository.

For modified working trees, additionally account for:

- Modified tracked file contents.
- New non-ignored files.
- Deleted files.
- Renames, including original and destination identity.
- Staged content and paths.
- Simultaneous staged and unstaged modifications.
- Relevant Git file modes.
- Symbolic link targets.

Use SHA-256 for content identity.

Ensure deterministic ordering and unambiguous encoding
of fingerprint components.

Do not rely solely on modification times or file sizes.

Respect Git ignore rules for untracked files unless an
ignored file is explicitly declared as an additional
verification input.

Do not recursively fingerprint ignored build outputs,
dependency directories or evidence storage by default.

Preserve all applicable ANS-03 inspection safeguards.

### Execution consistency

Capture relevant project state before and after the
verification run.

If the working tree identity changes:

- Preserve actual execution results.
- Report the change explicitly.
- Prevent automatic reuse of results produced under
  uncertain conditions.
- Do not silently associate reused results with a
  different final project state.

Document that before-and-after inspection does not
constitute an atomic filesystem snapshot.

### Unavailable identity

If reliable working tree identity cannot be established:

- Never reuse evidence.
- Permit otherwise authorised execution where safe
  and supported by existing prerequisites.
- Mark resulting evidence as non-reusable.
- Explain the limitation.

Do not weaken the existing status inspection contract.

## 7. ANS-05.3 — Environment and dependency inputs

Automatically identify:

- Operating system.
- Processor architecture.
- Anslag version.
- Actual resolved executable path for each verification.
- SHA-256 checksum of the executable.

Ensure that executable identification corresponds to
the executable selected for execution.

Account for inability to resolve or reliably identify
an executable without granting reuse.

### Configuration extension

Extend the existing anslag.yaml configuration with
optional project-level inputs and per-check reuse.

Example:

    version: 1

    inputs:
      files:
        - .env.test
      environment:
        - GOFLAGS
        - GOOS
        - GOARCH
        - GOTOOLCHAIN
        - CGO_ENABLED

    verification:
      - id: build
        command: go
        args: ["build", "./..."]
        reuse: true

      - id: test
        command: go
        args: ["test", "./..."]
        reuse: false

Approved semantics:

- inputs is optional.
- inputs.files contains explicitly declared project files.
- inputs.environment contains environment variable names.
- reuse is an optional strict boolean.
- reuse defaults to false.
- Existing configurations remain valid without changes.
- Existing strict configuration validation remains intact.

Declared files may include ignored files.

Validate file references and ensure appropriate repository
containment, including symbolic link handling.

An inaccessible or otherwise unreliable declared input
must prevent reuse.

Document the actual input resolution rules.

Do not introduce globbing, recursive directory inputs,
templates or per-verification input declarations.

### Environment confidentiality

Never store raw environment variable values in manifests,
diagnostics or CLI output as part of fingerprinting.

Only explicitly declared environment variables participate
in environment-value fingerprinting.

Distinguish absent variables from empty values.

Use a locally protected fingerprint mechanism appropriate
for potentially sensitive values.

Do not expose sensitive low-entropy values through
unprotected individual value digests.

Keep local protection material outside the repository
and evidence packages.

If protection material is unavailable or changes, prevent
reuse of evidence that cannot be validated.

Preserve project-defined command logging behaviour while
documenting that those commands may themselves emit
sensitive information.

### Responsibility boundary

Projects explicitly opt individual verifications into
automatic reuse.

Document that Anslag cannot independently discover all
external dependency, service, toolchain or environmental
inputs.

The project is responsible for identifying relevant
additional inputs and deciding whether reuse is appropriate.

Do not implement:

- Automatic programming-language detection.
- Lockfile interpretation.
- Recursive dependency-directory fingerprinting.
- Automatic execution of version commands.
- External service inspection.

## 8. ANS-05.4 — Validity and reuse

A previous verification result qualifies for automatic
reuse only when all applicable conditions are satisfied:

- reuse is explicitly true.
- The previous actual result is PASS.
- Repository identity matches.
- Full Git revision matches.
- Working tree fingerprint matches.
- Configuration checksum matches.
- Verification identifier matches.
- Command and arguments match.
- Executable path and checksum match.
- Environment identity matches.
- Declared project inputs match.
- Anslag version matches.
- Evidence integrity is verified.
- Evidence completeness is confirmed.
- Execution authorisation remains valid.

Any uncertainty prevents reuse.

Do not reuse unsuccessful results.

Retain failed, errored, cancelled and timed-out results
as historical evidence.

### Authoritative previous result

The latest actual execution for an equivalent state
is authoritative.

Example:

    Run 1: State A, PASS
    Run 2: State B, PASS
    Run 3: State A, FAIL
    Run 4: State A

Run 4 must execute again.

It must not reuse Run 1.

A reused result does not constitute a new actual
execution.

Select previous evidence deterministically.

Do not silently fall back to older successful evidence
when a newer applicable execution is unsuccessful or
cannot be established reliably.

Prevent ambiguous or incomplete history from producing
unjustified successful reuse.

### Expiration

Do not introduce time-based evidence expiration.

### Forced execution

Implement:

    anslag verify --force
    anslag verify --only <id> --force

Force bypasses Anslag's own reuse mechanism.

It does not disable caching performed by underlying
project tools.

Preserve all existing authorisation requirements.

### Evidence lookup

Use existing manifests directly for evidence discovery.

Do not introduce a database, persistent lookup index
or background service.

Keep lookup logic proportionate.

Avoid reading complete log contents or hashing unrelated
historical artifacts unnecessarily.

## 9. ANS-05.5 — Evidence integrity and completeness

Distinguish:

- Integrity.
- Completeness.
- Current applicability.

A failed verification may still have complete and
intact historical evidence.

### Integrity

Record SHA-256 checksums and file sizes for individual
log files.

Write a separate manifest.sha256 for manifest integrity.

Validate the manifest and relevant referenced artifacts
before reuse.

Validate references and prevent evidence paths from
escaping the intended evidence storage.

Treat existing evidence as untrusted input.

Document the integrity boundary accurately.

Checksums detect inconsistent or damaged evidence.
They do not establish authenticity against an actor
able to replace both data and checksums.

Digital signing is outside scope.

### Completeness

Record completeness per verification.

Incomplete evidence conditions include:

- Interrupted authoritative output capture.
- Output drain deadline exceeded.
- Log write or close failures.
- Missing expected logs.
- Missing required execution metadata.

Presentation failures alone do not make evidence
incomplete when authoritative logs remain complete.

Use stable machine-readable warning identifiers.

### Deferred ANS-04 finding F-06

Resolve the outstanding diagnostic defect.

When abnormal process termination coincides with
incomplete output draining:

- Preserve the original termination diagnostic.
- Report the incomplete-drain warning.
- Avoid duplicate warnings.
- Record evidence_complete as false.
- Preserve the actual unsuccessful outcome.

Add a meaningful regression test demonstrating the
original omission and corrected behaviour.

### Manifest publication

Finalise evidence only after execution and authoritative
output handling have completed.

Use atomic publication semantics so readers cannot
mistake partially written evidence for completed evidence.

A run without a completed manifest and corresponding
checksum must never qualify for reuse.

Preserve interrupted artifacts for diagnosis.

### Damaged or unavailable evidence

For verify:

- Missing evidence triggers execution.
- Stale evidence triggers execution.
- Incomplete evidence triggers execution.
- Missing referenced evidence triggers execution with
  an explicit warning.
- Integrity mismatch triggers execution with an explicit
  warning.

All execution remains subject to authorisation.

Preserve damaged historical evidence.

Do not silently overwrite or repair it.

Document the approved future review/export distinction:

- Missing, stale or incomplete evidence is disclosed.
- Compromised integrity is a technical validation failure.

Do not implement review or export in this iteration.

## 10. ANS-05.6 — CLI and reporting

Extend existing status and verify commands.

Do not introduce a separate evidence command.

### Status

Provide a compact evidence summary.

Illustrative example:

    Repository     anslag
    Branch         main
    Revision       5d7af1e
    Working tree   clean
    Configuration  valid
    Authorisation  authorised
    Evidence       3/3 reusable

Verbose status must explain individual reuse decisions.

Supported evidence classifications:

- REUSABLE
- MISSING
- STALE
- FAILED
- INCOMPLETE
- INVALID
- DISABLED
- UNKNOWN

Provide predictable classifications and document their
precedence when multiple conditions apply.

Status must not execute verification commands, modify
trust or create verification runs.

Preserve existing status functionality in repositories
without configuration.

### Verify

Support:

    anslag verify
    anslag verify --force
    anslag verify --only <id>
    anslag verify --only <id> --force

Preserve applicable existing options.

Illustrative compact output:

    Verification

      build    PASS    reused
      test     PASS    executed    2.31s
      vet      PASS    reused

    Passed     3/3
    Executed   1
    Reused     2
    Duration   2.38s

Verbose reporting must explain why execution was
required or which original run supplied reused evidence.

Clearly distinguish:

- Actual execution.
- Reuse.
- Skipped or cancelled checks.
- Invalid or incomplete evidence.

Preserve existing failure diagnostics and exit-code
semantics.

### JSON

Retain CLI JSON schema version 1 during unreleased
development.

Extend results with applicable fields including:

- execution
- source_run_id
- evidence_complete
- Machine-readable warnings.
- Executed and reused aggregate counts.
- Reused runtime.

Illustrative reused result:

    {
      "id": "build",
      "outcome": "PASS",
      "execution": "reused",
      "source_run_id": "original-run-id",
      "evidence_complete": true
    }

Preserve meaningful access to original log references.

Avoid repeated path prefixes and unnecessary verbose
metadata in compact output.

Maintain existing JSON error handling.

### Reused runtime

Calculate the sum of original actual execution durations
for reused results.

Report this separately from actual current run duration.

Use the human-readable label:

    Reused runtime

Do not describe it as measured time saved.

Underlying toolchain caching prevents reliable inference
of hypothetical fresh execution duration.

## 11. Project self-adoption

The repository's existing anslag.yaml is currently
authorised by the Product Owner.

Preserve that configuration and its existing
authorisation during implementation.

Use isolated temporary project configurations and trust
stores to verify the new reuse functionality.

Do not independently enable reuse in the repository's
actual authorised configuration.

Propose a suitable updated anslag.yaml for Product Owner
consideration in the completion report.

Explain relevant environmental and dependency assumptions
for each proposed reusable verification.

Do not grant yourself additional authorisation.

## 12. Architecture and implementation principles

Preserve the approved modular monolith architecture.

Prefer existing components and the Go standard library.

Keep execution, evidence recording, validity evaluation
and reporting responsibilities distinguishable.

Avoid premature frameworks, databases and generic
caching infrastructure.

Do not weaken existing:

- Repository inspection safeguards.
- Configuration validation.
- Authorisation boundaries.
- Process supervision.
- Cancellation handling.
- Log containment.
- Compact reporting.

Escalate material conflicts with approved decisions
instead of silently changing product semantics.

## 13. Testing

Implement meaningful automated unit and integration
coverage for the approved behaviour.

At minimum cover:

### Evidence persistence

- Successful manifest creation.
- Unsuccessful verification history.
- Unique immutable run directories.
- Entirely reused runs.
- Mixed executed and reused runs.
- Direct original execution references.
- Missing source evidence.
- Interrupted or incomplete publication.

### Fingerprinting

- Clean repositories.
- Modified tracked files.
- Staged modifications.
- Simultaneous staged and unstaged changes.
- Deleted and renamed files.
- New non-ignored files.
- Relevant file modes and symbolic links.
- Stable identity despite timestamp-only changes.
- Changes during verification.
- Unavailable reliable repository inspection.

### Environment and configuration

- Existing configurations without reuse.
- Explicit reuse enablement and disablement.
- Changed configuration.
- Changed executable.
- Declared file changes.
- Declared ignored files.
- Changed environment variables.
- Empty versus absent environment variables.
- Confidentiality of protected input fingerprints.
- Missing protection material.

### Reuse and invalidation

- Successful reuse without command execution.
- Individual verification reuse.
- Newer failed execution blocking older successful reuse.
- Equivalent historical states.
- Forced execution.
- --only combinations.
- Missing authorisation.
- Automatic execution when reuse is unavailable.
- Underlying command cache independence.

### Integrity and completeness

- Modified manifest.
- Modified log contents.
- Missing logs.
- Incorrect file sizes.
- Invalid evidence references.
- Incomplete output draining.
- ANS-04 F-06 regression.
- Preservation of damaged historical evidence.

### Reporting

- All evidence classifications.
- Compact and verbose text.
- Compact and verbose JSON.
- Correct aggregate counts.
- Accurate reused runtime calculations.
- No verification execution during status inspection.

Use deterministic isolated fixtures wherever possible.

Demonstrate actual reuse through observable execution
markers or equivalent evidence.

A short execution duration alone does not establish
that reuse occurred.

## 14. Documentation

Update proportionately:

- AGENTS.md
- README.md
- STATUS.md
- CHANGELOG.md
- docs/architecture.md
- docs/cli.md
- docs/verification.md

Create docs/evidence.md if appropriate.

Document:

- Evidence schema and lifecycle.
- Fingerprint assumptions and limitations.
- Project input responsibilities.
- Reuse eligibility and invalidation.
- Integrity and completeness.
- Configuration examples.
- Forced execution semantics.
- CLI reporting and reused runtime.
- Resolution of ANS-04 F-06.
- Remaining limitations.

Preserve approved historical decisions and assignments.

Distinguish implemented functionality from remaining
MVP work.

Do not record Product Owner acceptance.

## 15. Acceptance criteria

AC-01:
Every completed verification run produces a versioned
manifest with the required metadata.

AC-02:
Individual successful results can be reused without
duplicating logs or creating reference chains.

AC-03:
Working tree identity accounts for all approved Git
change categories.

AC-04:
Unreliable or changing project state cannot silently
produce reusable evidence.

AC-05:
Executable, configuration and approved environmental
inputs participate in validity evaluation.

AC-06:
Sensitive environment values are protected during
fingerprinting and reporting.

AC-07:
Reuse requires explicit per-verification opt-in.

AC-08:
All approved validity criteria are enforced.

AC-09:
Newer unsuccessful executions prevent inappropriate
reuse of older successful results.

AC-10:
--force and --only behave consistently with the
approved execution contract.

AC-11:
Evidence integrity and completeness are independently
represented and validated.

AC-12:
Interrupted, damaged or incomplete evidence cannot
produce automatic reuse.

AC-13:
ANS-04 F-06 is resolved with regression coverage.

AC-14:
Status reports accurate evidence availability without
executing verification commands.

AC-15:
Human-readable and JSON output distinguish executed,
reused and unsuccessful results.

AC-16:
Reused runtime is calculated from original execution
durations and presented accurately.

AC-17:
Existing configuration, trust, inspection and execution
safeguards remain intact.

AC-18:
The installed Anslag verification workflow is integrated
into project development guidance.

AC-19:
Existing configurations remain compatible and default
to no automatic reuse.

AC-20:
Automated tests cover normal operation, invalidation,
integrity failures and material edge cases.

AC-21:
Linux and Windows compatibility is preserved within
the available verification environment.

AC-22:
Documentation accurately describes approved behaviour,
limitations and remaining MVP work.

AC-23:
No premature review, export or out-of-scope
functionality is introduced.

## 16. Verification and handoff

Perform applicable checks including:

- Formatting.
- Installed Anslag self-verification where available.
- Targeted uncached regression tests.
- Race detection where supported.
- Windows cross-compilation and vet.
- Executable smoke tests.
- Documentation links and whitespace.

Build candidate executables:

    review/ANS-05/bin/anslag
    review/ANS-05/bin/anslag.exe

Use the candidate executable for evidence and reuse
behaviour verification.

Demonstrate at least one complete sequence in an isolated
authorised test repository:

1. Initial execution.
2. Successful automatic reuse.
3. Input modification and invalidation.
4. Fresh execution.
5. Forced execution.
6. Integrity failure and recovery.

Record actual execution durations, reuse decisions
and compact output for representative scenarios.

Compare fresh execution and reuse overhead using a
small representative workload.

Do not claim general performance improvements from
a single measurement.

Store review evidence under:

    review/ANS-05/

Maintain:

    review/ANS-05/verification.md

Keep generated artifacts outside version control.

Reuse unaffected verification evidence when applicable.

## 17. Resumability

This assignment may span multiple AI quota windows.

Maintain a concise local progress record at:

    review/ANS-05/progress.md

Update it at meaningful implementation milestones.

Record:

- Completed work.
- Remaining activities.
- Relevant implementation decisions.
- Verification already performed.
- Outstanding issues.
- Next recommended activity.

If interrupted and resumed, inspect actual repository
state and existing evidence before continuing.

Avoid repeating completed activities unnecessarily.

Do not require confirmation between routine milestones.

## 18. Execution authority

You are authorised to:

- Create the specified feature branch.
- Implement the approved functionality.
- Modify relevant source, tests and documentation.
- Use the existing authorised Anslag configuration.
- Perform relevant local verification.
- Create isolated test repositories, configurations
  and trust stores.
- Exercise trust and reuse behaviour within isolated
  test fixtures.
- Correct implementation defects discovered during
  verification.

Proceed autonomously within the approved scope.

Do not:

- Modify unrelated repositories.
- Replace the installed Anslag executable.
- Modify actual persistent user trust.
- Expand authorisation independently.
- Modify the actual project verification configuration.
- Introduce automatic evidence cleanup.
- Implement review or export.
- Commit or push.
- Create a pull request.
- Record Product Owner acceptance.
- Begin ANS-06.

Escalate material unresolved product decisions,
architectural conflicts or genuine blockers.

## 19. Completion report

Return a concise report containing:

- Implementation summary.
- Evidence schema and fingerprint approach.
- Actual reuse and invalidation demonstrations.
- Resolution of ANS-04 F-06.
- Verification results and test counts.
- Acceptance criteria assessment.
- Representative performance measurements.
- Compact JSON example of a reused verification.
- Proposed self-adoption configuration.
- Outstanding limitations or deviations.
- Confirmation that the installed executable and
  persistent user trust remain unchanged.
- Readiness for independent review.

Keep detailed diagnostic evidence local.

Stop when ready for independent review.