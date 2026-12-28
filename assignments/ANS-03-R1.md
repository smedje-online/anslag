# ANS-03-R1 — Product Owner Feedback

The Product Owner has manually evaluated the ANS-03
implementation in both Anslag and Glimt.

Apply the following five product refinements before
independent review.

Preserve this assignment as assignments/ANS-03-R1.md.
Do not modify the original ANS-03 assignment.

## R1-01 — CLI language

Use English consistently throughout the CLI, including:

- Help text.
- Status output.
- Error messages.
- Diagnostic messages.

Do not introduce internationalisation infrastructure.

## R1-02 — Compact default output

Omit zero-valued change categories from default
human-readable status output.

Omit the entire Changes section for clean working trees.

Illustrative clean output:

    Repository     glimt
    Branch         main
    Revision       24960c7
    Working tree   clean
    Configuration  not found

Illustrative dirty output:

    Repository     anslag
    Branch         feature/ans-03-cli-foundation
    Revision       871a609
    Working tree   dirty

    Changes
      Modified     3
      Untracked    12

    Configuration  not found

Ensure all supported change types remain representable,
including staged additions.

## R1-03 — Change classification

Separate change types from staging information in
verbose human-readable output.

Illustrative structure:

    Changes
      Modified     3
      Deleted      0
      Untracked    12
      Renamed      0
      Conflicts    0

    Staging
      Staged       0
      Unstaged     3

Retain accurate classification of files with simultaneous
staged and unstaged changes.

Document overlapping counting dimensions.

## R1-04 — Compact JSON

Support four distinct output modes:

    anslag status
    anslag status --verbose
    anslag status --json
    anslag status --json --verbose

Default JSON must retain repository identity, branch,
full revision, detached state, cleanliness, aggregate
counts and configuration presence.

Omit individual file entries and repository root paths
from default JSON.

Verbose JSON must include the detailed information,
including individual file entries and repository root.

Preserve schema version 1 during this unreleased
development iteration.

Retain zero-valued aggregate counts in JSON for a
predictable machine-readable structure.

## R1-05 — Unimplemented functionality

Remove unsupported evidence information from both
human-readable and JSON output.

Continue documenting evidence handling as future
functionality.

Do not implement evidence handling.

## Verification

Update affected tests and documentation.

Add regression coverage for all five refinements,
including clean and dirty working trees and all four
output modes.

Preserve all original ANS-03 acceptance criteria and
inspection safeguards.

Run relevant formatting, build, test and vet checks.
Confirm Windows cross-compilation remains successful.

Refresh the existing local verification summary under
review/ANS-03/.

Avoid unnecessary reconstruction of unaffected evidence.

## Constraints

- Remain on the existing feature branch.
- Preserve the original assignment and historical records.
- Do not introduce unrelated refactoring.
- Do not introduce external dependencies.
- Do not commit or push.
- Do not record Product Owner acceptance.
- Do not begin independent review or ANS-04.

## Completion report

Return a concise summary containing:

- Changes implemented.
- Verification results.
- Example compact human-readable output.
- Example compact JSON output.
- Outstanding issues or deviations.
- Confirmation that the local executable was rebuilt.

Stop when ready for independent review.
