# ANS-04-R1 — Independent Review Remediation

## Objective

Address all five findings from ANS-04-REV according to
the Product Owner dispositions approved on 2026-12-28.

Independent review recommendation: Changes requested.

Remain on feature/ans-04-configuration-verification.

Read the original ANS-04 assignment, relevant documentation
and existing verification evidence.

Independent diagnostic artifacts are available under:

review/ANS-04-REV.m56cTkNW/

Preserve this assignment verbatim as:

assignments/ANS-04-R1.md

## F-01 — Cancellation during output draining

Disposition: Accepted. Major. Remediation required.

References:

- internal/verification/run.go:134–151,173–186
- internal/verification/process_linux.go:10–19
- internal/cli/operations.go:161–168

Independent verification demonstrated that cancellation
after direct-process termination but during output draining
can result in a false PASS and leave same-process-group
descendants running.

The original reproduction involved a direct process
exiting while a descendant retained inherited output pipes.

Correct the execution lifecycle so that:

- Cancellation supervision remains effective throughout
  execution and output handling.
- Cancellation observed before verification completion
  cannot produce PASS or aggregate exit code 0.
- Linux process-group cleanup does not depend exclusively
  on the returned os/exec error.
- Non-zero direct-process termination does not prevent
  required cleanup.
- Cancellation prevents subsequent selected checks
  from starting.
- Remaining selected checks are marked SKIPPED.
- Timeout and cancellation remain distinguishable.

Add regression tests covering:

- Direct process exit zero with inherited pipes.
- Direct process exit non-zero with inherited pipes.
- Cancellation during output draining.
- Descendant termination within the supported Linux
  process group.
- Correct individual and aggregate outcomes.
- The corresponding CLI exit code.

Preserve the documented limitation concerning deliberately
detached processes.

## F-02 — Blocked verbose output

Disposition: Accepted. Major. Remediation required.

References:

- internal/verification/run.go:121–145,214–245
- internal/cli/operations.go:157–161

Independent verification demonstrated that a blocked
verbose-output destination can defeat timeout and
cancellation handling.

A fixture generating 1 MiB of output with a one-second
timeout remained blocked until the receiving pipe was
deliberately closed.

Approved priority order:

1. Correct process lifecycle and cancellation.
2. Reliable authoritative log capture.
3. Live output presentation.

Separate authoritative log capture from potentially
blocking live presentation.

Ensure:

- A stalled verbose-output destination cannot indefinitely
  prevent runner completion.
- Timeout and cancellation remain effective.
- Subsequent authorised checks can proceed after ordinary
  verification failures and timeouts.
- Live presentation failures are reported explicitly.
- Authoritative logs remain available and accurate.
- Output handling uses bounded memory.
- Cleanup does not introduce accumulating blocked workers
  or resource leaks.
- JSON output remains uncontaminated.

Choose a proportionate implementation consistent with
the existing architecture.

Add regression coverage for blocked and failing live
destinations, cancellation, timeout, log preservation
and subsequent execution.

Do not rely solely on normal successful writer tests.

## F-03 — Linux trust storage ownership

Disposition: Accepted. Minor. Remediation required.

References:

- internal/project/trust.go:83–105,143–162,191–208

Implement effective-user ownership validation for the
Anslag-specific Linux trust directory and trust files.

Preserve existing permission, file-type, identity and
storage integrity checks.

Ensure:

- Ownership mismatches cannot grant authorisation.
- Invalid trust storage produces actionable diagnostics.
- Existing trust records are not silently replaced or
  modified to work around ownership failures.
- Platform-specific logic remains isolated.
- Windows build compatibility is preserved.

Add appropriate regression coverage.

Use isolated temporary trust stores.

Where genuine multiple-user testing is unavailable,
document the distinction between simulated ownership
tests and actual operating-system verification.

Do not modify the user's actual trust decisions,
ownership or permissions.

## F-04 — Documentation and dependency notices

Disposition: Accepted. Minor. Remediation required.

References:

- docs/cli.md:83–88,197–211
- docs/verification.md:32–39
- go.mod

Update documentation to:

- Include all implemented commands in the CLI contract.
- Include trust operations in the command overview.
- Correct the schema-1 envelope description.
- Describe the YAML dependency's applicable Apache-2.0
  and MIT licensing notices accurately.
- Preserve applicable third-party notices and document
  their inclusion in future binary distribution.
- Reflect corrected execution and cancellation behaviour.
- Preserve accurate platform-specific limitations.

Inspect the actual dependency licence and notice files.

Do not change Anslag's own licence.

Do not introduce a release or distribution pipeline.

## F-05 — Compact JSON log references

Disposition: Accepted. Implement during ANS-04-R1.

The Product Owner has approved changing the unreleased
schema-1 verification result representation.

The existing three-check JSON response repeats its common
evidence-directory prefix six times.

Return the common evidence directory once:

    data.evidence_directory

Return individual stdout_log and stderr_log references
relative to that directory.

Illustrative structure:

    {
      "schema_version": 1,
      "command": "verify",
      "ok": true,
      "data": {
        "run_id": "example-run",
        "evidence_directory": "review/anslag/evidence/example-run",
        "duration_ms": 150,
        "counts": {
          "selected": 1,
          "passed": 1,
          "failed": 0,
          "errors": 0,
          "timed_out": 0,
          "cancelled": 0,
          "skipped": 0
        },
        "results": [
          {
            "id": "build",
            "outcome": "PASS",
            "duration_ms": 150,
            "exit_code": 0,
            "stdout_log": "build.stdout.log",
            "stderr_log": "build.stderr.log"
          }
        ]
      }
    }

Requirements:

- Retain schema version 1.
- Preserve existing result information.
- Apply consistent reference semantics in compact and
  verbose verification JSON.
- Keep individual log references unambiguous.
- Ensure combined references resolve to the actual logs.
- Preserve log containment guarantees.
- Update documentation and applicable tests.
- Do not change unrelated JSON command contracts.

Report measured JSON size before and after the change
using comparable three-check self-verification results.

Do not introduce a general output optimisation framework.

## Windows limitation

The Product Owner accepts the documented MVP limitation
that Windows descendant processes may survive cancellation.

The following requirements remain mandatory:

- Anslag itself must retain bounded execution and
  cancellation behaviour.
- Cancelled verification must never produce PASS.
- Platform limitations must remain clearly documented.
- Actual Windows runtime verification remains required
  before the first stable release.

Windows Job Object support is deferred.

This disposition does not exempt Windows from the
applicable F-01 and F-02 corrections.

Do not claim Windows runtime verification from
cross-compilation.

## Architecture and scope

Preserve the existing approved architecture.

Limit implementation changes to the accepted findings
and directly affected functionality.

Avoid unrelated refactoring, speculative abstractions
and additional dependencies.

Preserve the original ANS-04 assignment, existing
configuration schema and authorisation model.

Do not introduce ANS-05 functionality.

## Verification

Where practical, establish that new regression tests
detect the original F-01 and F-02 defects before applying
the corresponding corrections.

Perform focused verification of:

- Process lifecycle and cancellation.
- Timeout behaviour.
- Blocked and failed verbose output.
- Authoritative log preservation.
- Trust ownership validation.
- JSON log reference resolution.
- Documentation and licensing corrections.
- Existing ANS-03 and ANS-04 regression behaviour.

Run applicable formatting, build, test, race, vet,
Windows cross-compilation and whitespace checks.

Run affected lifecycle tests without test-result caching.
Repeat timing-sensitive regression tests sufficiently
to establish reasonable confidence in their stability.

Rebuild:

    review/ANS-04/bin/anslag
    review/ANS-04/bin/anslag.exe

Use the rebuilt Anslag executable for self-verification.

Existing authority for --trust-once remains limited to
the original three approved self-verification commands:

    go build ./...
    go test ./...
    go vet ./...

Do not create persistent trust records.

Reuse unaffected verification evidence where appropriate.

Update:

    review/ANS-04/verification.md

Record remediation evidence, regression effectiveness,
remaining limitations and platform verification status.

Update STATUS.md to reflect remediation progress and
pending independent re-review.

## Constraints

- Preserve unrelated work.
- Do not modify external projects.
- Do not alter actual user trust records.
- Do not weaken existing inspection safeguards.
- Do not commit or push.
- Do not perform independent review.
- Do not record Product Owner acceptance.
- Do not begin ANS-05.

Proceed autonomously within the approved scope.

Escalate only material architectural conflicts,
unresolvable blockers or required product decisions.

## Completion report

Return a concise report containing:

- Implementation outcome for F-01 through F-05.
- Execution lifecycle changes.
- Regression effectiveness before and after correction.
- Verification results.
- JSON sizes before and after optimisation.
- Actual compact self-verification JSON.
- Windows compatibility and remaining limitations.
- Confirmation that executables were rebuilt.
- Readiness for focused independent re-review.

Keep detailed diagnostic evidence local.

Stop after remediation and verification.
