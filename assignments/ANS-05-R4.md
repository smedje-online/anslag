# ANS-05-R4 — Simplify Evidence Reuse

The Product Owner has approved an architectural
simplification on 2026-12-29.

Preserve this assignment as assignments/ANS-05-R4.md.

## Architectural decision

Separate historical evidence retention from automatic
reuse selection.

Replace historical candidate discovery and chronological
reconstruction with a single persistent reference file:

    review/anslag/current.json

Illustrative structure:

    {
      "schema_version": 1,
      "checks": {
        "build": "original-run-id",
        "test": "original-run-id"
      }
    }

Only the latest authoritative actual execution per
verification may qualify for reuse.

This explicitly supersedes the earlier prohibition on
a persistent reference index and the historical
equivalent-state lookup strategy.

## Approved behaviour

- Never search historical manifests for alternative
  reuse candidates.
- Preserve historical evidence for review and traceability.
- Validate the reference file and referenced manifest
  strictly, including duplicate JSON key rejection.
- Retain all existing applicability, integrity,
  completeness and authorisation requirements.
- Missing, invalid or ambiguous references prevent reuse.
- Invalidate the relevant reference before starting
  a new actual execution.
- Publish updated references atomically after completion.
- A failed, cancelled or incomplete execution must
  never expose an older PASS as reusable.
- Reused results must not replace original execution
  references.
- Preserve unaffected verification references.
- Coordinate concurrent operations conservatively.
- Interrupted updates must leave reuse disabled wherever
  authority cannot be established.
- Never reconstruct missing references from history.

Existing installations without current.json must
establish fresh evidence before reuse.

Historical evidence formats must remain available
for inspection without becoming automatic candidates.

## Simplification

Remove obsolete historical candidate discovery,
chronological ordering, fallback and recovery machinery
where no longer required.

Do not retain the old mechanism as a secondary fallback.

Prefer a small, maintainable implementation.

Do not introduce a database, background service or
additional dependencies.

## Regression requirements

Cover:

- Original outstanding R1B-02 reproduction involving
  conflicting duplicate identifiers and timestamps.
- Duplicate keys in current.json and referenced manifests.
- Missing, malformed and stale references.
- Newer unsuccessful execution following an older PASS.
- Interrupted execution and reference publication.
- Concurrent verification activity.
- Unaffected references during --only execution.
- State A to state B and back to state A.
- Damaged unrelated historical artifacts.
- Successful fresh execution and subsequent reuse.
- Existing --force and authorisation semantics.

Adapt obsolete tests to the approved architecture.
Preserve regression coverage for underlying correctness
requirements.

## Documentation

Record the architectural decision, its rationale and
the superseded behaviour.

Update relevant documentation and STATUS.md.

Preserve historical assignments and decision history.

## Verification

Run targeted uncached regression tests, installed
anslag verify, race checks and relevant platform checks.

Rebuild the candidate executables.

Refresh the existing local progress and verification
records.

Reuse unaffected evidence.

## Constraints

Keep project reuse disabled.
Do not modify actual anslag.yaml or persistent trust.
Do not replace the installed executable.
Do not delete historical evidence.
Do not commit, push or begin ANS-06.

Proceed autonomously within the approved scope.

## Completion report

Report concisely:

- Implemented reference model.
- Obsolete complexity removed.
- Reference invalidation and concurrency behaviour.
- Regression and verification results.
- Remaining limitations or blockers.

Stop when ready for focused independent review.