# Test strategy

## Why
The promise is "0 false findings, never a guessed name". Only a labelled corpus can prove it.

## What
```
testdata/
  figma/        <case>.json          synthetic `nodes` responses
  compose/      <case>/…kt           tiny Compose source trees (not built in unit tests)
  swiftui/      <case>/…swift, Assets.xcassets
  golden/       <case>.matrix.json, .matrix.txt, .check.json
  labels/       <case>.yaml          expected match per prop, seeded defects, seeded drift
```

| Case | Covers |
|---|---|
| `both-named` | `figma+code`, names in three conventions, size aliases |
| `figma-only` | no code DS; literals in code; scaffold input |
| `code-only` | raw Figma numbers; exact, ambiguous and off-scale values |
| `none` | no DS; repeated values → candidates |
| `mixed` | different situation per category |
| `drift` | same name, different value on one platform and on both |
| `exotic` | computed tokens, unresolved aliases → partial discovery |
| `defects` | one seeded defect per check rule, plus a clean twin |
| `contract` | design-system contract: `testdata/projects/contract` with role files outside it (`testdata/contract-lib`), `testdata/contract/{nearest,error}.toml`, `figma/contract.json`; strict category, nearest+warn, error policy, component mapping, unmapped warning, path-not-found, and the same frame without a contract (golden) |

## How
- Unit tests per package; table-driven tests for normalisation and value canonicalisation.
- Golden tests: run the CLI on each case, compare bytes; `-update` regenerates and the diff is reviewed.
- Label tests compute the metrics (mapped-correctly share, wrong names, false findings) and fail below target.
- Figma client: `httptest` server replays fixtures, including `null` node, 403 variables, 429.
- CI: lint, tests, cross-compile matrix, `privacy-lint`. A separate optional job builds the fixture apps to prove the sources are valid Kotlin/Swift.
- **Private dogfooding:**
  - Maintainers run plumb on real projects locally, with output in `.plumb-private/` (git-ignored).
  - Each false or missed result is reduced by hand to a synthetic fixture with renamed tokens and changed values, then fixed with that fixture as the regression test.
  - Only aggregate counts (elements, mapped, findings, false findings) may be written into the changelog.

## Decisions
No network in tests; no real Figma file in CI; goldens over snapshot libraries (plain files, reviewable).

## Metrics
Per-phase targets in roadmap.md; test suite under 10 s; every fixed dogfood bug has a fixture.
