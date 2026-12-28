# Changelog

## Unreleased

- Added the initial Anslag CLI: help, `version` and read-only Git `status`,
  with English text and compact and verbose modes for text and schema-1 JSON.
- Status preserves the repository discovered by Git when the working tree is
  configured separately. It reports an explicit inspection failure when
  sparse checkout, hidden index paths or required external filtering prevent
  a reliable result.
- Added versioned `anslag.yaml`, persistent project authorisation, and
  sequential `verify` with one-time trust, timeouts, cancellation and separate
  local command logs. `status` reports configuration validity and trust.
- Verification supervises cancellation during output draining and captures
  logs independently of live presentation. Linux trust storage requires
  effective-user ownership.
- Verification JSON reports one evidence directory with relative log
  filenames. Measured compact output for the three Anslag self-checks
  decreased from 1,016 to 707 bytes (30.4%).
