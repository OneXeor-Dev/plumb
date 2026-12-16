# Design-system contract (`plumb.toml`)

## Why
Discovery reads the repository and guesses what each declaration is. On a real project that guess fails in three ways: the theme roles live in library or vendored sources outside the repository (colours and type come out `off-scale`), Figma components have no code counterpart by name (`none`), and a length is matched to an unrelated token of another kind (a gap of 20 to an icon size of 20). A team knows where its design system is; the contract lets it say so once. It is optional: without it plumb behaves exactly as before.

## What
A TOML file, `plumb.toml` at the root of the first `--repo`, or any file passed with `--config <path>` (`matrix`, `check`, `discover`; MCP `config_path`). Example with placeholder names: `docs/plumb.example.toml`.

```toml
[roles.android]                  # per platform: android, ios
color      = ["ds/src/commonMain/**/Colors.kt"]
typography = ["ds/src/commonMain/**/Typography.kt", "ds/src/commonMain/**/BrandTypography.kt"]
spacing    = ["~/src/ui-kit/src/commonMain/**/Spacing.kt#Spacing"]
radius     = ["~/src/ui-kit/src/commonMain/**/Corners.kt"]
icon_size  = ["app/src/main/**/IconSize.kt"]
icons      = ["app/src/main/res/drawable/ic_*.xml"]
components = ["~/src/ui-kit/src/commonMain"]

[roles.ios]
color   = ["ios/App/Assets.xcassets/**/*.colorset/Contents.json"]
spacing = ["/opt/vendor/UIKit/Sources/Tokens/Metrics.swift#Space"]

[components]                     # Figma component name or component key -> code component per platform
"Select all" = { android = "CheckboxWithText", ios = "CheckboxWithTextView" }

[policy]
off_scale = "nearest+warn"       # or "error"
```

| Key | Meaning |
|---|---|
| `roles.<platform>.<role>` | one path or a list; a file, a directory (every file under it) or a glob (`*`, `?`, `[...]` in a segment, `**` for any number of directories); absolute, `~/`, or relative to the first repository; may point outside it. `#Symbol` keeps only the declarations inside `Symbol` (or named `Symbol`), e.g. one enum of a metrics file |
| roles | `color`, `typography`, `spacing`, `radius`, `icon_size`, `icons`, `components` |
| `components` | Figma component (set) name, or published component key, to the code component per platform |
| `policy.off_scale` | `nearest+warn` or `error`; unset = today's question |

## How
- **Strict roles.** A category with a configured role on a platform is matched only against the tokens declared in its files, recategorised to the role: spacing never matches an icon size or a radius, and the repository's unlabelled lengths (`dimension`) are no longer candidates for it. Tokens the repository declares in a role file (same file, line and name) are dropped from discovery, on every platform. Categories without a role keep discovery.
- **Role files are the design system by declaration.** Inside them private declarations count, a theme copy is followed (`fun brand() = base().copy(primary = ...)`: the roles it names replace the same-named roles of the role's other declarations), a text-style copy is evaluated (`val Typography.labelBold get() = labelLarge.copy(fontWeight = FontWeight.Bold)` = labelLarge with weight 700), a Kotlin length may be a bare number (`val gap = 12f`), and a generic SwiftUI view (`struct Row<Label: View>: View`) is a component. A Kotlin file listed for `ios` counts for iOS (Kotlin Multiplatform).
- **Components** are an inventory: the `components` role adds to the components found in the repository. A `[components]` entry maps an instance whose main component (or component set) has that name or key to the code component, match `mapped`; `check` treats anchored code that calls it as ok, as for a name match.
- **`nearest+warn`**: a value of a strict role with no exact token maps to the one nearest token of that role (absolute difference for lengths, Euclidean RGBA distance for colours, size + line height + weight/100 for type), match `nearest`, listed as a warning. Two equally near distinct tokens leave the value `off-scale` with both as candidates. `check` expects the nearest token.
- **`error`**: the value stays `off-scale`, is listed in the summary, and `check` reports `OFF_SCALE` unless the plan names a token for it.
- **Validation** (exit 2, before any matching): a pattern that matches nothing (named in the message), a mapped code component that exists neither in the repository nor in a `components` role, unknown tables, roles, platforms or policies. A Figma component instance with no `[components]` entry is a warning `not mapped: <name>` when the contract has a `[components]` table.
- Output: the matrix keeps its format; text adds a `contract <path>: nearest N, not mapped N, off-scale N` block with one line per warning; JSON adds `contract` (path) and `warnings[]` (both omitted without a contract).

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Optional contract, discovery stays the default | required config | adoption: the contract fixes what discovery cannot know, it does not replace it |
| Strict category per configured role | rank role tokens above discovered ones | a ranking still lets an icon size answer for a gap |
| Theme copy overrides only the roles it names | later file wins for any same name | two atoms' `cornerRadius` are different roles; a copy is the one syntax that says "same role, new value" |
| Nearest only under an explicit policy, tie stays a question | always pick the lower token | approximation is the team's decision, choosing between names is not |
| TOML subset parser in-tree | a TOML dependency | the module has no dependencies; the subset (strings, string lists, inline tables) is what the contract needs |
| Components role additive | strict like other roles | the repository's own composables and views stay valid targets |
