# ANS-06-R2 — Focused Remediation

The Product Owner approved both remaining finding
dispositions on 2027-01-02.

Preserve this assignment as assignments/ANS-06-R2.md.

Remain on the existing feature branch.

## R1-01 — Registry rollback

Implement permanent, unique revision reservations
within each named review series.

Each published revision must have an immutable reference
that cannot be silently overwritten or allocated twice.

A rolled-back registry must not permit conflicting
revision publication or misleading latest-revision lookup.

Use direct revision reference checks without historical
searches or chronological reconstruction.

Preserve:

- Exact-ID access to historical deliveries.
- Pinned baseline identity.
- Atomic publication and interruption handling.
- Concurrent publication safeguards.
- Existing R0 and R1 artifacts.

Provide a safe transition for the existing series.

Coordinated rollback of all local authority records
is outside the MVP guarantee. Document this limitation.

Avoid unnecessary additional persistence machinery.

## R1-02 — Symlink-parent safeguard

Restore consistent parent-directory symlink validation
in all relevant candidate construction paths, including
the staged-deletion fallback in internal/gitrepo/identity.go.

Preserve the corrected ignored-replacement behaviour
and existing inspection safeguards.

## Verification

Reproduce both findings and add focused regression tests.

Include registry rollback, duplicate revision prevention,
latest-revision lookup, interrupted publication and
symlink-parent handling.

Run authorised anslag verify and relevant targeted checks.
Reuse unaffected verification evidence.

Update documentation, progress and verification records.

Rebuild the candidate and prepare ANS-06 R2 using the
existing pinned baseline.

Include all three assignments.

Validate the exact R2 delivery and verify cumulative
and incremental patch reconstruction.

## Constraints

Preserve historical review material, project configuration,
persistent trust and the installed executable.

Do not commit, push or begin ANS-07.

## Completion report

Report only:

- Finding dispositions.
- Regression and verification results.
- Revision reservation implementation.
- Incremental change statistics.
- Exact R2 validation command.
- Remaining blockers.
