# MCP mode

## Why
Coding agents call tools; a stdio MCP server in the same binary avoids a second install.

## What
`plumb mcp` (stdio). Tools mirror the CLI one-to-one and return the same JSON:

| Tool | Args |
|---|---|
| `plumb_matrix` | `figma` or `figma_json_path`, `repos`, `expand`, `variables_path` |
| `plumb_check` | `plan_path`, `repos` |
| `plumb_discover` | `repos` |

`repos` is a list of repository roots (each becomes a `--repo`). Each call runs the CLI command with `--json` and returns its stdout as one text content item. Findings (CLI exit 1) are a normal result; a usage or input error (exit 2) is a tool result with `isError: true` and the CLI's message. Unknown tools or arguments are JSON-RPC errors `-32602`.

Client configuration (any MCP client that starts stdio servers):

```json
{"mcpServers": {"plumb": {"command": "plumb", "args": ["mcp"], "env": {"FIGMA_TOKEN": "..."}}}}
```

## How
Thin adapter: a tool call is the CLI invocation, so there is no second code path, no extra logic and no extra defaults. Newline-delimited JSON-RPC 2.0 on stdin/stdout, no dependencies. The Figma token is read from the server's environment only.

## Decisions
- Does not wrap or proxy Figma's MCP server: the two are complementary (design context and screenshots there; repo token mapping and checking here).
- No HTTP transport until asked for.

## Metrics
A contract test asserts MCP output equals CLI `--json` output for every fixture.
