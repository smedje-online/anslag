# Verification evidence and reuse

`anslag status --verbose` explains evidence availability without executing
checks or writing evidence, keys or authorisations. `anslag verify` requires
current authorisation even if every selected check can be reused. Opt each
check in with `reuse: true` in [anslag.yaml](verification.md#configuration-and-validation).
Use `anslag verify --force` or `anslag verify --only build --force` to
execute again. Anslag's flag leaves the underlying tool's caches in use.

## Evidence lifecycle

A verification run gets a new directory under `review/anslag/evidence/`,
even when all its checks are reused. Keep `review/` ignored. No automatic
retention or cleanup is performed.

The independently versioned `manifest.json` (`schema_version: 1`) records
the run ID, Anslag version, start and completion times, duration, ordered
check IDs, before and after identities, consistency, warnings and results.
Each result records the configured command, arguments, executable identity,
outcome, execution kind, applicable process and duration information, log
names, sizes and checksums, completeness and reuse eligibility. Reused
entries reference the original actual execution by `source_run_id`; its
original log basenames still apply. They do not form chains or copy logs.
Look in the original manifest for details of the original process.
Before finalisation, Anslag streams retained executed logs to check both
size and checksum. Mixed runs also revalidate referenced originals after
project commands finish, since commands can modify the evidence directory.
An actual outcome is retained if its logs were damaged; the evidence is
incomplete and the invocation reports a storage or integrity error.

The manifest and its separate `manifest.sha256` (lowercase hexadecimal
SHA-256 of the exact JSON file bytes, plus a newline) are written after
authoritative capture finishes. Temporary files are synced and renamed
within the run directory, with the checksum published last as the commit
marker. A reader requires both files and validates their relationship;
interrupted publication and pending files do not qualify. Earlier
manifests and log-only runs remain available for inspection.

## Current execution references

`review/anslag/current.json` is the only file that selects reuse candidates.
Schema version 1 maps check IDs to actual run IDs under `checks`.
Anslag validates both the reference file and the referenced manifests,
including rejection of duplicate JSON keys. A reference must identify an
actual execution of the named check. Current manifests record
`reference_schema_version: 1`; evidence written before current references
was introduced is not eligible. Missing references are never reconstructed
from historical directories. After an upgrade, execute each check before
expecting to reuse it.

Verification holds an exclusive local filesystem lock. Before starting a
check, it removes any previous reference for that check and commits the
removal. After publishing the new manifest and checksum, it atomically
publishes the new reference. It preserves references for other checks and
never updates a reference for a reused result. An unsuccessful, cancelled
or incomplete actual result cannot expose an older PASS. An interrupted
publication leaves started checks without usable references; staged files
are ignored. If the reference file is invalid, an authorised execution can
replace it starting from an empty map rather than salvaging any entries.

Status reads references under a shared lock without creating any files. It
reports `UNKNOWN` when it cannot inspect them safely during verification.
A second writer can retry when the lock is free. When relying on reuse, use
writers that implement this protocol; older executables do not maintain
current references. Do not edit or restore a reference file from a backup:
the checks do not authenticate a replacement as the latest execution.

## What identifies a verification

The working tree uses the canonical local root and full Git revision.
[Protected Git inspection](cli.md#inspection-safeguards-and-limitations)
discovers paths in HEAD and the index, their staged modes and blobs, and
non-ignored untracked paths. Anslag hashes regular files' actual contents
and symlink targets with SHA-256, including tracked paths Git reports as
unchanged. Index identity and changed staged blobs are recorded separately
from worktree content and modes. Deleted and renamed paths are represented
by their membership and contents in those views. Identity is ordered and
length-framed; timestamps do not contribute. Untracked evidence and
generated reference files are excluded even without an ignore rule.
Ignored build and dependency directories are not recursively hashed. The
manifest identifies the fingerprint
algorithm; the [superseded algorithm](architecture.md#working-tree-identity-decision)
cannot qualify for reuse.

When a path in HEAD is staged for deletion, its ignored local replacement
stays out of review patches. The verification fingerprint still includes
those local bytes because authorised checks can read them. Changing the
replacement can make evidence stale even when the review patch is unchanged.
ANS-06-R1 does not change the fingerprint algorithm or invalidate unaffected
evidence.

Identity observation rejects symlink parents before reading any observed
path, including a HEAD path staged for deletion. This prevents using
verification identity obtained through an unsupported directory link;
the fingerprint for supported paths is unchanged.

`status` preserves ordinary Git status semantics. It only computes content
identity when there is authorisation, a reuse-enabled check and evidence
requiring applicability evaluation. It still reports a Git-clean tree when
Git's own comparison says clean, even if raw content does not match the
evidence.

Branch is recorded; equivalence is based on revision and tree identity.
No full revision, an unsupported Git checkout, inaccessible files or
submodule entries can prevent identification. Submodule internals are
outside the worktree scan. A non-file untracked entry (such as an
embedded repository shown as a directory) also prevents a fingerprint.
Where the normal execution prerequisites still hold, authorised commands
can execute and retain evidence without a reusable identity. Status keeps
its existing technical-failure behaviour for unreliable Git inspection.

The exact `anslag.yaml` checksum, command ID, command and arguments, OS,
architecture, Anslag version and executable participate. Anslag records
both the absolute launch path selected for the command and its resolved
target, and hashes the executable bytes. It preserves the launch alias
for execution (some executables use their invoked name). Anslag does not
run extra version commands or fingerprint the executable's interpreters,
linked libraries, or dynamically selected toolchain automatically.

Before-and-after checks also compare declared inputs and executable identity.
They are **not an atomic filesystem or process snapshot**. Temporary changes
that are reversed between observations may go undetected. Avoid concurrent
project changes during verification. When the observed tree or inputs change,
Anslag preserves actual outcomes and reports the change. It does not mark
those results reusable. A reused check that cannot be applied to the final
state is reported as an error; run verification again on the final state.

## Project inputs

`inputs.files` takes exact repository-relative, slash-separated file paths
using normalized components (no absolute paths, `..`, `.` components or
empty components). Backslashes and colons are excluded. Entries refer to
regular readable files, including ignored ones. Relative symlinks are
allowed if resolution stays inside the repository, including links in
parent directories. Absolute symlinks, escaping links, directories and
globs are not supported. Anslag fingerprints the declared path, resolved
relative path, file mode and content. Unavailable inputs block reuse;
they do not prevent authorised execution.

`inputs.environment` takes portable variable names such as `GOFLAGS`. Only
these variables' values enter the environment fingerprint. Anslag uses an
aggregate HMAC-SHA-256 keyed by a locally generated private key, including a
presence marker to distinguish absent from empty. It does not expose raw
values or individual value digests. The key stays outside the repository and
evidence in the user-local Anslag configuration directory (beside
`trust.json`, in `evidence.key`). Verify can provision a missing key; status
does not. Linux enforces private permissions and effective-user ownership;
Windows relies on user profile filesystem access controls. Missing,
unreadable or replaced protection material prevents reuse of associated
evidence. Configured commands still control their own logging, and their
stdout and stderr may contain sensitive data.

Explicit inputs apply to all checks. The project is responsible for
identifying relevant ignored inputs, dependency state, toolchains,
environment and external services. Anslag cannot infer them from the
stack, lockfiles, dependency directories or services. Opt out when the
relevant state cannot reliably be declared or kept stable.

## Integrity, completeness and applicability

- **Integrity:** Anslag checks the manifest checksum and validates the
  selected original logs' paths, types, sizes and checksums before reuse.
  Evidence directory links and linked log or manifest files are rejected.
  Checksums detect damaged or inconsistent evidence. They do not establish
  authenticity against an actor who can replace both data and checksums.
- **Semantic consistency:** A matching checksum is not enough. Anslag
  validates execution and process outcomes, exit and log metadata,
  completeness warnings, reuse flags, and references. In an applicable
  manifest the recorded check must match the current definition bound to
  the same configuration checksum. Contradictions block reuse.
- **Completeness:** Both expected authoritative logs and required execution
  metadata must be available. Interrupted capture, drain timeout and log
  write or close errors make evidence incomplete. A failed or signalled
  process can still have complete output. A failure to present live output
  alone does not affect completeness. Warnings have machine-readable
  codes, including `OUTPUT_DRAIN_INCOMPLETE`, `LOG_STORAGE_FAILED` and
  `EXECUTION_METADATA_INCOMPLETE`.
- **Applicability:** For an opted-in check, Anslag requires an equivalent
  state, current authority and complete, intact evidence from the latest
  actual execution named by the current reference. Only `PASS` qualifies.
  If a project moves from state A to B and back to A, the reference is still
  for the execution in B, so the check executes again. A reuse attempt
  that became inapplicable does not replace a sound original.

Unreferenced history is not opened or ordered. Damaged or future-dated
historical directories do not block reuse. A missing or damaged referenced
run requires fresh execution rather than a search for another PASS.
There is no expiry.

Missing, stale, incomplete and invalid evidence cause execution if otherwise
authorised. Missing referenced artifacts and integrity mismatches are
reported with stable warnings. Damaged evidence is left in place; a
fresh execution creates a new run.

### Review evidence

Ordinary [review preparation](cli.md#local-review-preparation) observes the
current actual execution for each configured check, including checks that
did not opt into reuse. Reading available evidence does not require
execution authority. `review --verify` uses the existing verify pipeline
and records the results of that invocation, including any reused checks
and their original executions. Logs remain in their evidence directories.

The review records outcome, execution kind, applicability, completeness and
integrity separately. Missing evidence, unobservable current references
during verification, stale state, incomplete capture and unsuccessful
outcomes are disclosed. These do not alone cause ordinary preparation or
validation to fail. A referenced run with no publication checksum is
incomplete; a manifest or log previously bound by a review that is later
missing or damaged is an integrity failure. An invalid current map prevents
ordinary preparation; a fresh authorised verification can establish new
references. Unrelated historical runs are not searched. A failing
`review --verify` returns `1`, with review material when it can be safely
prepared.

Validation uses the exact run IDs and recorded manifest checksums, including
original executions for reused results. It validates their logs and
reassesses applicability without running checks. Changes to `current.json`
do not change these references, and a damaged historical delivery is not
repaired by subsequently running verification. `--show` presents the
recorded observation without validating current source or evidence.

### Status classifications

The following precedence applies per check:

1. `DISABLED` if the check does not opt in. `UNKNOWN` if authority, current
   state, executable identity or evidence storage cannot be established.
2. No current reference is `MISSING`. An invalid reference file, a missing
   referenced run, or a contradictory manifest is `INVALID`. An
   unpublished referenced manifest is `INCOMPLETE`.
3. If the referenced execution is for a different state or predates the
   reference model, it is `STALE`.
4. The latest applicable unsuccessful execution is `FAILED`. An applicable
   success whose evidence or captured state is incomplete is `INCOMPLETE`.
   An otherwise qualifying success with missing or damaged logs is
   `INVALID`. A qualifying success whose original logs validate is
   `REUSABLE`. Anslag does not read logs for already-disqualified executions.

## Reporting

For example, a reused JSON result can include:

```json
{
  "id": "build",
  "outcome": "PASS",
  "execution": "reused",
  "source_run_id": "20261229T081500.000000000Z-abcdefghijklmnopqrstuvwxyz",
  "evidence_complete": true,
  "stdout_log": "build.stdout.log",
  "stderr_log": "build.stderr.log"
}
```

In text, **Reused runtime** adds the recorded durations of the original
executions. It is separate from the current run's duration and is not
measured time saved. The [verification guide](verification.md#json-results)
describes the full CLI JSON result and log reference convention.
