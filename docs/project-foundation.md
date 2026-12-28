# Anslag project foundation

## Approved decisions

- Anslag is an independent open source project under Smedje, with its own
  [repository](https://github.com/smedje-online/anslag) and version lifecycle.
- Implement the `anslag` CLI in Go for Linux and Windows.
- Use a shared CLI with project-specific configuration.
- Keep Anslag independent of technology stacks, AI providers and Git hosts.
- Design for local use first and compatibility with CI.
- Keep existing development practices usable without Anslag.
- Reuse existing tools where appropriate. Prefer simplicity and minimal
  dependencies.
- Automation may perform previously authorised operations within defined
  boundaries. It must not independently change scope, make product decisions,
  accept deliverables or approve releases.

## MVP design

The [MVP architecture](architecture.md) and [CLI contract](cli.md) record the
approved MVP decisions and identify the remaining implementation details.

## Proposed approach

Use Glimt as the first pilot project.
