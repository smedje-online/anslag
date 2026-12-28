# ANS-03-R2 — Independent Review Remediation

## Objective

Address the findings from ANS-03-REV according to the
Product Owner dispositions approved on 2026-12-28.

Independent review recommendation: Changes requested.

Remain on feature/ans-03-cli-foundation.

Read the original ANS-03 and ANS-03-R1 assignments,
the approved architecture and CLI contract.

Preserve this assignment verbatim as:

assignments/ANS-03-R2.md

## Approved product principle

Anslag must never report a definitive repository status
when the available information is insufficient to
determine that status reliably.

When reliable inspection cannot be performed within the
approved authorisation boundary, return an explicit
technical validation failure with exit code 1.

Provide an actionable English diagnostic and a consistent
JSON error response when JSON output is requested.

Do not introduce a third successful repository state
between clean and dirty.

Preserve existing missing-prerequisite exit code 2
semantics.

## F-01 — Sparse checkout

Disposition: Accepted. Major. Remediation required.

The independent reviewer reproduced a false-clean result
for a modified tracked file outside the selected sparse
checkout, using both sparse and ordinary index formats.

Support sparse checkout correctly if this can be achieved
proportionately within the existing architecture.

Otherwise detect unsupported sparse configurations and
return the approved explicit inspection failure.

Add regression tests covering both index representations
and modified tracked files outside the selected checkout.

Document the actual support boundary.

## F-02 — External Git filters

Disposition: Accepted. Major. Remediation required.

Independent verification demonstrated that suppressing
external content transformations can produce both
false-clean and false-dirty results.

Preserve AC-08.

Do not execute repository-controlled filters to obtain
Git status parity.

Detect when external filtering prevents a reliable
comparison and return the approved inspection failure.

Avoid rejecting unaffected repositories unnecessarily.

Add harmless regression fixtures covering both directions
of the previously observed disagreement.

Confirm that repository-controlled commands remain
unexecuted.

Document the supported behaviour and limitations.

## F-03 — Repository identity consistency

Disposition: Accepted. Major. Remediation required.

The independent reviewer demonstrated that an external
core.worktree pointing into another repository could cause
Anslag to rediscover and inspect the wrong repository.

Preserve the original repository discovery context
throughout inspection.

Ensure that branch, revision, index and working tree
information refer to the intended repository.

Retain native Git ownership protections.

If the association cannot be established reliably,
return the approved explicit inspection failure.

Add regression coverage using an isolated repository
whose external working tree contains another repository.

Preserve support for ordinary repositories, execution
from subdirectories and supported linked worktrees.

## F-04 — Broken output pipes

Disposition: Accepted. Minor.

Clarify the documented exit-code guarantee to account
for platform-specific broken-pipe termination, including
SIGPIPE on Linux.

Preserve ordinary output-write error handling.

Do not introduce additional signal-handling complexity
solely to override normal operating system behaviour.

## F-05 — Compact output processing overhead

Disposition: Deferred optimisation.

Retain the current straightforward implementation unless
a correction required by another finding naturally
simplifies it.

Record the known scalability consideration concisely.

Do not introduce streaming infrastructure, speculative
optimisations or a benchmarking framework.

## F-06 — Minimum Go version

Disposition: Accepted documentation improvement.

Retain the current Go 1.26 minimum.

Document the existing rationale for the selected minimum
version in the relevant development documentation.

Distinguish the declared minimum from the Go version
actually used for verification.

Do not claim runtime verification with Go 1.26 unless
it has actually been performed.

## Architecture and proportionality

Review the complexity of the temporary Git metadata
approach while implementing the required corrections.

You may simplify the existing implementation where this
directly supports the findings.

Preserve the approved architecture and all applicable
inspection safeguards.

Avoid reimplementing Git functionality.

Prefer explicit, documented support boundaries over
disproportionately complex support for specialised
repository configurations.

Do not introduce external Go dependencies.

Escalate any required architectural change or material
conflict between correctness and execution safeguards.

## Documentation

Update the relevant existing documentation to reflect:

- The approved reliability principle.
- Supported and unsupported repository configurations.
- Technical validation failure behaviour.
- Broken-pipe limitations.
- Minimum Go version rationale.
- Current remediation progress.

Preserve all original assignments and historical records.

Do not record ANS-03 acceptance or independent review
approval.

## Verification

Add meaningful regression tests for F-01 through F-03.

Where practical, establish that the regression tests
detect the original defects before confirming the fixes.

Verify:

- All original ANS-03 acceptance criteria remain satisfied
  within the newly approved support boundaries.
- All five R1 refinements remain intact.
- Unsupported inspection never produces a misleading
  successful clean or dirty result.
- Human-readable and JSON failures agree.
- Technical validation failures return exit code 1.
- Repository execution and read-only safeguards remain
  effective.
- Ordinary repository inspection continues to work.

Run relevant formatting, build, test, race, vet and
Windows cross-compilation checks.

Rebuild the local executable.

Update review/ANS-03/verification.md with focused
remediation evidence and remaining limitations.

Reuse unaffected evidence where appropriate.

Do not reconstruct an entire review package.

## Constraints

- Preserve unrelated work.
- Do not modify external projects.
- Do not introduce ANS-04 functionality.
- Do not commit or push.
- Do not perform independent review.
- Do not record Product Owner acceptance.

Proceed autonomously within the approved scope.

## Completion report

Provide a concise report containing:

- Disposition and implementation outcome for F-01–F-06.
- Supported and explicitly unsupported Git configurations.
- Regression test results.
- Verification summary.
- Architectural simplifications or added complexity.
- Remaining limitations.
- Confirmation that the local executable was rebuilt.
- Readiness for focused independent re-review.

Stop after remediation and verification.
