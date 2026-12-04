# Roadmap

Each phase is useful alone and ends with its metric met on the fixture corpus.

| Phase | Ships | Not yet | Success metric |
|---|---|---|---|
| **v0.1 matrix** | `plumb matrix` and `plumb discover`; Figma REST + `--figma-json` + cache; discovery of type/colour/spacing/radius for Compose (incl. `colors.xml`/`dimens.xml`) and SwiftUI (incl. colorsets); name and value matching; situations; drift; JSON + text; GitHub Releases | check, icons, components, MCP, scaffold | 8 fixture frames × 2 platforms: 100% of labelled props get the labelled match; 0 wrong names; all seeded drift reported |
| **v0.2 check (tokens)** | Kotlin Multiplatform DS module as a token source for iOS; `plumb check`: anchors (explicit caller-filled + text-derived), `PLAN_TOKEN`, `WRONG_TOKEN`, `LITERAL`, `PARITY`, coverage summary | icons, reuse | all seeded defects on anchored elements found; 0 findings on clean fixtures; one private dogfood run with 0 false findings |
| **v0.3 icons + components** | icon identity (vector-only instance, icon-font ligature), icon and component inventory, name matching in the matrix, `WRONG_ICON`, component call `ok` | `REIMPLEMENTED` as a finding (needs call reachability or a diff to be provable), measured layout | same bar as v0.2 for the new rules |
| **v0.4 agents** | `plumb mcp`, `plumb scaffold`, Homebrew tap, `go install` documented | — | MCP = CLI contract test green; scaffolded themes match the design by name (round-trip test) and the SwiftUI output typechecks |
| **v0.5 inputs** | `--repo` repeatable (design system split across repositories), `matrix --variables` (variable names from a name -> value JSON such as the Figma MCP server's `get_variable_defs`) | — | golden: a bound property is matched by name; typed-in and ambiguous values stay unnamed |
| **later** | measured-layout checks from snapshot-test bounds, more DS shapes, UIKit/Views | — | defined when started |

Rule for every phase: a rule that produces any false finding in dogfood ships disabled until fixed.
