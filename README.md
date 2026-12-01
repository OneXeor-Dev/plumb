# plumb

plumb keeps mobile UI code true to a Figma design. Before you write code it turns a Figma frame into a per-element table of exact values and the matching design-system names in *your* codebase (Jetpack Compose, SwiftUI). After you write code it checks what the code uses against that table. It works with any Figma file and any repo: the code design system is discovered, not configured. plumb never guesses a name and never edits your tokens.

## Commands

```
plumb matrix --figma <file-key>:<node-id> --repo .      # before code
plumb check  --matrix matrix.json --repo .              # after code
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

`check`:

```
WRONG_TOKEN  Card/Title (1:12) expects typography.titleSmall [Title/S 16/24/600]
             CardView.kt:31 uses typography.labelLarge [16/24/500]
1 finding, 3 elements checked, 1 unanchored (not checked)
```

Both commands take `--json`. `plumb mcp` serves the same operations over MCP (stdio).

## Status

v0.1.0. Install: download a binary from [Releases](https://github.com/OneXeor-Dev/plumb/releases), or `go install github.com/OneXeor-Dev/plumb/cmd/plumb@latest`.

- `plumb matrix --figma <key>:<node> --repo .` reads a Figma frame (REST with `FIGMA_TOKEN`, or `--figma-json` for a saved `nodes` response) and maps every value to the design-system token in your code for Android and iOS: by Figma style name first, by exact value otherwise. It states the design-system situation per category, lists drift (same name, different value), and asks instead of guessing when a value is off-scale or several tokens fit. `--expand` also reports layers inside component instances.
- `plumb discover --repo .` lists the design system found in the code: text styles, colours, spacing and radius for Android (Compose, `colors.xml`, `dimens.xml`) and iOS (SwiftUI, asset-catalog colours), with what could not be evaluated.

Design: `docs/design/` (start with `architecture.md`), `docs/roadmap.md`, `docs/testing.md`, `docs/decisions.md`.

## Docs

| Doc | Topic |
|---|---|
| docs/design/architecture.md | packages, data flow |
| docs/design/figma.md | REST reading, cache, auth |
| docs/design/discovery.md | finding the DS in code |
| docs/design/matching.md | name and value matching |
| docs/design/situations.md | the four DS situations, drift |
| docs/design/check.md | check rules |
| docs/design/output.md | JSON schema, text, exit codes |
| docs/design/mcp.md | MCP mode |
| docs/design/privacy.md | contributor privacy rules |
