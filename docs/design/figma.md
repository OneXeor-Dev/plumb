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
- **Variables endpoint 403** (any plan below Enterprise): recorded as `variables: unavailable (403)`; variable-bound properties are matched by value and each is marked `variable name unavailable` in the output. An import of a variables JSON exported by a Figma plugin is a later option.
- **Walk:** skip invisible nodes and masks.
- **Kind:**
  - `TEXT` → text. A `TEXT` is an icon when its characters are all private-use code points (identity unknown), or one lower-case ligature name (`[a-z0-9_]+`) in a font whose family contains `icons` or `symbols` (identity = the characters).
  - `INSTANCE` whose visible subtree is vector-only → icon; identity = the component set name, else the component name. Vector-only: every visible leaf is a shape (`VECTOR`, `BOOLEAN_OPERATION`, `ELLIPSE`, `LINE`, `STAR`, `REGULAR_POLYGON`, `RECTANGLE`), at least one is a vector, and there is no text, nested instance or image.
  - Any other `INSTANCE` → component; its inner values are not expanded unless `--expand`, because the instance is drawn by a DS component.
  - `VECTOR`/`BOOLEAN_OPERATION`, or a vector-only frame or group without auto-layout, outside an instance → icon with unknown identity: a layer name is not an icon name.
  - An icon's shapes are not elements.
  - Frames with auto-layout or own fill/stroke/radius → container.
  - `IMAGE` fill → image.
- Layer structure is reported as a path only; plumb infers no roles (button, input) from names.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| REST + personal token | consuming Figma's MCP server | plumb would need an MCP client plus the desktop app or OAuth; that server returns code-shaped context, not raw nodes; REST works in CI |
| `--figma-json` offline input | token-only | tests, air-gapped use, and agents that already hold the JSON |
| Token via env only | `--token` flag | flags leak into shell history and logs |
| No role heuristics | name-based role detection | prior art showed these are the main false-positive source |

## Metrics
Fixture frames: 100% of visible text, container, component and icon nodes produce an element; 0 network calls on a warm cache.
