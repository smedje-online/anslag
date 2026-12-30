# ANS-05-R1A — Working Tree Fingerprint Evaluation

## Objective

Provide an empirical basis for the Product Owner's
decision concerning ANS-05-REV F-01.

Decision date: 2026-12-29

The dispositions of F-02 through F-08 have been approved.
Their implementation is deferred to ANS-05-R1B.

This assignment is an investigation only.

Do not modify the product implementation.

## 1. Background

The independent ANS-05 review demonstrated that modified
tracked content could retain the same working tree
fingerprint despite containing materially different code.

The reviewer reproduced an obsolete reused PASS where
forced execution returned FAIL.

The current working tree fingerprint relies on Git
identifying relevant content changes.

The Product Owner is reconsidering this architectural
decision.

## 2. Models to evaluate

### Model A — Enhanced Git-based fingerprinting

Retain the existing Git-based approach and supplement
it with additional reliability checks where necessary.

Assess whether this can provide the required correctness
without disproportionate complexity.

### Model B — Content-based fingerprinting

Calculate a deterministic fingerprint from the actual
contents of relevant project files.

Include the approved staged and working tree distinctions,
file modes, symbolic links and deletion semantics.

Respect existing ignore rules and explicitly declared
additional inputs.

Do not recursively include ignored dependency directories,
review artifacts or generated build products by default.

### Model C — Conservative rejection

Retain Git-based inspection but decline automatic reuse
whenever content identity cannot be established reliably.

Assess the practical availability of reuse under this
approach.

## 3. Evaluation repositories

Perform read-only measurements against:

Anslag:

    ~/Projekter/Repos/smedje/anslag

Glimt:

    ~/Projekter/Repos/smedje/glimt

Read-only inspection of Glimt is explicitly authorised
for this assignment.

Do not modify Glimt, its configuration, working tree,
Git metadata or existing review artifacts.

Do not execute Glimt's project commands.

Record the actual revision and working tree condition
of each repository.

## 4. Measurements

For each repository establish:

- Number of relevant tracked files.
- Number of relevant untracked files.
- Total relevant content size.
- Existing Git-based fingerprint duration.
- Content-based fingerprint duration.
- Absolute and relative timing differences.
- Relevant implementation complexity.

Use a small temporary benchmark implementation where
necessary.

Measure comparable operations, including file discovery
and relevant fingerprint construction.

Distinguish raw content-hashing costs from complete
fingerprint-generation costs.

Perform at least five measured repetitions per scenario
after an initial warm-up.

Report median, minimum and maximum durations.

Document filesystem cache and measurement limitations.

Do not flush system caches or require elevated privileges.

## 5. Representative additional scenarios

Use isolated temporary fixtures where practical to
evaluate:

- Clean working tree.
- Modified tracked files.
- Staged changes.
- Mixed staged and unstaged changes.
- Numerous small files.
- A large non-ignored file.
- Timestamp-only changes.

Confirm that a proposed approach can distinguish changed
content independently of unchanged file size and
modification timestamps.

Preserve deterministic identity for unchanged content.

Avoid constructing a general benchmarking framework.

## 6. Correctness assessment

For each model assess:

- Reliability of content identity.
- Dependence on Git's cached filesystem metadata.
- Compatibility with existing ANS-03 safeguards.
- Support for uncommitted changes.
- Treatment of staged versus working tree content.
- Handling of unreliable or unavailable inspection.
- Linux and Windows portability.
- Implementation and maintenance complexity.
- Suitability for automatic evidence reuse.

Do not assume that equivalent Git status establishes
equivalent file contents.

Clearly distinguish measured results from theoretical
estimates and unverified assumptions.

## 7. Performance context

The previously observed Anslag self-verification with
warm Go toolchain caches completed in approximately
230 milliseconds.

Use this as contextual information only.

Consider that state identity may need to be established
both before and after actual execution.

Assess whether content-based fingerprinting introduces
material overhead relative to the operations it protects.

Also consider implications for substantially larger
repositories.

Do not sacrifice correctness to achieve a particular
performance target.

## 8. Review artifact isolation

The existing ANS-05 review identified historical Go
review probes interfering with ordinary package discovery.

Keep all investigation artifacts under:

    review/_ANS-05-R1A/

Keep temporary Go sources isolated from normal project
package discovery.

Preserve the original assignment locally as:

    review/_ANS-05-R1A/assignment.md

Record detailed measurements in:

    review/_ANS-05-R1A/evaluation.md

Do not modify or remove historical review material.

Do not implement the permanent F-06 correction during
this investigation.

## 9. Constraints

- No product implementation changes.
- No changes to tracked project documentation.
- No changes to anslag.yaml.
- No modifications to persistent trust.
- No installation of additional dependencies.
- No replacement of the installed Anslag executable.
- No commits or pushes.
- No independent review conclusions.
- No Product Owner acceptance.
- Do not begin ANS-05-R1B.

Keep the investigation focused and proportionate.

## 10. Completion report

Return a concise decision-oriented report containing:

1. Repository file counts and content sizes.
2. Comparative measurement tables in milliseconds.
3. Correctness and reliability comparison.
4. Implementation complexity comparison.
5. Practical consequences for Anslag and Glimt.
6. Expected scalability limitations.
7. Recommended model and rationale.
8. Remaining uncertainties.
9. Confirmation that both repositories and existing
   implementation work remain unchanged outside the
   authorised local investigation directory.

Do not reproduce complete benchmark logs.

Stop and await the Product Owner's architecture decision.