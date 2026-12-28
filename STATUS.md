# Project status

- **Phase:** Implementation. ANS-03 completed the transition from
  establishment to implementation.

## ANS-01 — Project Foundation

- **Completed:** ANS-01 — Project Foundation (Lightweight)
- **Independent review recommendation:** Approved with observations.
- **Product Owner acceptance:** Lars Nysom, 2026-12-28.

## Review finding dispositions

- **F-01 — Rejected.** Both principles were explicitly approved in the original
  implementation assignment and inadvertently omitted from the independent
  review assignment's summary. Both remain approved decisions.
- **F-02 — Accepted.** The README now says Anslag aims to provide deterministic
  automation, reflecting its establishment phase.

ANS-01 started from `b1784dc4c6983ccc40a0b69cecae5587a42cfb7b` and established
the repository documentation and root review ignore rule. Verification
covered the published guide, documentation consistency, relative links,
whitespace, the five-file scope and review artifact isolation. There is no
application to build or test.

## ANS-02 — MVP Architecture & CLI Contract

- **Completed:** Documentation only, from baseline
  `1a2beddf5ad934cf0351554671ac6099945ceeae`.
- **Independent review recommendation:** Approved with observations.
- **Product Owner acceptance:** Lars Nysom, 2026-12-28.
- **Accepted verification limitation:** The independent reviewer could not
  verify the [original assignment](assignments/ANS-02.md) verbatim.
- **Closure verification:** Checked that the approved clarifications agree
  across both decision records, superseded questions are resolved, the
  assignment and ANS-01 history are unchanged, links and whitespace are valid,
  and only the six authorised documentation files are included.

### ANS-02 finding dispositions

- **F-01 — Accepted.** Only successful results qualify for
  [automatic reuse](docs/architecture.md#evidence-and-reuse); unsuccessful
  results are retained as history and the checks are rerun when required.
- **F-02 — Accepted.** Ordinary review and export can succeed with disclosed
  missing, stale or failed evidence; compromised integrity or a failing
  `review --verify` returns `1`. See [exit codes](docs/cli.md#exit-codes).
  [Missing execution authorisation](docs/cli.md#authorisation) returns `2`.
  [Baseline comparison](docs/cli.md#baseline-comparison) uses the supplied
  revision directly against the working tree and records the full commit SHA.

### Remaining implementation decisions

- [Architecture](docs/architecture.md#open-implementation-details): YAML
  library and schema, state identity and evidence validity, and storage and
  evidence formats.
- [CLI contract](docs/cli.md#open-implementation-details): trust storage,
  grant, revocation and CI authorisation mechanisms; output details; and
  review and export contents and formats.

**Mandatory acceptance criterion for ANS-03 and subsequent relevant increments:**
Repository inspection and diff generation must not inadvertently execute
repository-controlled commands outside the authorisation boundary.

## ANS-03 — CLI Foundation & Repository Status

- **State:** Completed.
- **Product Owner acceptance:** Lars Nysom, 2026-12-28. All 14 original
  acceptance criteria and all five R1 refinements were accepted within the
  documented support and verification boundaries.
- **Assignment:** [ANS-03](assignments/ANS-03.md), approved 2026-12-28,
  Standard process.
- **Product Owner feedback:** [ANS-03-R1](assignments/ANS-03-R1.md) implemented
  after manual evaluation in Anslag and Glimt. Status now has four output modes
  with English text and separate change-type and staging counts.
- **Independent review:** ANS-03-REV requested changes. ANS-03-REV-R2 approved
  the implementation following focused independent re-review.
  [ANS-03-R2](assignments/ANS-03-R2.md) records the remediation scope.
- **Implementation baseline:** `871a6092c0646f2afa25706ffcfbc7ec9169c445`.
- **Available:** Help, version `0.1.0-dev`, read-only Git status, verbose and
  schema-1 JSON output. See [current CLI behaviour](docs/cli.md#current-implementation-ans-03).
- **Verification:** Linux build and runtime tests, static checks and Windows
  amd64 cross-build. Local results: `review/ANS-03/verification.md`.

### ANS-03 finding dispositions

| Finding | Final disposition |
| --- | --- |
| F-01 — Sparse checkout reliability | Resolved |
| F-02 — External filter reliability | Resolved |
| F-03 — Repository identity consistency | Resolved |
| F-04 — Broken-pipe documentation | Resolved |
| F-05 — Compact processing optimisation | Deferred |
| F-06 — Minimum Go version rationale | Resolved |

### ANS-03 accepted limitations

- Windows runtime verification remains outstanding and must be done before
  the first stable release.
- Go 1.26 runtime compatibility was not independently exercised. Runtime
  verification used Go 1.27.5.
- Ownership rejection was verified through simulation.
- Internal submodule changes are outside inspection, and repository inspection
  is non-atomic.
- Compact processing optimisation remains deferred.
- Unsupported Git configurations produce explicit inspection failures as
  approved in R2.

Configuration validation, verification, authorisation, evidence, baseline
comparison, review and export remain in the approved MVP scope.

## ANS-04 — Configuration, Authorisation & Verification

- **State:** Completed.
- **Product Owner acceptance:** Lars Nysom, 2026-12-28. All 19 acceptance
  criteria were accepted within the documented verification boundaries.
- **Assignment:** [ANS-04](assignments/ANS-04.md), approved 2026-12-28,
  Standard process.
- **Independent review:** ANS-04-REV requested changes. ANS-04-REV-R1
  approved the implementation with observations.
  [ANS-04-R1](assignments/ANS-04-R1.md) addresses cancellation and live output,
  Linux trust storage ownership, dependency notices and JSON log references.
- **Implementation baseline:** `7845b4657daf666c55569ccb17761ec91bebfd27`.
- **Available:** Strict version-1 YAML, local checksum-bound trust, sequential
  verification with separate command logs, and configuration/trust in status.
  See the [verification guide](docs/verification.md).
- **Verification:** Anslag verified itself successfully with `go build ./...`,
  `go test ./...` and `go vet ./...`. Compact JSON for those three checks
  decreased from 1,016 to 707 bytes (30.4%). Local results:
  `review/ANS-04/verification.md`.
- **Remaining MVP work:** Evidence manifests and reuse, working-tree identity,
  baseline comparison, review preparation and export.

### ANS-04 finding dispositions

| Finding | Final disposition |
| --- | --- |
| F-01 — Cancellation during output draining | Resolved |
| F-02 — Blocked live output | Resolved |
| F-03 — Linux trust storage ownership | Resolved |
| F-04 — Documentation and licensing | Resolved |
| F-05 — Compact JSON log references | Implemented |
| F-06 — Incomplete-output diagnostic on abnormal termination | Accepted observation; deferred to ANS-05 |

### ANS-04 accepted limitations

- Windows runtime verification is required before the first stable release.
- Windows descendants may survive cancellation. Deliberately detached Linux
  processes remain outside process-group cleanup.
- Privileged foreign-owner filesystem testing remains outstanding.
- Go 1.26 runtime compatibility remains independently unverified.

The previously accepted ANS-03 limitations still apply.

**Next activity:** ANS-05 — Evidence & Reuse.

**Carry forward F-06:** When abnormal process termination coincides with
incomplete output draining, the diagnostic may omit the additional warning
that logs could be incomplete. ANS-05 must address the diagnostic and consider
a machine-readable representation of evidence completeness.
