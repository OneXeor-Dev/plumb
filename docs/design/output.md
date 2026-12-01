# Output

## Why
Agents need stable JSON; people need one screen of text. Both come from the same structs.

## What
Top level (`--json`), `schema: 1`:

| Field | Type | Notes |
|---|---|---|
| `source` | `{figma_key, nodes[], version, cache}` | key omitted with `--figma-json` |
| `discovery` | `[{platform, category, status, count, files[], unresolved[]}]` | status: `found`/`none`/`partial` |
| `situations` | `[{platform, category, situation}]` | |
| `elements` | `[Element]` | |
| `drift` | `[Drift]` | see situations.md |
| `ds_candidates` | `[{category, value, nodes[]}]` | |
| `findings` | `[Finding]` | `check` only |
| `summary` | `{elements, ok, findings, not_checked}` | `check` only |

`Element`:

| Field | Notes |
|---|---|
| `id`, `path`, `kind` | Figma node id, layer path, `text`/`container`/`icon`/`image`/`component` |
| `props[]` | `{prop, value, figma_name?, android: Ref, ios: Ref}`; prop ∈ `type`, `fill`, `stroke`, `padding`, `gap`, `radius`, `icon`, `component` |
| `anchors` | `{android?, ios?}` as `path#Symbol` |

`Ref`: `{match, token?, value?, file?, line?, candidates[]?}`.

`Finding`: `{rule, element_id, prop, platform, expected: {token?, value, figma_name?}, actual: {token?, value, file, line}, message}`.

Text output: a situation line, the element table, drift, then questions (off-scale, ambiguous). Sorting is stable (frame order, then prop) so outputs diff cleanly.

Exit codes: `0` success with no findings; `1` findings (`check`); `2` usage or input error. `matrix` exits 0 even with drift, because drift is information.

## Decisions
One schema for both commands (check output = matrix + findings). Schema version is bumped on breaking change. No colour or emoji in text output.

## Metrics
JSON validates against the published schema file in CI; golden text and JSON are byte-stable across runs.
