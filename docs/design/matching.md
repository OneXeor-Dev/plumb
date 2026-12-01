# Matching

## Why
A designer who named a style `Title/S` meant the role, not the numbers. Names survive value drift; values are the fallback when no name exists.

## What
For each element property: `match ∈ {name, value, ambiguous, off-scale, none}`, plus the token(s) per platform and evidence.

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

## Decisions
| Chosen | Rejected | Reason |
|---|---|---|
| Suffix word-list equality | fuzzy/edit distance | fuzzy matching is guessing |
| Exact value equality | ±1 tolerance | a 1px miss is exactly the defect the tool exists to catch |
| Ambiguous = report all | pick first/shortest | never guess a name |
| Compare only properties both sides state | default letter spacing 0 | no silent defaults |

## Metrics
Fixture corpus: 100% of labelled elements get the labelled outcome; 0 wrong names (a wrong name is a release blocker; `ambiguous`/`none` is acceptable).
