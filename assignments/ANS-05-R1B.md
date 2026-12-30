# ANS-05-R1B — Independent Review Remediation

## 1. Objective

Resolve all eight findings from ANS-05-REV according
to the approved Product Owner dispositions.

Product Owner: Lars Nysom
Decision date: 2026-12-29

Independent review recommendation: Changes requested.

Remain on feature/ans-05-evidence-reuse.

Read:

- AGENTS.md
- assignments/ANS-05.md
- docs/architecture.md
- docs/evidence.md
- Relevant CLI and verification documentation.
- review/ANS-05/verification.md
- review/ANS-05/progress.md
- review/_ANS-05-R1A/evaluation.md
- Available independent review diagnostics under
  review/_ANS-05-REV-dNUGnTKw/

Save this complete assignment verbatim as:

assignments/ANS-05-R1B.md

Preserve the original ANS-05 assignment unchanged.

This assignment supersedes the original ANS-05.2
fingerprinting decision where explicitly stated.

## 2. F-01 — Working tree identity

Severity: Critical.
Disposition: Accepted. Architecture revision approved.

The Product Owner has approved Model B with Model C
as the conservative fallback.

The previous Git-based fingerprint failed to detect a
modified tracked file when its size and modification
timestamp remained unchanged.

Independent verification demonstrated an obsolete
reused PASS where forced execution returned FAIL.

### Approved architecture

Retain protected Git inspection for:

- Repository identification.
- Revision identification.
- Relevant path discovery.
- Index and staging information.
- Applicable Git file modes.

Calculate working tree identity from the actual contents
of relevant working tree files, including files that Git
reports as unchanged.

Include:

- Tracked working tree content.
- Non-ignored untracked content.
- Staged content identity.
- Simultaneous staged and unstaged modifications.
- Deleted files.
- Renames.
- Relevant file modes.
- Symbolic link targets.

Maintain deterministic ordering and unambiguous encoding.

Timestamp-only changes must not invalidate otherwise
identical content.

Preserve the existing rules for explicitly declared
ignored inputs.

Avoid recursively including ignored dependencies,
generated artifacts and evidence storage.

If reliable identity cannot be established, decline
automatic reuse.

Preserve otherwise authorised execution where safe.

Do not weaken existing Git inspection safeguards.

Ensure that evidence produced using the superseded
fingerprint algorithm cannot qualify for reuse under
the revised algorithm.

### Decision history

Document the superseded decision, its demonstrated
correctness limitation and the empirical justification
for the replacement.

Preserve the following R1A measurements:

- Anslag: 5.52 ms versus 7.11 ms.
- Glimt: 5.37 ms versus 8.36 ms.
- Additional cost: 1.59 ms and 2.99 ms per scan.
- Nine warm repetitions per method.
- Approximately 24 ms additional cost for 4,096
  small tracked files.
- Approximately 29 ms additional cost for a
  64 MiB tracked file.

Record the measurement limitations.

Do not generalise these measurements to cold storage,
network filesystems or untested platforms.

### Regression requirements

Cover both original same-size content-change scenarios
from the independent review.

Include timestamp-only changes, clean repositories,
modified repositories and simultaneous index and working
tree changes.

Demonstrate actual invalidation through execution markers
or equivalent observable behaviour.

## 3. F-02 — Missing source evidence and fallback

Severity: Critical.
Disposition: Accepted.

A recorded missing or invalid execution source must
not subsequently allow silent fallback to an older
successful execution.

Distinguish between:

- An inapplicable reuse attempt.
- A failed source-integrity or source-availability check.

When applicable source evidence is known to be missing
or invalid, block fallback until superseded by a reliable
actual execution.

Preserve historical records.

Add regression coverage reproducing the original sequence:

1. Two successful actual executions.
2. Loss of the latest execution source during a mixed run.
3. Recording of the resulting evidence error.
4. A subsequent status and verification request.

Confirm that the older PASS is not reused.

## 4. F-03 — Ambiguous historical ordering

Severity: Critical.
Disposition: Accepted.

Deterministic sorting alone does not establish
chronological authority.

Do not use random run-ID suffixes to determine which
actual execution is authoritative.

Detect inconsistent or ambiguous historical ordering,
including:

- Unrecognised or malformed run-directory identities.
- Directory and manifest identity disagreement.
- Equal execution timestamps.
- Incomplete competing runs.
- Conflicting applicable execution records.

If authoritative ordering cannot be established reliably,
decline automatic reuse.

Preserve the approved rule that the latest applicable
actual execution is authoritative.

Do not introduce a database, persistent lookup index
or central sequence counter.

Avoid permanently disabling reuse because of unrelated
historical artifacts.

Document the limits of detecting complete historical
deletion.

Add meaningful regression coverage for the independent
review reproductions.

## 5. F-04 — Semantic manifest validation

Severity: Major.
Disposition: Accepted.

Extend manifest validation beyond structural correctness
and checksum verification.

Validate consistency between:

- Verification identifier.
- Configuration identity.
- Command and arguments.
- Execution outcome.
- Exit information.
- Process termination status.
- Evidence completeness.
- Warnings.
- Reuse eligibility.
- Source execution references.

Reject internally contradictory applicable evidence.

Regression scenarios must include:

- PASS and exit code zero combined with abnormal
  process termination information.
- Complete reusable PASS combined with an incomplete
  output-drain warning.
- A conflicting command under an unchanged configuration
  identity that could conceal a newer failed execution.

Ensure contradictory evidence cannot silently enable
fallback to older successful results.

Preserve the distinction between semantic consistency,
checksum integrity and cryptographic authenticity.

Digital signing remains outside scope.

## 6. F-05 — Log integrity during finalisation

Severity: Major.
Disposition: Accepted.

The independent reviewer demonstrated that a later
verification could replace an earlier verification's
log with different content of identical length.

The resulting manifest incorrectly reported complete
evidence until subsequent validation.

Validate retained executed logs against their recorded
checksums before finalisation when later activities
could have affected them.

Detect same-size content changes.

Ensure an inconsistent log cannot result in publication
of apparently complete, reusable evidence.

Report the integrity or storage inconsistency explicitly.

Preserve affected historical artifacts for diagnosis.

Add regression coverage for the original scenario.

Maintain bounded memory consumption.

## 7. F-06 — Review artifact isolation

Severity: Major.
Disposition: Accepted.

Ordinary project verification currently fails because
historical Go review probes under review/ participate
in Go package discovery.

A temporary Go overlay was previously used to exclude
them.

The Product Owner approves the following project
convention:

- Preserve all historical review artifacts.
- Establish a local review/go.mod to isolate review
  material from the main Go module.
- Use underscore-prefixed directories for future
  standalone diagnostic Go programs.
- Document the convention in AGENTS.md.
- Keep the root review directory ignored by Git.
- Document how isolation is established in a fresh
  development checkout.

You are explicitly authorised to create the local
review/go.mod isolation file.

Do not delete, relocate or rewrite historical review
probes.

Do not commit generated review artifacts.

Do not change the actual anslag.yaml.

Ensure future assistant instructions establish the
isolation boundary before generating affected artifacts.

Demonstrate that ordinary installed:

    anslag verify

passes without temporary overlays or verification
workarounds.

Confirm that build, test and vet cover the intended
project source.

Document the distinction between Git ignore rules and
language-specific build discovery.

## 8. F-07 — Unnecessary fingerprinting

Severity: Minor.
Disposition: Accepted.

Independent measurements demonstrated unnecessary
fingerprinting overhead in repositories without
applicable evidence reuse.

Implement demand-driven evidence fingerprinting.

Status must avoid evidence-specific content hashing when:

- No project configuration exists.
- No configured verification enables reuse.
- No evidence exists that requires applicability
  evaluation.

Preserve ordinary repository status inspection.

Do not weaken validity requirements for actual reuse.

Avoid unnecessary repeated executable hashing or
duplicate project scans within an operation where
safe and proportionate.

Do not introduce speculative caching infrastructure.

Repeat representative measurements covering:

- An unconfigured repository.
- A repository containing a large untracked file.
- A repository containing numerous staged files.
- A configured repository with reuse disabled.
- A configured repository with potentially reusable
  evidence.

Report absolute timings and measurement limitations.

## 9. F-08 — README executable location

Severity: Minor.
Disposition: Accepted.

Correct the README build and execution examples.

The executable must not be built at review/anslag,
because that path is reserved as a directory for
Anslag-generated evidence.

Use a separate executable location, for example:

    review/bin/anslag
    review/bin/anslag.exe

Ensure required parent directories are created and
all documented invocation examples remain consistent.

Check other documentation for equivalent conflicts.

## 10. Architecture and maintainability

Preserve the approved modular monolith architecture.

Prefer the simplest implementation satisfying the
revised reliability requirements.

Reuse existing components where appropriate.

Avoid:

- New persistent indexing infrastructure.
- Generic caching frameworks.
- Dependency-specific fingerprint engines.
- Unrelated refactoring.
- Premature ANS-06 or ANS-07 implementation.

Do not weaken existing:

- Authorisation boundaries.
- Repository inspection safeguards.
- Evidence containment.
- Environment confidentiality.
- Process supervision.
- Cancellation handling.
- Log capture reliability.

## 11. Verification

Where practical, establish that each material regression
test detects the original defect before confirming
the correction.

Prioritise F-01 through F-06.

Perform applicable verification including:

- Formatting.
- Installed Anslag self-verification without overlays.
- Targeted uncached regression tests.
- Race detection.
- Windows cross-compilation and vet.
- Candidate executable smoke tests.
- Documentation links and whitespace.

Demonstrate a complete candidate verification sequence
using an isolated authorised fixture:

1. Initial execution.
2. Successful reuse.
3. Same-size tracked content modification.
4. Correct invalidation and new execution.
5. Subsequent unsuccessful execution.
6. Prevention of obsolete successful fallback.
7. Damaged evidence detection.
8. Recovery through a reliable actual execution.

Rebuild:

    review/ANS-05/bin/anslag
    review/ANS-05/bin/anslag.exe

Record detailed remediation and verification evidence
under:

    review/ANS-05/

Update:

    review/ANS-05/verification.md
    review/ANS-05/progress.md

Preserve previous review diagnostics.

Do not reconstruct a standalone review archive unless
there is an actual review access requirement.

Reuse applicable unaffected verification evidence.

## 12. Documentation and historical integrity

Update relevant architecture, evidence, CLI and
development documentation.

Record the approved replacement of the original
ANS-05.2 fingerprinting strategy.

Preserve the original assignment and historical
decisions without retrospective rewriting.

Include the approved R1A decision rationale in
version-controlled documentation.

Preserve the R1A investigation assignment in the
assignments directory if its complete original text
is available locally.

Update STATUS.md to reflect remediation progress and
pending independent re-review.

Do not record independent review conclusions or
Product Owner acceptance.

## 13. Resumability

This assignment may span multiple AI quota windows.

Maintain a concise local progress record at meaningful
implementation and verification milestones.

Record:

- Completed findings.
- Remaining findings.
- Material implementation decisions.
- Regression evidence obtained.
- Outstanding limitations.
- Next recommended activity.

If interrupted, resume from actual repository state
and confirmed evidence.

Avoid repeating completed work unnecessarily.

## 14. Execution authority

You are authorised to:

- Implement all eight approved finding dispositions.
- Modify relevant source, tests and documentation.
- Establish the approved local review isolation.
- Use the existing authorised project configuration.
- Create isolated test repositories and trust stores.
- Execute relevant verification and measurements.
- Correct defects discovered during remediation.

Proceed autonomously within the approved scope.

Do not:

- Modify unrelated repositories.
- Replace the installed Anslag executable.
- Modify actual persistent user trust.
- Change the actual anslag.yaml.
- Delete historical review evidence.
- Introduce automatic evidence cleanup.
- Commit or push.
- Create a pull request.
- Record Product Owner acceptance.
- Begin ANS-06.

Escalate only material architecture conflicts,
unresolved product decisions or genuine blockers.

## 15. Completion report

Return a concise report containing:

- Individual implementation outcomes for F-01 through F-08.
- Revised fingerprint strategy.
- Regression effectiveness before and after remediation.
- Historical ordering and fallback behaviour.
- Manifest and finalisation consistency.
- Confirmation of ordinary overlay-free self-verification.
- Representative performance measurements.
- Verification results and platform limitations.
- Confirmation that historical material, installed
  executable and persistent trust remain preserved.
- Remaining deviations or product decisions.
- Readiness for focused independent re-review.

Keep detailed diagnostic evidence local.

Stop after remediation and verification.