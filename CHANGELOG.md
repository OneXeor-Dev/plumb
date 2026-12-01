# Changelog

All notable changes are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- A Kotlin Multiplatform design system is an iOS token source too: tokens
  declared in `commonMain` count for iOS when Swift code references the
  object, factory function or `<File>Kt` class that holds them.

## [0.1.0] — 2026-12-01

First release: the matrix.

### Added

- `plumb matrix` reads a Figma frame (REST with `FIGMA_TOKEN`, a Figma URL,
  or `--figma-json` for a saved `nodes` response) and prints every element
  with exact values: text type and fill; container padding, gap, radius,
  fill and stroke; component set name for instances; images. Hidden layers
  and masks are skipped. `--expand` also reports layers inside component
  instances. Responses are cached by file version.
- Each value is mapped to the design-system token in the code for Android
  and iOS: by Figma style name first (word lists, longest suffix), by exact
  value otherwise. Ambiguous and off-scale values become questions with
  candidates; nothing is guessed.
- The design-system situation is stated per platform and category
  (`figma+code`, `figma-only`, `code-only`, `none`). Drift (same name,
  different value) and repeated values without a design system are listed.
- `plumb discover` lists the design system found in the code: Compose
  (`TextStyle`, `Color(0x…)`, `.dp`, `RoundedCornerShape`, named arguments,
  theme factory functions, aliases), Android `colors.xml` / `dimens.xml`,
  SwiftUI (`Font`, `Color`, `CGFloat`), asset-catalog colours, dark modes,
  and what could not be evaluated.
- Text and JSON output (`--json`), static binaries for Linux, macOS and
  Windows (amd64, arm64).
