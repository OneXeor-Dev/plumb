# Reading Figma

## Why
The matrix needs raw node data with style and component *names*. Design-context tools return generated code, not the raw facts.

## What
Input is either `--figma <key>:<node>[,<node>…]` (or a Figma URL) with a token in `FIGMA_TOKEN`, or `--figma-json <file>` (a saved `nodes` response; used by tests and by users who cannot use a token).

| Endpoint | Used for |
|---|---|
| `GET /v1/files/:key/nodes?ids=…` | everything in v0.1. `nodes[id] = {document, components, componentSets, styles}` |
| `GET /v1/files/:key/variables/local` | variable names for `boundVariables` ids. Enterprise plans only (Figma docs); optional |
| `GET /v1/images/:key?ids=…&format=svg` | icon export for scaffold (later phase) |

| Node field | Gives |
|---|---|
| `type`, `name`, `id`, `visible`, `isMask` | kind, path, skip rules |
| `style.{fontFamily,fontSize,lineHeightPx,fontWeight,letterSpacing}`, `characters`, `characterStyleOverrides`, `styleOverrideTable` | text values, mixed spans |
| `styles.{text,fill,stroke,effect}` → top-level `styles[id].name` | style names |
| `boundVariables` | variable ids per property |
| `layoutMode`, `itemSpacing`, `padding{Left,Right,Top,Bottom}` | container spacing (absent key = 0) |
| `cornerRadius`, `rectangleCornerRadii`, `fills`, `strokes`, `strokeWeight`, `absoluteBoundingBox` | shape |
| `componentId` → `components[id].{name,componentSetId,remote}` → `componentSets[id].name` | component identity |

## How
- **Batching:** ids comma-joined, chunked by URL length; one request per chunk.
- **Cache:** `os.UserCacheDir()/plumb/<key>/<node>@<file version>.json`, never inside the repo. `--refresh` bypasses it; output states `cache: hit|miss`.
- **Missing node:** Figma returns `null` with HTTP 200; plumb exits 2 naming the id.
- **HTTP 429:** honour `Retry-After` once, then fail with the wait time.
- **Variables endpoint 403** (any plan below Enterprise): recorded as `variables: unavailable (403)`; variable-bound properties are matched by value and each is marked `variable name unavailable` in the output. `--variables <file>` names them instead (below).

## Variable names without Enterprise

`plumb matrix --variables vars.json` reads variable names from a JSON object
in either shape (they may be mixed in one file):

```json
{"VariableID:a1b2/12:3": "Surface/Raised"}
{"Surface/Raised": "#F4F6F8", "spacing/sm": "8"}
```

- **id -> name** (exact). The plugin in [`figma-plugin/`](../../figma-plugin)
  writes it: it collects the variable ids bound in the selection (or the
  current page) and resolves each with the Plugin API, which reads variables
  on every plan. The ids are the ones the REST API puts in `boundVariables`,
  library variables included, so no matching is involved.
- **name -> value** (e.g. the Figma MCP server's `get_variable_defs`): a
  property gets the name of the one variable with exactly its value.

Rules for both:

- Only colour and length properties bound to a variable are named; a value
  typed in gets no name. Type is not named: one text style binds several
  variables.
- A named style on the layer wins; an id entry wins over value matching.
- Two variables with the same value leave the property unnamed (ambiguous).
- Colours are `#RRGGBB` or `#RRGGBBAA` (alpha last); other values are ignored.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| REST + personal token | consuming Figma's MCP server | plumb would need an MCP client plus the desktop app or OAuth; that server returns code-shaped context, not raw nodes; REST works in CI |
| `--figma-json` offline input | token-only | tests, air-gapped use, and agents that already hold the JSON |
| Token via env only | `--token` flag | flags leak into shell history and logs |
| No role heuristics | name-based role detection | prior art showed these are the main false-positive source |

## Metrics
Fixture frames: 100% of visible text, container, component and icon nodes produce an element; 0 network calls on a warm cache.
