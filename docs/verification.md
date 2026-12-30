# Project verification

## Configuration and validation

Create `anslag.yaml` at the Git working-tree root. Run Anslag there or in a
subdirectory. For example:

```yaml
version: 1
inputs:
  files: [.env.test]
  environment: [GOFLAGS, GOOS, GOARCH, GOTOOLCHAIN, CGO_ENABLED]
verification:
  - id: build
    command: go
    args: ["build", "./..."]
    reuse: true
  - id: race
    command: go
    args: ["test", "-race", "./..."]
    timeout: 300
    reuse: false
```

`version` must be the integer `1`. `verification` is a non-empty list in
execution order. Each entry has a unique string `id` containing only lowercase
ASCII letters, digits, hyphens and underscores; a non-blank string `command`
identifying an executable; an optional list of strings `args` (default `[]`);
an optional positive integer `timeout` in seconds (default `120`, bounded
by what a Go duration can represent), and an optional boolean `reuse`
(default `false`, use unquoted `true` or `false`). The optional `inputs`
mapping declares project files and environment variable names for reuse.
See the [input rules](evidence.md#project-inputs). Use decimal integers and quote values
that YAML would otherwise interpret as numbers or booleans. Nulls, duplicate
keys, unknown fields, aliases, anchors, merge keys and multiple documents
are rejected. Anslag reads a file of up to 1 MiB. A configuration symlink must
resolve to a regular file within the repository. The entire document is
validated before approval or execution, including when selecting `--only`.

The YAML organisation's maintained `go.yaml.in/yaml/v4` v4.0.0 (Go 1.18
minimum, no runtime module dependencies of its own) provides typed syntax
nodes so Anslag can reject implicit string conversions and duplicate keys.
The YAML organisation's v3 API only receives security fixes; `goccy/go-yaml`
is another maintained option, but v4 supplies the needed strict validation
primitives without a separate framework. Go-yaml is covered by Apache-2.0
and retains the original MIT terms for portions ported from libyaml.
Future binary distributions must ship Anslag's own [MIT licence](../LICENSE)
and go-yaml's [Apache-2.0 licence](../third_party/go-yaml/LICENSE),
[NOTICE](../third_party/go-yaml/NOTICE), and
[libyaml MIT terms](../third_party/go-yaml/LICENSE-MIT).

## Authorisation

Use `anslag trust` to inspect and approve the complete configuration. Anslag
displays the canonical repository root, exact checksum, commands, arguments
and timeouts. Respond `y` or `yes` to record approval; Enter, EOF and any
other response reject it. Interactive `verify` prompts in the same way when
trust is absent or outdated. Approval requires terminal input and diagnostics.
Redirected input or JSON mode never triggers an approval prompt.

- `anslag trust --list [--json]` shows stored authorisations without needing
  Git or executing commands. Listing describes the recorded hashes, not the
  current validity of other repositories' configurations.
- `anslag trust --revoke [--json]` removes trust for the current working tree
  even if its configuration is missing or invalid.
- With no valid authorisation, non-interactive `verify` returns `2`. Use
  `anslag verify --trust-once` for explicit approval of the current validated
  configuration for one invocation. It does not read or change persistent
  trust. `--only <id>` may be combined with it and with `--json`. Use
  `--only=<id>` for an ID that starts with `--`.

The user-local store is `$XDG_CONFIG_HOME/anslag/trust.json` (default
`~/.config/anslag/trust.json`) on Linux and `%AppData%\anslag\trust.json` on
Windows. A record binds the canonical absolute repository root, the SHA-256
checksum of the exact file bytes, and the UTC authorisation time. Comment-only
changes invalidate trust too. If the file changes or becomes unreadable during
approval or preparation, Anslag asks the user to review it again. The runner
uses the validated in-memory configuration displayed for approval.

Anslag manages the store; do not edit it as project configuration. A missing
or invalid record never grants approval. Updates use an exclusive lock,
a synced temporary file and replacement of the previous file. A safe
recovery from stale `trust.lock` or `trust.json.pending` files after a crash is
to remove them only after confirming that no trust update is running. Anslag
uses private directory and file permissions where supported. On Linux, both
the Anslag-specific directory and `trust.json` must belong to the effective
user. An ownership mismatch makes trust unavailable; Anslag leaves the record
untouched. Check the user configuration path and ownership before trying again.
Windows uses the user profile's filesystem access controls.

**Authorisation is not a sandbox.** Commands inherit the user environment and
permissions and may execute changed project code even when `anslag.yaml` is
unchanged. Review the project before granting authority. Development assistants
may use valid existing authorisations. They need explicit user authority to
grant or expand trust, including when using `--trust-once`.

## Execution and logs

Anslag processes checks sequentially. An authorised check with `reuse: true`
can use intact evidence from its [current execution reference](evidence.md#current-execution-references)
for the same project and executable state. `--force`
(also with `--only <id>`) bypasses Anslag reuse. Caches in project tools
continue to operate. Executed checks run from the repository root with the executable and
arguments passed separately and no implicit shell. Bare executable names use
`PATH`; explicit relative paths are resolved from the repository root.
Windows batch files require an explicitly configured command interpreter.
Subprocess stdin is closed. Anslag does not interpret framework output.

Failures and timeouts do not stop later checks. Cancellation remains active
while Anslag captures output after the direct process exits; a cancelled
active check cannot report `PASS`, and remaining checks are `SKIPPED`. On
Linux, Anslag kills the command's process group on cancellation, timeout or
expiry of the one-second pipe drain limit. A process that deliberately
detaches from the group may survive. On Windows, Anslag terminates the
direct process; descendants may survive, and Job Objects are deferred.
Anslag closes inherited output pipes at the drain limit. Incomplete drain
is reported, even if the check's direct process exited nonzero.
This is process management for local verification, not isolation of project
commands.

| Result | Meaning |
| --- | --- |
| `PASS` | The command completed normally with exit code zero and completed output handling without cancellation or timeout |
| `FAIL` | Command completed normally with a non-zero exit code |
| `ERROR` | Executable missing, start error, abnormal termination, or incomplete output |
| `TIMEOUT` | The command exceeded its timeout |
| `CANCELLED` | The active command was interrupted by the user |
| `SKIPPED` | Cancellation prevented a selected command from starting |

`0` means every selected check passed. `1` means at least one selected check
did not pass (including an individual launch error), or the operation failed
technical validation. `2` means invocation, Git prerequisite, configuration,
selection or authorisation failed before execution. `3` means an internal
runner or output failure and takes precedence over command outcomes. A log
storage failure stops the run and reports the partial results; it never
produces success. A live-output failure alone does not stop later checks.
Incomplete live output is reported in the text summary and returns `3`,
or `1` if verification was cancelled and no other internal failure occurred.
Exit codes apply when the process can report a result; see
the [broken-pipe limitation](cli.md#json-schema-1).

Logs are in `review/anslag/evidence/<run-id>/<id>.stdout.log` and
`<id>.stderr.log`. A reused result uses the original run's log files. Long or Windows-reserved filenames use a safe alternate
name; results contain the actual references. Existing logs are never
overwritten and symlinked evidence directories are rejected. Anslag's
repository already ignores `review/`; configure an ignore rule before
verifying other projects if needed. Logs can contain sensitive command output
and can grow with the volume of that output. Compact mode reports only a
diagnostic excerpt of up to 10 lines and 2,000 characters, preferring stderr.
Verbose text presents live output on stderr on a best-effort basis, through a
bounded queue independent of log capture. A separate, short-lived output
process can be stopped if the destination stalls. The final verbose report
also has a bounded write, including when stdout and stderr share a pipe.
When both destinations are blocked, the process exits without waiting for a
reader; the authoritative logs remain available. Presentation failures alone
do not make evidence incomplete. ANS-04 F-06 is resolved: abnormal
termination with incomplete draining retains the termination diagnostic,
adds one drain warning, and marks the evidence incomplete.

Compact text distinguishes executed, reused and skipped checks. Verbose
output gives the execution reason or original run ID. **Reused runtime** is
the sum of original actual durations of reused checks. It is separate from
the duration of the current run. Underlying tool caching means it cannot
measure time saved.

## JSON results

The schema-1 envelope has `schema_version`, `command`, `ok` and either
`data`, `error`, or both when an unsuccessful operation can report results.
`error` has `exit_code` and `message`. No progress, prompt or raw stream data
is emitted in JSON mode.

An executed check may report `PASS` but have `evidence_complete: false` if
final validation found a changed or missing log. The run reports a
technical storage error and the result cannot be reused.

For verification, `data` contains `run_id`, `duration_ms`, `reused_runtime_ms`, `evidence_directory`,
`counts` (`selected`, `passed`, `failed`, `errors`, `timed_out`, `cancelled`,
`skipped`, `executed`, `reused`) and ordered `results`. Each result has
`id`, `outcome`, `execution` (`executed`, `reused`, or `skipped`),
`duration_ms`, `evidence_complete`, and applicable `source_run_id`,
`exit_code`, `message`, `diagnostic`, `stdout_log`, `stderr_log` and
`warnings`. Warnings at run and result level have a stable `code` and
human-readable `message`. With `--verbose`, `data` also has `working_directory`;
each result adds `check` (configured command, arguments, ID, timeout and
reuse setting) and, when considered, `reuse_decision`.

`evidence_directory` is relative to the repository root. For executed
results, join it to the log filename. For reused results, replace its final
`run_id` component with `source_run_id` before joining the log filename. Both
JSON modes use the same convention. A reused result's `duration_ms` is the
original actual duration. See the [evidence guide](evidence.md) for examples
and validity rules.
Results do not include checks excluded by `--only`.

`trust --list --json` returns `data.records` with each record's `root`,
`sha256` and `authorised_at`. `trust --revoke --json` returns `root` and
`trust_state`. See the [CLI contract](cli.md#json-schema-1) for status.
