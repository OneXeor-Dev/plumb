# Output

## Why
Agents need stable JSON; people need one screen of text. Both come from the same structs.

## What
Top level (`--json`), `schema: 1`:

| Field | Type | Notes |
|---|---|---|
| `source` | `{figma_key, nodes[], version, cache}` | key omitted with `--figma-json` |
| `discovery` | `[{platform, category, status, count, files[], unresolved[]}]` | status: `found`/`none`/`partial`; categories `type`, `colour`, `spacing`, `radius`, `dimension`, `icon`, `component`, and `icon_size` when a contract declares it |
| `situations` | `[{platform, category, situation}]` | |
| `elements` | `[Element]` | |
| `drift` | `[Drift]` | see situations.md |
| `ds_candidates` | `[{category, value, nodes[]}]` | |
| `findings` | `[Finding]` | `check` only |
| `checks` | `[{element_id, prop, platform, state, reason?}]` | `check` only; state `ok`/`finding`/`not-checked` |
| `summary` | `{elements, ok, findings, not_checked}` | `check` only; elements by final state |
| `contract` | string | the design-system contract used; omitted without one |
| `warnings` | `[{kind, element_id, path, prop, platform?, value, token?, code_value?}]` | contract only; kind `nearest`, `not-mapped`, `off-scale` (policy `error`) |

`Element`:

| Field | Notes |
|---|---|
| `id`, `path`, `kind` | Figma node id, layer path, `text`/`container`/`icon`/`image`/`component` |
| `text` | characters of a text element |
| `props[]` | `{prop, value, figma_name?, variable_id?, refs: {android?: Ref, ios?: Ref}, plan?: {android?, ios?}}`; prop ∈ `type`, `fill`, `stroke`, `padding_top/right/bottom/left`, `gap`, `radius`, `component`, `icon` (icon identity, only when known); `plan` is written by the caller: the token to use on that platform |
| `anchors` | `{android, ios}`: empty from `matrix`; the caller writes `path#Symbol`; `check` output shows the anchor used, `file:line (text)` when derived from the text |

`Ref`: `{match, token?, value?, file?, line?, candidates[]?}`; `match` adds `nearest` and `mapped` under a contract.

`Finding`: `{rule, element_id, path, prop, platform, expected: {token?, value, figma_name?, candidates?}, actual: {token?, value?, file?, line?}, message}`. Several padding sides wrong through one usage are one finding on `padding`.

Text output: a situation line, the element table, drift, then questions (off-scale, ambiguous), then, with a contract, `contract <path>: nearest N, not mapped N, off-scale N` and one line per warning. Sorting is stable (frame order, then prop) so outputs diff cleanly.

Exit codes: `0` success with no findings; `1` findings (`check`); `2` usage or input error. `matrix` exits 0 even with drift, because drift is information.

## Decisions
One schema for both commands (check output = matrix + findings). Schema version is bumped on breaking change. No colour or emoji in text output.

## Metrics
JSON validates against the published schema file in CI; golden text and JSON are byte-stable across runs.
