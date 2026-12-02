# The four DS situations and drift

## Why
The right advice differs by where the design system lives. Stating the situation makes the output's limits explicit.

## What
The situation is computed **per category and per platform**, from facts: does any element in the frame carry a named style/variable for this category (F), and did discovery find tokens of this category (C)?

| F | C | Situation | Matrix shows | Check compares |
|---|---|---|---|---|
| yes | yes | `figma+code` | Figma name → code token by name; value fallback | token used vs token expected |
| yes | no | `figma-only` | Figma name + value | code literal vs Figma value; `scaffold` can emit theme files |
| no | yes | `code-only` | raw value → code token by value; off-scale as a question | token (or literal) used vs expected |
| no | no | `none` | exact numbers | code literal vs Figma number; values repeated on ≥2 elements listed as `ds_candidates` |

A mixed frame (some elements named, some raw) is `figma+code`/`figma-only` at category level; each element still states its own `match` kind.

**Drift** (`figma+code` only): `{category, figma_name, figma_value, platform, token, code_value, file, line}`. One entry per platform that differs. plumb reports it and stops; acting on it is the caller's job.

**Scaffold** (`plumb scaffold --platform compose|swiftui`): prints a theme file built from the named Figma text and colour styles to stdout (Compose `object FigmaColors`/`FigmaTypography`; SwiftUI `extension Color`/`extension Font`). Code names are the camelCase of the Figma name's words, so the scaffolded file matches the design by name. Unnamed values are left out (a name is never invented); two styles with different values that map to one code name are both left out and reported on stderr. SwiftUI fonts carry no line height; it is written as a comment. It never writes into the repo.

## How
`ds_candidates` uses "appears on at least two elements" because one occurrence cannot be a system. This is a definition, not a tuned threshold.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Per-category situation | one situation per run | real projects are mixed |
| Derived from input | `--mode` flag | a flag could hide a wrong assumption |
| Drift as a separate list | drift as check findings | it is a fact about the DS, not about the screen's code |

## Metrics
Each of the 4 situations × 4 categories has at least one fixture; the situation reported equals the fixture label in 100% of cases; every seeded drift is reported, no unseeded one.
