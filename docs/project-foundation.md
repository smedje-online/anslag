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

## Preliminary MVP scope

The candidate commands are `anslag status`, `anslag verify`, `anslag review`
and `anslag export`. Their intended capabilities include:

- Identifying the repository and revision.
- Running project-defined verification commands.
- Collecting and validating evidence, and reusing evidence that is still valid.
- Preparing material for review and optionally exporting a standalone review package.
- Producing compact human-readable and machine-readable results.

## Proposed approach

Use Glimt as the first pilot project.

## Open decisions

- Application architecture and the selection of tools or dependencies.
- Project configuration format.
- Detailed command behaviour, CLI contracts and result formats.
- Evidence collection, validation and reuse rules.
- Review preparation and standalone export contents and format.
- How authorisation boundaries for automated operations are defined and enforced.
