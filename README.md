# Anslag

Anslag is an independent open source project under Smedje. It aims to provide
deterministic automation for AI-assisted software development. Its goal is to
reduce development time, AI token consumption, repetitive administrative
work and manual coordination while preserving reproducibility, traceability
and independent review.

The name comes from traditional blacksmithing: a master smith uses a small
hammer to indicate where a striker should deliver a heavier blow.

Anslag provides a CLI for Linux and Windows with read-only Git working-tree
status, authorised verification, automatic reuse of eligible project checks
with intact local evidence, and local preparation of review material.

## Build and try it

Use Go 1.26 or newer. The module declares Go 1.26 to support the older of the
two maintained Go release lines available when the minimum was selected.
ANS-04 was verified with Go 1.27.5. Repository commands require Git 2.43 or
newer on `PATH`; help, version and `trust --list` work without Git. From this
checkout, build into the ignored `review/` directory:

```sh
mkdir -p review/bin
go build -o review/bin/anslag ./cmd/anslag
./review/bin/anslag --help
./review/bin/anslag version --json
./review/bin/anslag status
./review/bin/anslag status --verbose
./review/bin/anslag status --json
./review/bin/anslag status --json --verbose
```

On Windows, run `New-Item -ItemType Directory -Force review/bin` in PowerShell,
use `go build -o review/bin/anslag.exe ./cmd/anslag`, and run
`.\review\bin\anslag.exe`. Use the absolute executable path when
running it from another repository. `status` works without `anslag.yaml`.
The default text and JSON are summaries; add `--verbose` for the root and
individual changed paths.

## Verify Anslag

Review the commands in [anslag.yaml](anslag.yaml) before authorising them.
To run the three portable checks once, without changing your trust store:

```sh
./review/bin/anslag verify --trust-once
```

For regular use, `anslag trust` displays all commands and asks for explicit
confirmation. `anslag verify` then verifies the configuration while that
authorisation is valid. Add `--only test` to select one check, `--force` to
bypass Anslag reuse, `--verbose` for live output and decision details, or
`--json` for machine-readable results. See the [verification guide](docs/verification.md)
for configuration and trust and the [evidence guide](docs/evidence.md) for
reuse eligibility and limitations.

For development, prefer the existing authorised `anslag status` and
`anslag verify` workflow. Use manual checks as a fallback or for targeted
coverage:

```sh
gofmt -w cmd internal
go build ./...
go test ./...
go vet ./...
go test -race ./...  # Where the platform and C toolchain support the race detector.
git diff --check
```

Git is required to exercise the repository integration tests. See
[current CLI behaviour](docs/cli.md#current-implementation-ans-03) for output,
inspection safeguards and limitations.

## Prepare material for independent review

```sh
./review/bin/anslag review --base main --id ANS-06 --assignment assignments/ANS-06.md
./review/bin/anslag review --validate ANS-06
```

Share the exact review ID, baseline and artifact location with a reviewer
who has repository access. Use `review --show <id>` for a historical summary
or `--validate <id>` to check the material against the current candidate.
The [review CLI guide](docs/cli.md#local-review-preparation) describes pinned
baselines, revisions, evidence and `--verify`.

### Local review artifact isolation

Before generating Go diagnostic sources under `review/`, establish a
separate local module in a fresh checkout. From the repository root:

```sh
mkdir -p review
if [ ! -e review/go.mod ]; then
    printf 'module anslag-local-review\n\ngo 1.26.0\n' > review/go.mod
fi
```

On Windows, create `review` if needed and save the same two lines in
`review/go.mod` if it is absent. Git ignores `review/`, but Go's `./...`
package discovery follows module boundaries. This local module keeps
review probes out of the main build, test and vet. Use underscore-prefixed
directories for future standalone Go diagnostics. The `review/anslag/`
directory is reserved for Anslag-generated evidence and other artifacts.

- [Project foundation](docs/project-foundation.md) — approved project principles and pilot proposal
- [MVP architecture](docs/architecture.md) — application structure, configuration and evidence
- [MVP CLI contract](docs/cli.md) — commands, output, exit codes and authorisation
- [Project status](STATUS.md) — current work and next action
- [Development instructions](AGENTS.md) — how to start work in this repository
- [MIT license](LICENSE)
