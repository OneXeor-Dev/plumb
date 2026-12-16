# Matching

## Why
A designer who named a style `Title/S` meant the role, not the numbers. Names survive value drift; values are the fallback when no name exists.

## What
For each element property: `match ∈ {name, value, ambiguous, off-scale, none}` (plus `nearest` and `mapped` under a design-system contract), plus the token(s) per platform and evidence.

## How
**1. Name (when the Figma property has a style or variable name).**
- Normalise both sides to a word list: split on `/ . _ -`, spaces, case boundaries and letter/digit boundaries; lowercase.
- Size words are canonicalised through one closed table (`xs s m l xl` + `2xl…` ↔ `extrasmall small medium large extralarge`), the only alias list. Principle: T-shirt sizes are the one abbreviation scheme shared by Figma and code naming.
- A code token matches when its word list equals a *suffix* of the Figma path (`Text Styles/Title/S` → `[title small]` = `titleSmall`), within the same category, after dropping the config `prefix` if given.
- Exactly one match per platform → `name`. More than one → `ambiguous` (all listed). Zero → fall to value.

**2. Value (no name, or the name is unmatched).**
- Canonical values:
  - Lengths in Figma px = dp = pt (1x), rounded to 0.01. Principle: this removes float representation noise and nothing more.
  - Colours as 8-bit RGBA from `round(channel × 255)`, with paint opacity multiplied in.
  - Type as the tuple (size, lineHeight, weight); letter spacing and family are added only when both sides state them.
- Equality is exact. No tolerance, no rounding to a scale.
- One token with an equal value → `value`. Several → `ambiguous` with all candidates. None while the category has code tokens → `off-scale`: the output is a question with the nearest lower and higher token, and no name is chosen.

**3. Drift.** A `name` match whose canonical values differ → entry in `drift[]` (see situations.md). The name is still used.

**4. Cross-platform.** Android and iOS are matched independently; the matrix shows both; disagreement is visible, not resolved.

### Icons and components
Matched by name only; there is no value. A code name whose words equal the end of the Figma name's words is a match (`Icons/Arrow Back` → `arrow_back`, `Buttons/Primary Button` → `PrimaryButton`), longest first; several of the same length are ambiguous. Otherwise a code name that ends with the words of the Figma name's last segment (`Icons/Close` → `ic_close`) is a candidate only, always reported as ambiguous so the caller confirms it in the plan. No drift, no off-scale, no repeated-value candidates.

### Design-system contract
With a contract (contract.md) a configured category matches only its role's tokens. Under `policy.off_scale = "nearest+warn"` a value of such a category with no exact token gets `nearest` (the one closest token of the role, reported as a warning); under `error` it stays `off-scale` and fails `check`. A `[components]` entry gives `mapped`.

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Suffix word-list equality | fuzzy/edit distance | fuzzy matching is guessing |
| Exact value equality | ±1 tolerance | a 1px miss is exactly the defect the tool exists to catch |
| Ambiguous = report all | pick first/shortest | never guess a name |
| Compare only properties both sides state | default letter spacing 0 | no silent defaults |
| Last-segment words as candidates only | a list of icon prefixes (`ic`, `icon`, `btn`) | prefixes differ per project; a list is a guess, the plan confirms |

## Metrics
Fixture corpus: 100% of labelled elements get the labelled outcome; 0 wrong names (a wrong name is a release blocker; `ambiguous`/`none` is acceptable).
