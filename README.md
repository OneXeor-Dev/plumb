# plumb

plumb keeps mobile UI code true to a Figma design. Before you write code it turns a Figma frame into a per-element table of exact values and the matching design-system names in *your* codebase (Jetpack Compose, SwiftUI). After you write code it checks what the code uses against that table. It works with any Figma file and any repo: the code design system is discovered, and an optional contract (`plumb.toml`) can name where it lives. plumb never guesses a name and never edits your tokens.

## Commands

```
plumb matrix --figma <file-key>:<node-id> --repo .      # before code
plumb check  --plan plan.json --repo .                  # after code
```

`matrix` (synthetic example):

```
situation: type=figma+code  colour=figma+code  spacing=code-only  radius=none
element            kind  figma              android                 ios
Card/Title  1:12   text  Title/S 16/24/600  typography.titleSmall   .titleSmall      (name)
Card        1:10   pad   12                 Spacing.md              Spacing.md       (value)
Card        1:10   fill  Surface/Raised     colors.surfaceRaised    Color.surfaceRaised (name)
Card        1:10   rad   10                 —                       —                (no DS: literal 10)
drift: Surface/Raised  figma #F4F6F8  android #F4F6F8  ios #F2F6F8 (Colors.swift:14)
```

`check` (plan = the matrix JSON with anchors filled; synthetic example):

```
elements 6: ok 0, with findings 3, not checked 3

findings:
  LITERAL Screen/Card 1:10 padding ios: uses the literal 16, expected Spacing.md (12) (ios/App/AccountCard.swift:13)
  WRONG_TOKEN Screen/Card/Title 1:12 type android: uses AppTypography.bodyMedium (14/20/400), expected AppTypography.titleSmall (16/24/600) (AccountCard.kt:14)
  PARITY Screen/Card/Action 1:14 type ios: Android uses 14/20/500, iOS uses 16/-/600 (ios/App/AccountCard.swift:10)
```

All commands take `--json`. `check` exits 1 when it finds a difference. `plumb mcp` serves `matrix`, `check` and `discover` to coding agents over MCP (stdio) with the same JSON; see docs/design/mcp.md.

## Status

v0.5.0. Install: `brew install onexeor-dev/tap/plumb`, `go install github.com/OneXeor-Dev/plumb/cmd/plumb@latest`, or download a binary from [Releases](https://github.com/OneXeor-Dev/plumb/releases).

- `plumb matrix --figma <key>:<node> --repo .` reads a Figma frame (REST with `FIGMA_TOKEN`, or `--figma-json` for a saved `nodes` response) and maps every value to the design-system token in your code for Android and iOS: by Figma style name first, by exact value otherwise. It states the design-system situation per category, lists drift (same name, different value), and asks instead of guessing when a value is off-scale or several tokens fit. `--expand` also reports layers inside component instances. `--variables <file>` names colours and lengths bound to Figma variables from a name -> value JSON (e.g. the Figma MCP server's `get_variable_defs` output), for plans without the variables REST API.
- `plumb check --plan plan.json --repo .` checks code against the matrix. An element is tied to code by an anchor the caller fills (`"anchors": {"android": "ui/Card.kt#AccountCard"}`), or automatically when its text appears in exactly one place in code (literal or string resource). Rules: `WRONG_TOKEN`, `LITERAL`, `PARITY` (Android and iOS render different values), `PLAN_TOKEN` (a token chosen in the plan does not exist or has another value than Figma while an exact token exists), `WRONG_ICON` (the one icon the anchored code references is not the planned or matched one); a component instance is ok when the anchored code calls the matched component. Whatever cannot be proven is reported as not checked, with the reason.
- `plumb scaffold --platform compose|swiftui --figma <key>:<node>` prints a theme file from the frame's named Figma styles, for a codebase without a design system yet; it matches the design by name once added.
- `--config <file>` (or `plumb.toml` at the root of the first `--repo`) is an optional design-system contract for `matrix`, `check` and `discover`: per platform, the files of each role (`color`, `typography`, `spacing`, `radius`, `icon_size`, `icons`, `components`; paths may be outside the repo, globs allowed), Figma components mapped to code components, and the off-scale policy (`nearest+warn`: the nearest token of the role, as a warning; `error`: `check` fails with `OFF_SCALE`). A configured category matches only its role's tokens. Example: `docs/plumb.example.toml`; design: `docs/design/contract.md`.
- `plumb discover --repo .` lists the design system found in the code: text styles, colours, spacing and radius for Android (Compose, `colors.xml`, `dimens.xml`) and iOS (SwiftUI, asset-catalog colours, and a Kotlin Multiplatform design system used from Swift), plus icons and components, with what could not be evaluated.

Design: `docs/design/` (start with `architecture.md`), `docs/roadmap.md`, `docs/testing.md`, `docs/decisions.md`.

## Docs

| Doc | Topic |
|---|---|
| docs/design/architecture.md | packages, data flow |
| docs/design/figma.md | REST reading, cache, auth |
| docs/design/discovery.md | finding the DS in code |
| docs/design/contract.md | optional design-system contract (`plumb.toml`) |
| docs/design/matching.md | name and value matching |
| docs/design/situations.md | the four DS situations, drift |
| docs/design/check.md | check rules |
| docs/design/output.md | JSON schema, text, exit codes |
| docs/design/mcp.md | MCP mode |
| docs/design/privacy.md | contributor privacy rules |
