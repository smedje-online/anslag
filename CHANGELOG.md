# Changelog

## Unreleased

- Added the initial Anslag CLI: help, `version` and read-only Git `status`,
  with English text and compact and verbose modes for text and schema-1 JSON.
- Status preserves the repository discovered by Git when the working tree is
  configured separately. It reports an explicit inspection failure when
  sparse checkout, hidden index paths or required external filtering prevent
  a reliable result.
- Added versioned `anslag.yaml`, persistent project authorisation, and
  sequential `verify` with one-time trust, timeouts, cancellation and separate
  local command logs. `status` reports configuration validity and trust.
- Verification supervises cancellation during output draining and captures
  logs independently of live presentation. Linux trust storage requires
  effective-user ownership.
- Verification JSON reports one evidence directory with relative log
  filenames. Measured compact output for the three Anslag self-checks
  decreased from 1,016 to 707 bytes (30.4%).
- Added schema-1 verification manifests with SHA-256 integrity checks,
  before-and-after Git and input identity, and per-check opt-in reuse of
  original successful evidence. Status reports reuse decisions, and
  `verify --force` bypasses Anslag reuse.
- Abnormal process termination now retains its original diagnostic and
  reports incomplete output draining once, with machine-readable evidence
  completeness.
- Working-tree reuse identity hashes the actual contents of relevant tracked
  and non-ignored untracked files. Status only fingerprints contents when
  needed to evaluate evidence. Anslag revalidates retained log checksums
  before publishing manifests.
- Automatic reuse now validates only the latest actual execution for each
  check through `review/anslag/current.json`. Historical evidence is retained
  and is not searched for fallback candidates.

### ANS-05 — Evidence & Reuse

- Lars Nysom accepted ANS-05 on 2026-12-30 following final independent
  approval with no blockers. Version remains `0.1.0-dev`; this repository
  keeps automatic reuse disabled.
- Initial review requested changes. R1A investigated working-tree identity;
  R1B implemented the approved content fingerprint (Model B) and conservative
  fallback (Model C). Re-review identified five residual findings.
- R2 strengthened reference and manifest validation and documented recovery.
  R3 addressed truncated history. Independent reviews found that damaged
  history could still conceal a newer failure, last reproduced with duplicate
  identifiers and timestamps (R1B-02).
- The approved R4 reference model superseded chronological lookup and manual
  recovery. Independent replay confirmed the remaining blocker resolved.
  See the [review history](STATUS.md#ans-05--evidence--reuse).
- Verification limitations: Windows and Go 1.26 runtime remain unverified;
  the privileged foreign-owner test was skipped.
