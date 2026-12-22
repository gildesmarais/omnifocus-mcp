# Changelog

All notable changes to this project are documented here. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.1] - 2026-12-23

### Fixed

- Release workflow: the SBOM attestation read `sbom-path` as a glob and failed, so v0.2.0 was never published. It now names the SBOM file exactly and uses `actions/attest`.

## [0.2.0] - 2026-12-23 [tagged, not released]

### Changed

- BREAKING: batch results (`add_tasks`, `edit_tasks`, `add`, `edit`, `drop`, `delete`) report a failed item's `error` as `{code, message, hint}`, no longer a string.
- BREAKING: a failed tool call carries the same `{code, message, hint}` as JSON in its text content (no `structuredContent`). Codes: `not_found`, `ambiguous`, `invalid_argument`, `timeout`, `cancelled`, `refused`, `partial`, `unavailable`, `internal`.
- BREAKING: `list_tasks` and `list_projects` add `truncated: true` and a `hint` when the limit cut the result; a complete result is unchanged.
- BREAKING (Go API): `ErrNotFound` is removed (use `omni.FaultOf(err).Code`); `ListTasks` and `ListProjects` return a truncated flag as a second value.

### Added

- `list_tasks` filters `modified_before` and `added_before`.
- Configurable bridge timeouts, with an actionable read-timeout error.
- Generated tool reference in `docs/tools.md` and `docs/tools.json`.
- Type-check of the embedded Omni JS against a hand-written declaration file; goja-based tests for it.
- Verifiable releases: workflow actions locked with `gh-actions-lock`, build-provenance and SBOM attestations, SPDX SBOM, `SHA256SUMS`.
- `--version` flag; release workflow publishing a universal macOS tarball and `SHA256SUMS` on `v*` tags.

### Fixed

- The project filter of `list_tasks` returns the project's tasks (#2).

### Documentation

- Tightened `AGENTS.md` and tool descriptions; added server instructions (#3-#8).

## [0.1.0]

Initial tagged version.
