# ANS-05-R2 — Focused Remediation

The Product Owner approved the following dispositions
on 2026-12-29.

Read the relevant existing assignments and independent
diagnostics under:

review/_ANS-05-REV-R1B-tqPLgMd9/

Preserve this assignment as assignments/ANS-05-R2.md.

Remain on the existing feature branch.

## Required corrections

### R1B-01 — Critical

Validate relevant surviving source references even when
the associated reuse attempt was inapplicable.

A subsequently missing original execution must prevent
fallback to an older PASS.

Preserve valid original evidence when only the reuse
attempt itself was inapplicable.

### R1B-02 — Critical

Inspect available manifest identity and timing information
before classifying historical directories as legacy,
older or incomplete.

Conflicting directory and manifest information must
prevent unjustified reuse.

Cover both newly reproduced damaged-history scenarios.

### R1B-03 — Major

Strengthen semantic manifest validation.

Reject contradictions involving:

- Explicit executable paths and recorded launch paths.
- EXECUTABLE_CHANGED and reuse eligibility.
- WORKING_TREE_CHANGED and consistency or eligibility.

Preserve conservative historical fallback behaviour.

### R1B-04 — Major

Validate structural invariants before accessing historical
results, including superseded evidence formats.

Malformed evidence must produce controlled diagnostics
and never cause a panic.

### R1B-05 — Minor

Document a manual recovery procedure for anomalous
future-dated historical evidence.

Preserve historical material and prevent fallback to
obsolete successful results during recovery.

Do not introduce additional automated recovery
infrastructure.

## Verification

Reuse existing independent reproductions and unaffected
verification evidence.

Add regression coverage for R1B-01 through R1B-04.

Demonstrate regression effectiveness before and after
correction where practical.

Run the installed authorised anslag verify without
overlays, relevant uncached tests, race checks and
applicable platform checks.

Refresh review/ANS-05/verification.md and progress.md.

Rebuild the candidate executables.

## Constraints

Preserve the approved architecture and fingerprint model.

Do not introduce additional dependencies, databases,
persistent indexes or unrelated refactoring.

Keep actual project reuse disabled.

Do not modify anslag.yaml, persistent trust, historical
evidence or the installed executable.

Do not commit, push or begin ANS-06.

Proceed autonomously within the approved scope.

## Completion report

Report only:

- Individual finding outcomes.
- Regression and verification results.
- Remaining limitations or blockers.
- Readiness for focused independent re-review.

Keep detailed evidence local.