# Changelog

All notable changes to mkvtn are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [0.2.0] - 2026-12-13

### Added

- **PROPERTIES column**, in the TUI and in `mkvtn info`. Video tracks show their resolution in pixels (e.g. `1920x1080`). Audio tracks show the sample rate and channel count (e.g. `48kHz 6ch`).
- **Chapters, global tags and track tags** are listed when a file has them. Each can be kept or dropped:
  - in the TUI, with `space` in the new "Chapters & tags" section;
  - from the command line, with `--drop-chapters`, `--drop-global-tags` and `--drop-track-tags` on `edit` and `remux`.

  Dropping them works in place with `edit` and `s` (save), not only when remuxing.
- **Installation instructions** in the README for the release binaries on Linux and Windows, including checksum verification.

[0.2.0]: https://git.dou.bet/iamdoubz/mkvtn-tui/compare/v0.1.0...v0.2.0
