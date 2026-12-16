# Architecture

## Why
Two commands share one model. Keeping reading, discovery, matching and checking as separate pure stages makes each testable on fixtures without network or a real repo.

## What

```
Figma REST / JSON file ──► figma  ─► []Element ─┐
repo (.kt .swift .xcassets) ► discover ─► TokenSet ─┼─► match ─► Matrix (+Drift) ─► render
                                                    │
Matrix + anchors + repo ───────────────► check ─► []Finding ─► render
```

| Package | Responsibility | I/O |
|---|---|---|
| `cmd/plumb` | flags, exit codes | — |
| `internal/figma` | HTTP client, cache, node walk → `Element` | network, cache dir |
| `internal/source` | lexer for Kotlin/Swift (comments, strings, balanced brackets) | none |
| `internal/discover` | declaration patterns → `TokenSet`, component inventory | reads repo |
| `internal/config` | design-system contract (`plumb.toml`): roles, component map, policy | reads the config and role files |
| `internal/match` | name normalisation, value matching, situations, drift | none (pure) |
| `internal/check` | anchors, usage extraction, rules | reads repo |
| `internal/render` | JSON, text | stdout |
| `internal/mcp` | stdio JSON-RPC wrapper over the same functions | stdio |
| `internal/scaffold` | theme file from named Figma styles | stdout only |

## How
- `match` and the rule functions take values and return values; all file and network access sits at the edges.
- `Matrix` is the single contract between `matrix` and `check`; it is also the plan format (see check.md).
- No global state, no config required. An optional design-system contract (`plumb.toml`, `internal/config`) names the files of each design-system role, maps Figma components to code components and sets the off-scale policy; see contract.md.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| One binary, sub-commands | separate CLIs | one install, shared model |
| Matrix file as the hand-off | re-fetching Figma in `check` | check is offline, reproducible, reviewable |
| Per-category processing (type, colour, spacing, radius, icon, component) | one global mode | a real file has styles for text but raw numbers for spacing |

## Metrics
`match` and `check` rule packages: 100% of exported functions covered by fixture tests; `go build` with `CGO_ENABLED=0` on linux/darwin/windows × amd64/arm64.
