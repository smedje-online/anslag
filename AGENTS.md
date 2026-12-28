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

## Verification authorisation

Development assistants may use existing valid authorisations and propose
changes to `anslag.yaml`. Obtain explicit user authority before creating or
expanding an authorisation. Do not grant yourself trust through interactive
approval, `--trust-once`, or direct edits to the trust store. Keep one-time
authorisation within the exact commands and configuration the user approved.
