# Changelog

All notable changes are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- Design-system contract: an optional `plumb.toml` (repository root) or `--config <file>` for `matrix`, `check` and `discover` (MCP `config_path`). `[roles.android|ios]` names the files of each role (`color`, `typography`, `spacing`, `radius`, `icon_size`, `icons`, `components`; absolute, `~/` or repo-relative paths, globs with `**`, `#Symbol`, outside the repo allowed); a configured category matches only its role's tokens, so a gap is never matched to an icon size. Role files count private declarations, theme copies (`base().copy(primary = ...)`) and text-style copies. `[components]` maps a Figma component (name or key) to the code component per platform: match `mapped`, ok in `check` when called. `[policy] off_scale = "nearest+warn"` maps a value without a token to the nearest token of its role (match `nearest`, a warning); `"error"` keeps it off-scale and `check` reports `OFF_SCALE`. A path that matches nothing or a mapped component not found is an error; an unmapped Figma component is a warning. Matrix output adds a contract summary (text) and `contract`/`warnings` (JSON); without a contract the output is unchanged. Component elements carry the main component's `component_key` when Figma sends it.
- A plan element may carry `not_built` (the reason): `plumb check` skips it, text ties included, and reports its properties as not checked with that reason.

### Changed
- `plumb check` text output lists the elements first and the findings and summary last, so a reader that keeps only the tail (CI logs, agent check rows) sees every finding.

### Fixed
- A plan token named by a theme accessor (`RedesignExtendedColors.warningContainer`, `theme.colors.onSurface`) resolves by its role when no token has that qualified name; across several themes the one with the Figma value wins, else any when all hold the same value.
- Swift palettes built by an initializer with labelled `0xAARRGGBB` arguments (`BrandColorScheme(primary: 0xFF8F_DB15, ...)`) are discovered as colour tokens.

## [0.5.0] — 2026-12-04

Split design systems and variable names.

### Added

- `--repo` repeats for `matrix`, `check` and `discover`: a design system
  split between an app and a shared library is discovered from both. Files
  of the extra roots are reported with their root; anchors use that path.
- `matrix --variables <file>` (MCP `variables_path`): names colours and
  lengths bound to Figma variables from a name -> value JSON, such as the
  Figma MCP server's `get_variable_defs` output, on plans without the
  variables REST API. Named properties are matched by name.

### Changed

- MCP tools take `repos` (a list) instead of `repo`.

## [0.4.0] — 2026-12-02

Agents.

### Added

- `plumb mcp`: an MCP server over stdio with the tools `plumb_matrix`,
  `plumb_check` and `plumb_discover`. A tool call runs the CLI command with
  `--json`, so the output is identical; input errors come back as tool
  errors with the CLI message.
- `plumb version` reports the module version for `go install` builds.
- `plumb scaffold --platform compose|swiftui`: prints a theme file built
  from the named Figma text and colour styles of a frame. Code names come
  from the style names' words, so the file matches the design by name;
  unnamed values and name clashes are left out.
- Homebrew: `brew install onexeor-dev/tap/plumb`.

## [0.3.0] — 2026-12-02

Icons and components.

### Added

- Icons in Figma: an element of kind `icon` for a vector-only component
  instance (identity = component set name), an icon-font ligature (identity
  = the glyph name) or a bare drawing (identity unknown). An icon's shapes
  are no longer reported as containers.
- `plumb discover` lists icons (Android drawables, asset-catalog image and
  symbol sets) and components (composables, SwiftUI views; previews and
  private declarations excluded).
- `plumb matrix` matches icons and component instances to code by name:
  a code name whose words equal the end of the Figma name is a match; one
  that only ends with the last segment's words is a candidate to confirm.
- `plumb check` rule `WRONG_ICON`: the anchored code references exactly one
  icon and it is not the planned or matched one (drawables, asset-catalog
  images, Compose `Icons.*`, SF Symbols). A component instance is `ok` when
  the anchored code calls the matched component; otherwise not checked.

## [0.2.0] — 2026-12-01

The check.

### Added

- A Kotlin Multiplatform design system is an iOS token source too: tokens
  declared in `commonMain` count for iOS when Swift code references the
  object, factory function or `<File>Kt` class that holds them.
- `plumb check --plan plan.json --repo .` checks code against a plan: the
  JSON of `plumb matrix` with anchors filled. Anchors are written by the
  caller (`path#Symbol`) or derived from a text element's characters when
  exactly one place in code uses them (literal or string resource). Rules:
  `WRONG_TOKEN`, `LITERAL`, `PARITY`, `PLAN_TOKEN`. Every element ends as ok,
  with findings, or not checked with the reason; exit code 1 on findings.
- `plumb matrix --json` elements carry `text` (text elements) and empty
  `anchors` per platform for the caller to fill.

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
