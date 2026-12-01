# Privacy rules for contributors

## Why
plumb is developed against real projects. None of their data may reach the public repo.

## What
Never commit, in code, tests, docs, issues, commit messages or examples:
- real Figma file keys, node ids, URLs or exported JSON;
- company, product, project or person names;
- real brand colours, fonts tied to a brand, real component or token names taken from a private DS;
- screenshots or paths from a private repo.

## How
- Fixtures are hand-written and synthetic: keys like `FIXTUREKEY000`, ids like `1:12`, neutral names (`Title/S`, `Surface/Raised`, `PrimaryButton`).
- Cache lives in the user cache dir; `.gitignore` covers `*.figma.json` and `.plumb-private/`.
- CI check `privacy-lint` fails on:
  - a Figma URL;
  - a 22-character alphanumeric token outside `testdata/` allow-listed fixture keys;
  - any term from a deny-list supplied via a CI secret (the list itself is not in the repo).
- Bug reports must reproduce on a synthetic fixture; the issue template says so.

## Decisions
Dogfood results are recorded as counts only (see testing.md), never as examples.

## Metrics
`privacy-lint` is green on every commit; 0 privacy incidents.
