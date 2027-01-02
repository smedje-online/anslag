# ANS-06-R1 — Review Remediation

Resolve all three findings from ANS-06-REV according
to the approved Product Owner dispositions.

Read:

- assignments/ANS-06.md
- review/ANS-06/independent.IVOZXvce/observations.txt
- Existing implementation and verification evidence.

Preserve this assignment as assignments/ANS-06-R1.md.

Remain on feature/ans-06-review-preparation.

## F-01 — Ignored replacements

Correct candidate construction so that ignored local
replacements following staged deletion are excluded
from review material.

Preserve the staged deletion even when the ignored
replacement contains identical bytes.

Ensure ignored replacement contents cannot inadvertently
enter generated patches.

Add regression coverage for identical and different
replacement contents.

Assess and regression-test the consequences for ANS-05
fingerprinting and evidence validity.

Preserve existing Git inspection safeguards.

## F-02 — Review series authority

The Product Owner approves a shared persistent registry:

    review/anslag/reviews/series.json

Record at least:

- Series identifier.
- Pinned baseline SHA.
- Latest published revision.
- Latest review ID.

Prevent silent reinitialisation of established series
when authoritative metadata is missing or inconsistent.

An absent registry alongside existing named deliveries
must not be treated as an empty installation.

Preserve exact-ID access to intact historical deliveries
independently of series authority.

Maintain atomic publication, concurrency safeguards and
interruption safety.

Do not reconstruct authority through historical searches
or filesystem timestamps.

Preserve the existing R0 delivery and provide a safe,
explicit transition to the new registry for the current
development review series.

Do not silently infer or replace missing authority.

## F-03 — Semantic inventory validation

Validate changes.json against the reconstructed Git
changes, including paths, change classifications
and applicable statistics.

Reject semantically inconsistent inventories even when
their associated checksums are internally consistent.

Cover both anonymous and named deliveries.

## Verification

Reproduce the original findings before correction where
practical and establish meaningful regression coverage.

Run focused uncached tests, authorised anslag verify
and relevant platform and race checks.

Reuse unaffected verification evidence.

Update documentation, STATUS.md, progress.md and
verification.md proportionately.

Record supplemental verification references as a
deferred ANS-07 enhancement.

Do not implement that enhancement now.

## R1 self-delivery

Rebuild the candidate executables.

Use the corrected candidate to prepare ANS-06 R1,
retaining the original R0 and pinned baseline.

Include both assignments:

- assignments/ANS-06.md
- assignments/ANS-06-R1.md

Verify complete and incremental patch reconstruction.

Validate the exact new delivery.

If the existing R0 cannot be transitioned safely,
report the specific issue rather than silently
reinitialising the series.

## Constraints

Preserve historical review material.

Do not modify persistent trust, actual project
configuration or the installed executable.

Do not commit, push or begin ANS-07.

## Completion report

Report only:

- Finding dispositions.
- Regression and verification results.
- Registry transition outcome.
- R0 and R1 change statistics.
- Exact R1 validation command.
- Remaining limitations or blockers.

Keep detailed evidence local.
