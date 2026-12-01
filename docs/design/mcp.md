# MCP mode

## Why
Coding agents call tools; a stdio MCP server in the same binary avoids a second install.

## What
`plumb mcp` (stdio). Tools mirror the CLI one-to-one and return the same JSON:

| Tool | Args |
|---|---|
| `plumb_matrix` | `figma` or `figma_json_path`, `repo` |
| `plumb_check` | `matrix_path`, `repo` |
| `plumb_discover` | `repo` (discovery report only) |

## How
Thin adapter over the same functions as the CLI; no extra logic, no extra defaults. The Figma token is read from the server's environment only.

## Decisions
- Does not wrap or proxy Figma's MCP server: the two are complementary (design context and screenshots there; repo token mapping and checking here).
- No HTTP transport until asked for.

## Metrics
A contract test asserts MCP output equals CLI `--json` output for every fixture.
