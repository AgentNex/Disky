# Changelog

All notable changes to Disky are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [1.1.0] — 2026-12-17

### Added

- Right arrow moves to the next screen and left arrow moves to the previous
  screen, so the Termux extra-keys arrows cycle views just like `tab` and
  `shift+tab`.
- `scripts/uninstall.sh` and README instructions to remove a previous install
  before installing a new release.

### Tests

- Unit test covering left/right arrow screen cycling.

## [1.0.0] — 2026-12-10

First public release.

### Added

- Native Android/arm64, Linux, macOS and Windows builds of `dsc` from one
  codebase, statically linked with `CGO_ENABLED=0`.
- Automatic discovery of every storage root readable by Termux, including
  Termux app data, the prefix, shared storage and the external files directory,
  with maximal-set de-duplication and an explicit *covered* status.
- Parallel scanner with live progress, a compact 2,000,000-node index,
  allocated-size accounting and a list of unreadable paths.
- Dashboard with totals, proportional storage bars, top directories, largest
  files, root summary and scan-state reporting.
- File browser with breadcrumbs, type indicators, size/age columns, cycling
  sorts, reverse sort, folder filter and focus-preserving parent navigation.
- Whole-index search (`/`) that opens the containing folder with the hit
  focused, and per-folder filtering (`f`).
- Largest-items screen with separate directory and file tabs; nested directory
  duplicates are collapsed so the list describes distinct bytes.
- Multi-select with `space`, `a`, `n`, `v`, overlap detection and collapsed
  nested selections.
- Deletion review, permanent-deletion confirmation, and a typed `DELETE` gate
  for broad or large operations, configurable to always require typing.
- Safety guard that revalidates every path before removal, rejects filesystem
  roots, protected paths and the running binary, never follows symlinks and
  never passes paths through a shell.
- Animated scan bar and spinner with `--reduced-motion`, `--no-color`,
  `--units iec|si`, `--concurrency`, `--exclude`, `--follow-mounts` flags and a
  JSON configuration file.
- `dsc scan`, `dsc roots [--json]`, `dsc config [path]`, `--version`,
  `dsc version`, `--no-tui` summary and full `--help`.
- Unit tests for the scanner, guard, selection, deletion plan/execution, config,
  formatting, CLI and every TUI screen at seven terminal sizes.
- CI (format, vet, test, build) and a tag-triggered release workflow with
  per-platform binaries and SHA-256 checksums.
- One-line installer that verifies the checksum before installing to
  `$PREFIX/bin/dsc`.

[1.1.0]: https://github.com/AgentNex/Disky/releases/tag/v1.1.0
[1.0.0]: https://github.com/AgentNex/Disky/releases/tag/v1.0.0
