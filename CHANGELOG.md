# Changelog

## Unreleased

- Added the initial Anslag CLI: help, `version` and read-only Git `status`,
  with English text and compact and verbose modes for text and schema-1 JSON.
- Status preserves the repository discovered by Git when the working tree is
  configured separately. It reports an explicit inspection failure when
  sparse checkout, hidden index paths or required external filtering prevent
  a reliable result.
