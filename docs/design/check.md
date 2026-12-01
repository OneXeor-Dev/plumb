# Check

## Why
Reading the matrix does not guarantee following it. The check must be trusted, so it reports only what it can prove.

## What
Inputs: a matrix file, the repo, and anchors. An **anchor** ties an element to code: `android: path.kt#Symbol`, `ios: path.swift#Symbol`. Anchors live in the matrix file itself. `matrix` emits them empty, and the caller (developer or agent) fills them. A filled matrix may also override the chosen token per row; that file is the **plan**.

Automatic anchors (no caller input): a text element whose `characters` equals a string literal in the platform's source files, or the value of a string resource (`strings.xml` referenced as `R.string.key`/`Res.string.key`; `.strings` referenced by its key literal), when exactly one place uses it. The site is the call drawing the text: the innermost enclosing call whose callee starts with an upper-case letter (composables, SwiftUI views; lower-case helpers such as `stringResource` are climbed out of) plus the modifier chain after it.

| Rule | Fires when | False-positive guard |
|---|---|---|
| `PLAN_TOKEN` | plan row names a token whose value ≠ the Figma value while an exact token exists, or names an unknown token | pure data comparison |
| `WRONG_TOKEN` (type, colour, spacing, radius) | the anchored symbol uses tokens of that category and none is the expected one | fires only if the symbol has exactly one usage site of that category, or the plan row names the property; otherwise `not-checked: ambiguous site` |
| `LITERAL` | the anchored symbol uses a raw literal where an expected token exists; in `figma-only`/`none`, a literal ≠ the Figma value | same single-site guard |
| `WRONG_ICON` | the asset/glyph referenced in the anchored symbol ≠ icon identity | only when the identity is known and the asset name matches by the name rules |
| `REIMPLEMENTED` | the element is an instance of a component whose name matches a discovered code component; the anchored symbol does not call it and the diff/scope declares a new component | requires a unique name match and an explicit anchor |
| `PARITY` | Android and iOS code of one element resolve to different values | both sides resolved to a value, and neither side already has a finding on that property; names are not compared, each platform's DS may name the same value differently |
| `UNANCHORED` (info) | an element has no anchor | never an error; counted in coverage |

## How
- Symbol body = balanced-bracket extent of the named function/struct, via the same lexer.
- Usage extraction is over token streams, per property: type `style =`/`textStyle =` (Compose), `.font(` (SwiftUI); text fill `color =`, `.foregroundColor(`/`.foregroundStyle(`; container fill `background(`, `containerColor =`, `.background(`/`.fill(`; padding `padding(`/`PaddingValues(`, `.padding(` (edge sets such as `.horizontal` are skipped); gap `Arrangement.spacedBy(`, `spacing:`; radius `RoundedCornerShape(`, `clip(`, `shape =`, `.cornerRadius(`, `cornerRadius:`. Stroke and component props are not checked in v0.2.
- A value is a reference (`Spacing.md`, `MaterialTheme.typography.titleSmall`, `.titleSmall`, `colorResource(R.color.x)`, `Color("Asset")`) resolved to a discovered token by its last name part, narrowed by qualified-name suffix when several share it; a literal (`12.dp`, `12`, `Color(0xFF112233)`); or computed, which is not checked.
- Expected token: the plan's token for the platform, else the matched token (name or value). Using an alias of it is ok. With no single expected token: an ambiguous match accepts any token with the Figma value; an off-scale value is not checked (it is a design question, already listed by `matrix`); a literal equal to the Figma value is ok only where no token has that value.
- Every finding carries both pieces of evidence: Figma node id + name + value, and code file:line + token + value.
- Every element ends in exactly one state: `ok`, `finding`, `not-checked: <reason>`. The summary prints all three counts. There is no flag to suppress a rule; a rule that cannot meet 0 false positives on the corpus ships disabled in code, not hidden by an option.
- Measured-layout checks (rendered bounds vs frame, shared insets) are a later phase; they need snapshot-test output and are out of v0.x source checks.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Explicit or text-derived anchors | guessing which code draws which layer | guessing produces false positives |
| "Not checked" as a visible state | flagging everything unverifiable | honesty about coverage beats noise |
| Plan = filled matrix | free-form plan parsing | deterministic and diffable |

## Metrics
Fixture corpus: every seeded defect found (recall 100% on anchored elements); 0 findings on clean fixtures; private dogfood: 0 false findings over a full run before a rule is enabled.
