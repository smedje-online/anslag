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

## ANS-05 — Evidence & Reuse

- **Completed:** Lars Nysom accepted ANS-05 on 2026-12-30. Final independent
  review recommended approval with no blockers, satisfying the acceptance
  condition. Version remains `0.1.0-dev`; reuse stays disabled in `anslag.yaml`.
- **Assignment:** [ANS-05](assignments/ANS-05.md), approved 2026-12-28,
  Standard process. Implementation baseline:
  `5d7af1e1dca9975d08360b69ce0138be0aaa0aef`.
- **Available:** Schema-1 evidence, Git and verification input fingerprints,
  per-check automatic reuse, `verify --force`, evidence summaries in status
  and executed/reused reporting. See the [evidence guide](docs/evidence.md).
- **Initial review and R1:** Independent review requested changes (F-01–F-08).
  After the [R1A investigation](assignments/ANS-05-R1A.md), the Product Owner
  approved [Model B with Model C fallback](docs/architecture.md#working-tree-identity-decision):
  hash actual working-tree contents and decline reuse if identity is uncertain.
  [R1B](assignments/ANS-05-R1B.md) resolved F-01 and F-05–F-08. Re-review
  identified five residual findings (R1B-01–05) related to F-02–F-04.
- **R2 and R3:** [R2](assignments/ANS-05-R2.md) resolved R1B-01 and R1B-03–05
  through source validation, manifest checks and documented manual recovery.
  R1B-02 remained open: truncated, backdated evidence could hide a newer
  failure. [R3](assignments/ANS-05-R3.md) blocked those cases, but independent
  review reproduced obsolete reuse with duplicate identifiers and timestamps.
- **R4 and final review:** The Product Owner approved [R4](assignments/ANS-05-R4.md),
  replacing historical lookup, chronological ordering and manual recovery
  with `review/anslag/current.json`. Only the referenced actual execution per
  check can qualify. Historical manifests and logs remain available for inspection.
  Independent replay confirmed R1B-02 resolved. Review also confirmed locking,
  pre-execution invalidation, atomic publication, interruption safety and
  preservation of unaffected references with `--only`.
- **ANS-04 F-06:** Resolved. Abnormal termination and incomplete drain now
  retain both diagnostics and record incomplete evidence, with a regression
  test for the combined condition.
- **Verification:** R4 passed all three project checks, 68 targeted tests and
  subtests, and 179 race tests and subtests. Windows amd64 cross-build, vet
  and test compilation passed. Windows and Go 1.26 runtime remain unverified;
  the privileged foreign-owner test was skipped. Evidence stays under `review/`.
- **Remaining MVP work:** Baseline comparison, review preparation and export.
- **Next activity:** ANS-06 — Review Preparation.

## ANS-06 — Review Preparation

- **Completed:** Lars Nysom accepted ANS-06, including R1 and R2, on
  2027-01-02. Final independent review recommendation: **Approved**.
  All five findings are resolved. Version remains `0.1.0-dev`.
- **Assignment:** [ANS-06](assignments/ANS-06.md), approved 2026-12-30,
  Standard process. Implementation baseline:
  `66fbeb969d135b2521d7b072ee68a02ef298b90a`.
- **Available:** Local review preparation, optional authorised verification,
  named revisions with pinned baselines, lossless incremental patches,
  assignment references, historical display and validation. See the
  [review CLI guide](docs/cli.md#local-review-preparation).
- **Review history:** ANS-06-REV requested three changes, resolved in
  [ANS-06-R1](assignments/ANS-06-R1.md). Focused re-review identified two
  remaining issues, resolved in [ANS-06-R2](assignments/ANS-06-R2.md).
  Final re-review approved R2 (`review-ans-06--hetemuzvazkygjyedwl2dks6uk`).
- **Closure verification:** The staged candidate matched the approved R2 Git
  tree before updating `STATUS.md` and `CHANGELOG.md`. R2's build, test and
  vet evidence and all three assignment checksums validated. Detailed local
  verification remains under `review/ANS-06/`.

### ANS-06 finding dispositions

| Finding | Final disposition |
| --- | --- |
| F-01 — Ignored replacements | Resolved in R1. Staged deletions remain in the patch; ignored local replacements stay out. |
| F-02 — Review series authority | Resolved in R1. The shared registry pins named revisions, and finalised exact IDs remain accessible independently. |
| F-03 — Semantic inventory validation | Resolved in R1. Complete and incremental inventories are checked against reconstructed Git changes. |
| R1-01 — Registry rollback | Resolved in R2. Immutable reservations prevent duplicate revisions and detect registry-only rollback. |
| R1-02 — Symlink-parent safeguard | Resolved in R2. Parent paths are checked before capture and fingerprint-only reads. |

### ANS-06 closure decisions

- Coordinated rollback of all local authority records remains outside the
  MVP guarantee.
- Windows and Go 1.26 runtime verification remain open.
- Supplemental verification references are deferred to ANS-07.
- Project evidence reuse remains disabled in `anslag.yaml`.
- **Next activity:** Glimt pilot before ANS-07.
- **Pilot feedback:** See the [pilot feedback register](planning/PILOT_FEEDBACK.md)
  for Glimt and future pilot observations.
