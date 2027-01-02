# Working on Anslag

Use the published [Smedje Development Guide v0.1.0](https://github.com/smedje-online/development-practices/blob/v0.1.0/DEVELOPMENT-GUIDE.md)
as the shared standard. Apply its process levels proportionately. Unpublished
revisions are proposals, not binding standards.

At the start of a session, read [STATUS.md](STATUS.md) and the
[project foundation](docs/project-foundation.md), check the working tree,
and use the current assignment to establish scope and acceptance criteria.
Treat preliminary scope and proposals as context pending approval.

Lars Nysom is the Product Owner. The Product Owner and ChatGPT handle
architecture and planning. Use OpenCode with task-appropriate models for
implementation, documentation and independent review. Use separate sessions
where independence is required. Keep the workflow usable from a terminal
without an IDE or a dependency on any specific AI model.

Bring scope changes and product or architecture decisions to the Product
Owner. This role also owns deliverable acceptance and release approval.
Keep local review artifacts under the root `review/` directory. When handing
off work, record the working state, checks actually run, unresolved questions
and next action so a new session can resume.

Use the candidate's [`review`](docs/cli.md#local-review-preparation) command
when the assignment calls for a local review delivery. Record the exact
delivery ID and validation command in the handoff so later revisions do not
change its target. Keep the delivery, series registry and referenced evidence
intact. Review preparation does not record acceptance.

## Verification authorisation

For routine development checks, use the installed `anslag status` and
`anslag verify` with the existing authorised project configuration. Keep a
candidate build separate under `review/`, and use it to test new CLI behaviour.
Start with the compact result and inspect individual logs when needed. Add
targeted uncached, race, platform or candidate checks where they cover
something the routine workflow does not. Use manual checks if Anslag is
unavailable or unsuitable for a particular check.

Before generating local Go probes, establish the module boundary in a
fresh checkout: create the ignored `review/go.mod` if absent, with module
`anslag-local-review` and `go 1.26.0`. See the
[checkout setup](README.md#local-review-artifact-isolation). Git ignore
rules do not exclude Go packages from `go ... ./...`. Put future
standalone Go diagnostic programs in underscore-prefixed directories
under `review/`, and preserve existing review artifacts.

Development assistants may use existing valid authorisations and propose
changes to `anslag.yaml`. Obtain explicit user authority before creating or
expanding an authorisation. Do not grant yourself trust through interactive
approval, `--trust-once`, or direct edits to the trust store. Keep one-time
authorisation within the exact commands and configuration the user approved.
