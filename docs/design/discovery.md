# Design-system discovery in code

## Why
Requiring a hand-written token map is the reason such tools are not adopted. The DS is already written down in the repo.

## What
Output is a `TokenSet`: tokens `{category, name, qualifiedName, value, file, line, platform}` plus a component inventory `{name, file, line, platform}`.

| Platform | Category | Patterns recognised |
|---|---|---|
| Compose | type | `Typography(name = TextStyle(...))`, `val name = TextStyle(...)`, data-class instances whose properties are `TextStyle` |
| Compose | colour | `lightColorScheme(...)`/`darkColorScheme(...)` args, `val name = Color(0xAARRGGBB)` in objects/classes/top level |
| Compose | spacing, radius | `val name = N.dp` inside an object/class, `RoundedCornerShape(N.dp)` vals; the category comes from the enclosing declaration or file name containing the words space/spacing/padding/dimen or radius/corner/shape, otherwise `dimension` (eligible for both) |
| Compose | component | `@Composable fun Name(` or `fun Receiver.Name(`, public or internal, name upper-case; previews (an annotation starting with `Preview`) excluded |
| Android | icon | files directly in `res/drawable*/` or `composeResources/drawable*/`: vector XML (root `<vector>`), `.png`, `.webp`, `.jpg`, `.svg`; `R.drawable.x` / `Res.drawable.x`; `mipmap*` excluded |
| Android resources | colour, spacing, radius | `res/values*/colors.xml` `<color name>`, `res/values*/dimens.xml` `<dimen name>` (`dp`; category by the same word rule); qualifiers such as `values-night` kept as modes |
| Kotlin Multiplatform DS | all | declarations in a `commonMain` source set count for Android, and also for iOS (except components: a composable is not a SwiftUI view) when Swift code in the repo references the declaration that holds them (the object or factory function, or `<File>Kt` for a top-level declaration) |
| SwiftUI | type | `static let name = Font.system(size:weight:)` / `.custom(_, size:)` in `extension Font` or enum/struct |
| SwiftUI | colour | `static let name = Color(...)` (hex/RGB literals), `.xcassets/**/*.colorset/Contents.json` |
| SwiftUI | spacing, radius | `static let name: CGFloat = N` in enum/struct, same category rule |
| SwiftUI | component | non-private `struct Name: … View …` (preview providers conform to `PreviewProvider`, not `View`) |
| iOS | icon | `*.imageset`, `*.symbolset` in an asset catalog; name = the set name |

## How
- A small hand-written lexer per language produces tokens with positions and handles comments, string literals and balanced brackets. Patterns run over the token stream, not regex over raw text.
- Aliases (`val screenEdge = md`) are resolved by fixpoint within the file set; unresolved ones are listed.
- Values are literals or simple aliases only. A computed value (`base * 2`, function call) is recorded as `value: unresolved` with file:line and is excluded from value matching, never estimated.
- Light and dark schemes are kept as separate modes; matching uses the mode named by the Figma variable mode, else light, and states it in the output.
- The scan covers the whole repo minus build output and VCS-ignored paths. `--repo` repeats: a design system split between an app and a shared library is discovered from both. Paths are relative to the first root; files of other roots are reported as the root joined with the relative path, and anchors into them use that form.
- A discovery report is always emitted: per platform × category `found N at <files>`, `none`, or `partial: K unresolved`.

- A design-system contract (contract.md) can name the files of each role, inside or outside the repository; a configured category is then read only from them.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Hand lexer + token-stream patterns | tree-sitter bindings | the Go bindings compile C, so they need cgo, which breaks the static binary, simple cross-compilation and `go install` |
| Hand lexer | regex on raw text | breaks on comments, strings and nesting; the lexer is ~200 lines per language |
| Hand lexer | shelling out to the Kotlin/Swift compilers | needs toolchains, slow |
| Category from enclosing declaration | category from value range | a number does not say what it is |
| Unresolved reported | best-effort evaluation | no silent guesses |

Revisit the parser choice if the recall target below is missed for parser reasons.

## Metrics
On fixture projects: 100% of declared tokens discovered with correct value and line; 0 tokens invented; every unsupported declaration appears in `unresolved`.
