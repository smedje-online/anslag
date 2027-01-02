# Anslag pilot feedback

This register records practical experience from Anslag pilots in Glimt and
future projects, including Stak. Observations and possible follow-ups do
not approve requirements, change the development plan or commit work.

Assign the next sequential `PF-` identifier across all projects, starting
with `PF-001`. Never reuse an identifier. Keep original observations and
prior dispositions; append dated status or disposition updates. Group
related entries under shared pilot metadata and cite any entry-specific
sources or differences in provenance.

## Glimt — ANS-PILOT-01

These details apply to PF-001 through PF-004:

- **Project:** `smedje-online/glimt`
- **Iteration:** `ANS-PILOT-01`
- **Observation date:** 2027-01-02
- **Glimt baseline:** `82785e3d551a2e4ae1bbafc7f9f2582a609d689b`
- **Anslag baseline:** `6cb9057c630916021df7d6e912db3041fd51e9d3`
- **Review ID:** `review-ans-pilot-01--gbfyvuwmazwux7yatgf5e5r7ot`
- **Independent recommendation:** Approved with observations.
- **Product Owner acceptance:** Lars Nysom accepted ANS-PILOT-01 on 2027-01-02.
- **Local evidence:** `smedje-online/glimt:review/ANS-PILOT-01/opencode-review-R0/review.md`

### PF-001 — Executable consistency semantics

- **Classification:** Improvement opportunity
- **Status:** Open
- **Observation and impact:** The manifest reports
  `executable_consistent=false` for checks with reuse disabled. Independent
  source inspection confirmed that the evaluation is skipped for those
  checks. The boolean leaves readers unable to tell whether consistency
  failed or was never evaluated.
- **Evidence:** Glimt local review, “Anslag observations” (ambiguous boolean).
- **Potential follow-up:** Consider explicit consistent, inconsistent and
  not evaluated states. No functional change is approved.

### PF-002 — Historical verification limitations

- **Classification:** Evidence limitation
- **Status:** Open
- **Observation and impact:** The independent reviewer could not fully
  reconstruct the initial clean working tree, who personally authorised
  verification, the temporary evidence invalidation probe, or preview port
  availability from retained artifacts. Current status and retained runs
  did not establish these historical checkpoints.
- **Evidence:** Glimt local review, “Glimt assessment” (AC-01, AC-02,
  AC-05 and AC-06).
- **Potential follow-up:** Consider these gaps during ANS-07 planning for
  supplemental verification references. Avoid disproportionate evidence
  collection and repetitive manual documentation.

### PF-003 — Independent review without repeated testing

- **Classification:** Positive experience
- **Status:** Recorded
- **Observation and impact:** OpenCode independently validated the exact
  review revision, inspected the candidate and assessed all 11 acceptance
  criteria without rerunning project tests. Existing evidence covered
  927 passing Vitest tests, a successful build and 89 passing Chromium
  tests. No redundant ZIP archive, source snapshot or duplicate diff
  was required.
- **Evidence:** Glimt local review, “Identity and validation,” “Glimt
  assessment” and “Existing evidence and targeted checks.”
- **Potential follow-up:** Retain as qualitative evidence for subsequent
  pilot evaluation.

### PF-004 — Verification evidence reuse

- **Classification:** Positive experience
- **Status:** Recorded
- **Observation and impact:** The reported Vitest check execution took
  4.93 seconds; the reported reuse run took 26 milliseconds. The
  implementation report says a temporary untracked file made existing
  evidence `STALE` and that removing the file restored `REUSABLE` status.
- **Evidence:** The Glimt local review corroborates the timings from
  retained manifests and checked the reuse reference and logs. The
  temporary transition was implementation-reported and was not
  independently verified; no probe output was retained.
- **Potential follow-up:** Retain as a single pilot measurement for
  comparison with future observations. It does not support a general
  performance or token-saving claim.
