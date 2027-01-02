# ANS-06 — Review Preparation

Product Owner: Lars Nysom
Approved: 2026-12-30
Process level: Standard

Expected baseline:
66fbeb969d135b2521d7b072ee68a02ef298b90a

## Preparation

Read AGENTS.md, STATUS.md, relevant architecture,
CLI and evidence documentation, and the published
Smedje Development Guide v0.1.0.

Create branch:

feature/ans-06-review-preparation

Preserve this assignment verbatim as assignments/ANS-06.md.

## Objective

Automate deterministic preparation and validation of
review material for independent reviewers with repository
access.

Minimise repeated work, tool calls and context consumption.

Reuse existing Git inspection, fingerprinting, evidence,
authorisation and reporting capabilities.

## ANS-06.1 — Review material

Implement:

    anslag review --base <ref>
    anslag review --base <ref> --verify

Generate immutable review material under:

    review/anslag/reviews/<review-id>/

Include:

    manifest.json
    manifest.sha256
    summary.md
    changes.json
    complete.diff

Record:

- Independent manifest schema version.
- Unique review ID and creation timestamp.
- Repository identity.
- Full resolved baseline commit SHA.
- Candidate revision and working tree fingerprint.
- Changed files and aggregate change statistics.
- Verification results and evidence references.
- Evidence applicability, completeness and integrity.
- Assignment references where supplied.
- Artifact integrity checksums.

Include committed, staged, unstaged, deleted and new
non-ignored files according to the approved CLI contract.

Compare the explicit baseline directly to the candidate.

Preserve applicable Git inspection safeguards.

Ordinary review must not execute verification commands.

Review with --verify must respect existing execution
authorisation and reuse rules.

Reference existing evidence without duplicating logs.

Preserve historical evidence references independently
of later changes to current.json.

Missing, stale, incomplete or failed verification evidence
must be disclosed according to the existing CLI contract.

Compromised integrity returns exit code 1.

Never represent review preparation as product acceptance.

## ANS-06.2 — Review revisions

Support an optional human-readable assignment identifier:

    anslag review --base main --id ANS-06

Allocate a unique review ID for every delivery.

For named review series, assign sequential revision
numbers starting at R0.

Preserve previous deliveries unchanged.

Pin the resolved baseline SHA at the first delivery.

Subsequent revisions must retain that baseline even if
the original symbolic Git reference moves.

Never silently change an established baseline.

For subsequent deliveries generate:

- complete.diff against the original baseline.
- incremental.diff against the preceding candidate.

Ensure sufficient information is retained for reliable
reconstruction of the preceding candidate.

Prefer lossless baseline-plus-diff reconstruction and
reuse existing Git functionality where appropriate.

Support binary changes and relevant file modes.

Never silently generate an incomplete or misleading diff.

Do not create complete source archives or duplicate
entire repositories.

Coordinate concurrent publication to prevent conflicting
revision allocation and partial review material.

Do not infer authoritative revision order from filesystem
timestamps or random identifier suffixes.

Preserve the architectural lessons from ANS-05-R4.

## ANS-06.3 — CLI and handoff

Implement:

    anslag review --base <ref>
    anslag review --base <ref> --verify
    anslag review --base <ref> --id <id>
    anslag review --validate <id>
    anslag review --show <id>
    anslag review --base <ref> --assignment <path>

Support applicable combinations.

Allow repeated --assignment parameters.

Record repository-relative assignment paths and
checksums in the review manifest.

Validate assignment references and containment.

Named series references resolve to the latest published
revision.

Unique review IDs resolve to the exact delivery.

Reject ambiguous identifiers explicitly.

### Validation

--validate must assess:

- Review material integrity.
- Baseline identity and availability.
- Candidate identity against the current working tree.
- Referenced assignment integrity.
- Referenced verification evidence.
- Relevant source references.

Changed candidates or compromised integrity must produce
explicit diagnostics and exit code 1.

Preserve the approved distinction between incomplete
evidence and compromised integrity.

Do not execute project verification commands during
validation.

### Show

--show displays the recorded review summary without
revalidating the current working tree or running checks.

Clearly identify the output as historical information.

### Reporting

Support --json, --verbose and --help where applicable.

Provide compact English output.

Illustrative example:

    Review          ANS-06
    Revision        R1
    Review ID       <review-id>
    Baseline        66fbeb9
    Candidate       <fingerprint>
    Changes         12 files (+342 -87)
    Since R0        3 files (+42 -18)

    Verification
      build         PASS    executed
      test          PASS    executed
      vet           PASS    executed

    Integrity       valid
    Material        review/anslag/reviews/<review-id>/

Preserve the existing versioned JSON envelope.

Do not include full diffs, logs or assignment contents
in compact output.

Maintain existing exit-code semantics.

## Design constraints

- Prefer simplicity and existing components.
- Keep generated artifacts outside version control.
- Preserve historical review deliveries.
- Validate stored metadata and references before use.
- Avoid introducing unnecessary dependencies.
- Avoid expensive historical directory searches.
- Do not silently relax integrity or authorisation rules.

Escalate material conflicts with approved architecture,
particularly if reliable incremental reconstruction
requires additional persistence decisions.

## Out of scope

- Standalone review exports and ZIP archives.
- Finding administration.
- Automatic finding disposition.
- Reviewer administration.
- Product acceptance.
- Automated risk classification.
- Changes to actual anslag.yaml or persistent trust.
- ANS-07 functionality.

## Acceptance criteria

AC-01: Complete review material can be generated locally.
AC-02: Explicit baseline comparison is accurate.
AC-03: Committed and uncommitted changes are represented.
AC-04: Candidate identity is deterministic and verifiable.
AC-05: Review manifests and artifacts support integrity
       validation.
AC-06: Existing verification evidence is referenced
       without unnecessary duplication.
AC-07: --verify respects authorisation and reuse rules.
AC-08: Missing and unsuccessful evidence is disclosed.
AC-09: Named review series use sequential revisions.
AC-10: Baseline identity remains pinned across revisions.
AC-11: Complete and incremental diffs accurately represent
       their respective changes.
AC-12: Historical deliveries remain unchanged.
AC-13: Validation detects changed candidates.
AC-14: Exact and latest review retrieval work correctly.
AC-15: Assignment references are validated and traceable.
AC-16: Compact and verbose text and JSON are consistent.
AC-17: Invalid or incomplete publication cannot silently
       produce a valid review delivery.
AC-18: Concurrent operations preserve review consistency.
AC-19: Existing inspection and authorisation safeguards
       remain intact.
AC-20: Automated tests cover normal operation, relevant
       failures, corruption and remediation workflows.
AC-21: Documentation reflects implemented behaviour.
AC-22: Linux and Windows compatibility is preserved within
       available verification boundaries.

## Verification

Use the installed authorised anslag verify for routine
project checks.

Use the newly built candidate for ANS-06 functionality.

Demonstrate an isolated end-to-end sequence:

1. Initial implementation and R0 review.
2. Successful candidate validation.
3. Subsequent implementation modification.
4. Detection of candidate mismatch.
5. R1 review preparation.
6. Cumulative and incremental diff verification.
7. Exact historical delivery retrieval.
8. Assignment and artifact integrity validation.
9. Detection of damaged review material.

Run appropriate targeted uncached tests, race checks,
Windows cross-compilation, vet and documentation checks.

Avoid repeating equivalent verification unnecessarily.

Keep diagnostics isolated from Go package discovery.

Build candidate executables under:

    review/ANS-06/bin/

Maintain:

    review/ANS-06/verification.md
    review/ANS-06/progress.md

Record progress at meaningful milestones to support
resumption after quota interruptions.

## Self-application

Use the ANS-06 candidate to prepare its own review
material in the actual Anslag repository.

Use the approved assignment and expected baseline.

Do not enable evidence reuse or modify persistent trust.

Ensure the resulting review material accurately reflects
the final implementation state.

Report the exact review ID and validation command
for the independent reviewer.

## Documentation

Update relevant existing documentation, STATUS.md,
CHANGELOG.md and AGENTS.md proportionately.

Document review workflows, revision semantics,
validation, limitations and assistant handoff.

Preserve all historical decisions and assignments.

## Authority

Implement autonomously within the approved scope.

Do not modify unrelated repositories, delete historical
evidence, replace the installed executable, commit,
push, record acceptance or begin ANS-07.

## Completion report

Return only:

- Implementation summary.
- Acceptance criteria exceptions, if any.
- Verification results and limitations.
- Representative compact review output.
- Exact review ID and validation command.
- Outstanding Product Owner decisions.

Keep detailed evidence local.

Stop when ready for independent review.
