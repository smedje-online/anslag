# MVP CLI contract

Lars Nysom approved this command surface, output and authorisation contract
on 2026-12-28. The [architecture](architecture.md) defines project
configuration and evidence validity. [ANS-02](../assignments/ANS-02.md)
records the assignment.

## Current implementation (ANS-03)

Anslag `0.1.0-dev` provides `anslag --help`, `version`, `status`, `trust`,
`verify` and `review`. Run `anslag <command> --help` for command options. Help, status
text and diagnostics are in English. Status reports configuration and
authorisation (ANS-04) and evidence availability (ANS-05).

### Options and outcomes

- `--help` returns help for the selected command, or general help at the top
  level. No arguments also returns general help. Help and version do not
  inspect Git.
- `--json` selects JSON for results, help and invocation errors. Options can
  appear before or after a command; repeated options have the same effect as
  one. Only the exact flag spellings are accepted.
- `--verbose` is valid for `status`, `verify` and `review`. Help takes precedence over executing
  a valid command; invalid arguments are still rejected with `--help`.
- Success returns `0`, including dirty working trees, unborn branches and
  detached HEAD. When Anslag cannot reliably determine status within its
  authorisation boundary, it returns a technical validation failure (`1`)
  with an actionable diagnostic and no clean/dirty result. A corrupt index,
  unavailable local objects and the unsupported configurations below are
  examples. Invalid arguments, missing Git and absence of a usable Git
  working tree return `2`. An invalid `anslag.yaml` also returns `2`, with the
  repository summary and validation error. A missing file is valid for
  `status`. Internal failures (for example inability to create temporary
  metadata) return `3`.

| Invocation | Status output |
| --- | --- |
| `anslag status` | Compact text with a short revision and only nonzero change types. A clean tree has no Changes section. |
| `anslag status --verbose` | Text with the root, full revision, individual changed paths, all change types and separate staging totals. |
| `anslag status --json` | JSON summary with the full revision and all counts, including zeros. |
| `anslag status --json --verbose` | The same JSON summary plus the root and individual change entries. |

### Repository status and counts

Repository identity is the basename of the local working-tree root. The root
is absolute and reported in both verbose modes; changed paths are
relative to that root, even when invoked in a subdirectory. No remote is used
for identity. The short revision is the first seven hex characters of HEAD,
for display only; it is not guaranteed to be unique. At an unborn branch there
is no revision. At detached HEAD there is no branch.

Each entry represents one Git status record, with two columns (`XY`): the
index relative to HEAD and the working tree relative to the index. `.` means
unchanged; `M`, `T`, `A`, `D`, `R` and `C` mean modified, type changed, added,
deleted, renamed and copied. `??` indicates an untracked path. Unmerged
records retain Git's conflict codes (`DD`, `AU`, `UD`, `UA`, `DU`, `AA`, `UU`)
and have the classification `unmerged` in both columns. A rename is one entry
with source and destination; if Git does not detect a rename, it reports the
underlying changes separately.

| Count | Records included |
| --- | --- |
| `staged` | Ordinary records with an index change |
| `unstaged` | Ordinary records with a working-tree change |
| `added` | Ordinary records with `A` in either column |
| `modified` | Ordinary records with `M` in either column |
| `deleted` | Ordinary records with `D` in either column |
| `renamed` | Ordinary records with `R` in either column |
| `copied` | Ordinary records with `C` in either column, when Git reports a copy |
| `type_changed` | Ordinary records with `T` in either column |
| `untracked` | `??` records; ignored files are excluded |
| `conflicts` | Unmerged records, excluded from the other counts |

Staging and change type are overlapping dimensions. Each record counts at
most once per category: `MM` counts once each as staged, unstaged and modified;
`AM` counts once each as staged, unstaged, added and modified. Do not sum the
counts to obtain a total; use the number of change entries in verbose JSON.
`clean` is true exactly when the change list is empty within this inspection's
scope. Git can represent an embedded untracked repository as a single
directory entry.

### JSON schema 1

Stdout contains one JSON object. The envelope contains `schema_version` (the
integer `1`), `command` (`version`, `status`, `trust`, `verify`, `review`, or `anslag`
when there is no selected command), and `ok` (boolean). A success includes
`data`. A failure includes `error` with `exit_code` (integer) and `message`
(English text), and also includes `data` when results are available.

```json
{"schema_version":1,"command":"version","ok":true,"data":{"version":"0.1.0-dev"}}
```

- Help returns `data.help` (text).
- Both status modes return `data.name` (string), `data.branch` (string or null
  for detached HEAD), `data.head` and `data.short_head` (strings or null before
  the first commit), `data.detached`, `data.clean` and
  `data.configuration_present` (booleans), and `data.counts` (all integer
  fields in the table).
- Both modes include `data.configuration_state` (`missing`, `invalid`, or
  `valid`) and `data.trust_state` (`not_applicable`, `untrusted`, `outdated`,
  `authorised`, or `unavailable`). An unavailable trust store does not
  prevent status inspection. An invalid configuration gives both `data`
  and `error` with `ok: false`.
- Only verbose JSON adds `data.root` (string), `data.changes` (an array,
  empty for a clean tree), and `data.trust_error` if the store is unavailable.
- A valid configuration adds `data.evidence` with `selected` and `reusable`
  counts in both modes. Verbose mode adds ordered `checks` with `id`,
  `classification`, `reason`, and when relevant `source_run_id` or `warning`.
  Without applicable evidence, status does not fingerprint file contents.
  See [classification precedence](evidence.md#status-classifications).
- Each change has `path`, `code` (the two-character Git status code), `index`,
  and `worktree`. Column classifications are `unchanged`, `modified`,
  `type_changed`, `added`, `deleted`, `renamed`, `copied`, `unmerged`,
  or `untracked`. Rename/copy entries also have `original_path`. On filesystems
  that allow invalid UTF-8 bytes, JSON replaces those bytes in the readable
  path; the optional `path_base64` or `original_path_base64` provides the
  exact original bytes using standard Base64. Human verbose output quotes
  file paths and escapes control characters.

```json
{"schema_version":1,"command":"status","ok":false,"error":{"exit_code":2,"message":"Run anslag status from a Git working tree."}}
```

The exit code is also returned to the calling process. Text errors go to
stderr; JSON-mode command errors are part of the JSON result. When a write to
stdout returns an error, Anslag returns `3` with a stderr diagnostic where
possible. A broken pipe can instead terminate the process before Anslag can
return a CLI exit code or complete the JSON output; on Linux this can occur
through `SIGPIPE`.

### Inspection safeguards and limitations

Git's [`status --porcelain=v2 -z`](https://git-scm.com/docs/git-status) is
machine-readable, but porcelain output does not prevent command execution.
Index refresh can invoke a configured fsmonitor or clean/process filter;
submodule status can start another Git status in a different configuration
scope. A partial clone may fetch objects via a transport helper. ANS-03 uses
these safeguards:

- Launch the installed Git directly with explicit arguments and no pager.
  Discover the working tree and read refs and selected config with Git's
  metadata commands under its normal ownership checks, from the original
  invocation directory. An external `core.worktree` does not change the
  repository used for metadata, even if the target has its own `.git`.
  Inherited `GIT_*` overrides are removed; the normal system and user settings
  for discovery still apply. Use a trusted Git installation on `PATH`.
- Run the actual status scan with private, temporary Git metadata outside
  the inspected worktree. Copy the index (including split-index bases) and
  local ignore/attribute files as data. Use the real working tree and local
  object store. The scan receives only allowlisted settings for built-in
  file comparison and ignore/attribute lookup. It has no repository, user
  or system executable configuration, no repository hooks, and fsmonitor
  and the untracked cache are disabled. Configuration changes after discovery
  cannot introduce a filter into the scan.
- Suppress optional index writes, Git replacement refs, lazy fetching,
  interactive credential prompts and Git transport protocols. Raw Git
  diagnostics and remote URLs are omitted from results. Inspection fails if
  required data is unavailable locally. Git 2.43 is the supported minimum:
  the discovery code uses `show-ref --exists` to distinguish a missing branch
  from a failed lookup, and the safeguards were tested with Git 2.43.

### Supported Git configurations

- Ordinary full checkouts and linked worktrees are supported, including
  invocation from subdirectories. An external `core.worktree` is supported
  when Git can discover the repository from the invocation directory and
  identify the configured worktree.
- Sparse checkout is unsupported with either an ordinary or a sparse index.
  Anslag also rejects `skip-worktree` entries and `assume-unchanged` entries,
  which can hide worktree changes even in a full checkout.
- Built-in conversions, such as line ending handling, still apply. Anslag
  reads filter configuration without loading it into the scan and asks Git for
  the effective attributes of tracked paths. An existing regular tracked file
  with an applicable clean or process driver, or a required driver, causes an
  inspection failure. Anslag rejects these paths even when cached Git stat
  data might let a normal status skip conversion. Unused drivers,
  attributes on untracked or deleted files, and optional smudge-only drivers
  do not prevent inspection. Driver names `set` and `unset` may conservatively
  be treated as applicable when Git reports the corresponding boolean
  attribute value, which is indistinguishable from that literal name.
- Submodule gitlink revisions and staged changes are visible; modified and
  untracked content inside submodules is excluded. Run `anslag status` inside
  a submodule to inspect it directly.

The files, refs and index are not read as one atomic snapshot; retry if
another process was changing the repository during inspection. Compact modes
omit detail from the output but still enumerate index entries and collect all
changed paths in memory. Repositories with many entries may therefore take
longer and use more memory even in compact mode. The safeguards constrain
how Anslag invokes Git; they are not an OS sandbox for an untrusted Git
executable or a hostile filesystem.

## Verification and trust

`anslag verify` executes authorised checks or reuses qualifying evidence
when the check opts in and its [current reference](evidence.md#current-execution-references)
validates. It does not search older runs. Use `--force` to bypass reuse, or combine it with
`--only <id>` to force one check. `--trust-once`, `--verbose` and `--json`
remain available.
`anslag trust` grants persistent authority interactively; `trust --list` and
`trust --revoke` also support `--json`. See the [verification guide](verification.md)
for configuration, interactions, reporting and log details.

## Command overview

| Invocation | Responsibility |
| --- | --- |
| `anslag --help` / `anslag <command> --help` | Show general or command-specific help. |
| `anslag version` | Report the Anslag version. |
| `anslag status` | Inspect the repository, configuration and authorisation. Works without `anslag.yaml`. |
| `anslag trust` | Review and approve the current configuration interactively. |
| `anslag trust --list` | List stored authorisations. |
| `anslag trust --revoke` | Remove authorisation for the current repository. |
| `anslag verify` | Execute or reuse authorised checks in configuration order. |
| `anslag verify --only <id>` | Verify only the selected check. |
| `anslag verify --force` | Execute selected checks, bypassing Anslag evidence reuse. |
| `anslag verify --trust-once` | Explicitly authorise the current configuration for one invocation. |
| `anslag review --base <ref>` | Prepare local review material with available evidence. |
| `anslag review --base <ref> --verify` | Also perform verification with existing authorisation. |
| `anslag review --base <ref> --id <id>` | Publish the next revision of a named review series. |
| `anslag review --validate <id>` | Validate material and compare the candidate to the current working tree. |
| `anslag review --show <id>` | Read a recorded review summary as historical information. |

### Future MVP commands

The commands below are planned, not implemented.

| Invocation | Responsibility |
| --- | --- |
| `anslag export --base <ref>` | Create a standalone review package without executing verification commands. |

### Baseline comparison

For review and export, `--base <ref>` resolves the explicitly supplied Git
revision to a commit and compares it directly against the current working tree.
Include committed changes since that baseline, staged changes, unstaged changes,
new non-ignored files and deleted files. Record the full resolved baseline
commit SHA. The MVP does not automatically substitute a merge-base comparison.

## Local review preparation

```sh
anslag review --base main --id ANS-06 --assignment assignments/ANS-06.md
anslag review --validate ANS-06
anslag review --show ANS-06 --verbose
```

Keep `review/` ignored. Each delivery gets its own directory under
`review/anslag/reviews/` containing `manifest.json`, `manifest.sha256`,
`summary.md`, `changes.json` and `complete.diff`. The review manifest has its
own schema version and binds the candidate revision, working-tree identity,
Git tree ID, evidence, assignments and material checksums. `changes.json`
lists paths, change classifications and line counts, with binary paths
counted separately. Renames are shown as deletion and addition for exact
patch replay. Verbose output includes details and references; use the
artifacts for patches and logs.

- Use `--assignment` once per file. Supply repository-root-relative paths
  even from a subdirectory. Assignment paths must name regular files and
  cannot traverse links, Git metadata or generated Anslag storage. The
  manifest retains paths and checksums; it does not embed their contents.
- With `--id`, the first delivery pins the resolved baseline at `R0`. For
  later deliveries, reuse the original argument or the pinned commit SHA.
  The original argument still selects the pinned SHA after a branch moves.
  A different argument is accepted only if it resolves to the same commit.
  Use a new series for a different baseline. Series names are case
  insensitive; use up to 64 ASCII letters, digits, hyphens or underscores,
  starting with a letter or digit. The `review-` prefix reserves exact IDs.
- Each `R1` and later also has `incremental.diff` from the preceding
  published candidate. `complete.diff` always starts from the pinned
  baseline. The candidate uses the final bytes on disk; if index and disk
  differ at the same path, the patch shows the final working-tree content.
  An ignored local replacement of a staged deletion stays out of the
  patch, even if its bytes are identical to the deleted file. The
  independent fingerprint still includes staged content, index identity
  and the contents of HEAD paths that checks could read. CRLF and binary
  file bytes are preserved; the patch is not
  normalised through filters or text converters. Git's mode and symlink
  settings determine the representable checkout modes.
- `--show` and `--validate` accept a series name (latest published revision
  in `review/anslag/reviews/series.json`) or a full exact review ID. Finalised
  exact IDs remain accessible if series authority is missing or damaged.
  Anslag refuses to reinitialise a series in that condition or use a
  rolled-back registry when an immutable successor reservation exists.
  `--show` reads
  the recorded, checksummed summary; verbose mode also verifies the change
  list against the recorded patches and requires their local Git sources.
  Neither inspects the current candidate or checks the referenced evidence.
  `--validate` checks
  the candidate, assignments, patches and pinned verification references
  and replays the patches against their recorded source trees, checking
  the change inventory against the reconstructed Git changes. Candidate
  changes and integrity failures return `1`. Validation never runs project
  checks; `<id>` still resolves after the candidate changes.
- Ordinary preparation observes available verification evidence without
  executing checks. Add `--verify` to execute or reuse all configured checks
  with existing authorisation. It never prompts for or records trust, and
  does not accept `--trust-once`. See [review evidence](evidence.md#review-evidence).
- `--json` uses the common envelope. `data.mode` is `prepare`, `validate` or
  `historical`; `data.review` is the compact recorded summary. Verbose mode
  replaces it with `data.manifest` and adds `data.paths`. Validation reports
  its current evidence observation, when available, in `data.verification`,
  separate from the recorded summary. Neither mode includes patch bodies,
  logs or assignment contents.

Review uses the same protected Git discovery and index inspection as status.
Where a reliable content identity cannot be determined (for example
unmerged entries, submodule entries in HEAD or the index, sparse checkouts,
unsupported filters or paths that traverse symlink parents), preparation
fails explicitly. The baseline and objects must be available locally.
Capture and validation are observations of a live checkout, not filesystem
snapshots; retry if another process is updating source, refs or index.
One publisher may use review storage at a time; retry after a contention
diagnostic. Checksums protect against damage and inconsistency; they are
not signatures or proof of product acceptance.

## Output

Common options: `--json`, `--verbose` and `--help`. Default output is compact
and human-readable. `--json` produces versioned machine-readable output.
Distinguish executed verification results from reused results. Detailed
logs remain available separately.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Successful operation. |
| 1 | Verification or technical validation failure. |
| 2 | Invalid invocation, configuration or missing prerequisite. |
| 3 | Internal Anslag error. |

A successful operation never constitutes product acceptance.

Ordinary `review` and `export` may proceed with missing, stale, incomplete or failed
verification evidence. Clearly disclose these conditions in both
human-readable and machine-readable output. Successful review preparation or
export returns `0` even when the material documents unsuccessful verification.
Compromised evidence integrity is a technical validation failure and returns
`1`. If `review --verify` executes a failing verification, return `1` and
still prepare review material where technically possible.

## Authorisation

Read-only repository inspection, diff generation and local evidence creation
under `review/` are permitted. Verification command execution requires
authorisation. Missing execution authorisation is a missing prerequisite and
returns `2`. Export requires explicit invocation. Direct source modification,
staging, committing, pushing, merging and releasing are outside the MVP.
Product acceptance is never an automated responsibility.

Repository inspection and diff generation must not inadvertently execute
repository-controlled commands outside the authorisation boundary.

Use persistent local authorisation for project configuration. Store trust
decisions outside the repository and bind them to the repository location
and configuration checksum. Changes to the configuration invalidate its trust.
Support explicit revocation and explicit non-interactive CI authorisation.
Never silently grant trust or use repository-controlled configuration as proof
of authorisation.

Trusted commands may execute changed project code even when the configuration
is unchanged. Configuration trust is not a sandbox.

## Open implementation details

- Reporting, option combinations and packaging for standalone export.
