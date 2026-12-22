# Changelog

All notable changes to this project are documented here. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- BREAKING: TODO (error and truncation behaviour; added by the parallel PR).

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
