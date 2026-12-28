# MVP CLI contract

Lars Nysom approved this command surface, output and authorisation contract
on 2026-12-28. The [architecture](architecture.md) defines project
configuration and evidence validity. [ANS-02](../assignments/ANS-02.md)
records the assignment.

## Commands

| Invocation | Responsibility |
| --- | --- |
| `anslag status` | Inspect repository state and available evidence. Works without `anslag.yaml`. |
| `anslag verify` | Perform the required checks, automatically reusing [successful, valid results](architecture.md#evidence-and-reuse) and executing checks when no reusable result is available and execution is authorised. |
| `anslag verify --force` | Re-execute the required checks, bypassing evidence reuse. |
| `anslag verify --only <id>` | Verify only the check identified by `<id>`, applying the normal evidence reuse and execution rules. |
| `anslag review --base <ref>` | Prepare review material against `<ref>` using existing evidence, without executing verification commands. |
| `anslag review --base <ref> --verify` | Also perform the required verification, applying the same evidence reuse and execution rules as `verify`. |
| `anslag export --base <ref>` | Create a standalone review package against `<ref>`. This invocation does not request verification command execution. |
| `anslag version` | Report the Anslag version. |

### Baseline comparison

For review and export, `--base <ref>` resolves the explicitly supplied Git
revision to a commit and compares it directly against the current working tree.
Include committed changes since that baseline, staged changes, unstaged changes,
new non-ignored files and deleted files. Record the full resolved baseline
commit SHA. The MVP does not automatically substitute a merge-base comparison.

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

Ordinary `review` and `export` may proceed with missing, stale or failed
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

- Trust storage format, how trust is explicitly granted, the revocation
  command and the mechanism for explicit non-interactive CI authorisation.
- JSON schema and versioning details, verbose output and handling of option
  combinations not shown in the approved command surface.
- Exact contents and formats of review material and standalone export packages.
