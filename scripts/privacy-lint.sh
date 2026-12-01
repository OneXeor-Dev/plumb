#!/usr/bin/env bash
# Fails when tracked files contain data that must never be public:
# real Figma file links, Figma tokens, or any term from a private deny-list
# passed in PLUMB_DENYLIST (newline-separated, set as a CI secret; the list
# itself is never committed). Synthetic fixture keys start with FIXTUREKEY.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
status=0
files=$(git ls-files | grep -v '^scripts/privacy-lint.sh$')

if hits=$(echo "$files" | xargs grep -nIE 'figma\.com/(file|design|proto)/[A-Za-z0-9]{10,}' | grep -v 'figma\.com/[a-z]*/FIXTUREKEY'); then
  echo "privacy-lint: real Figma links:"; echo "$hits"; status=1
fi
if hits=$(echo "$files" | xargs grep -nIE 'figd_[A-Za-z0-9_-]{10,}'); then
  echo "privacy-lint: Figma tokens:"; echo "$hits"; status=1
fi
if [ -n "${PLUMB_DENYLIST:-}" ]; then
  while IFS= read -r term; do
    [ -z "$term" ] && continue
    if echo "$files" | xargs grep -nIiF -- "$term" >/dev/null; then
      echo "privacy-lint: a deny-listed term was found (term not printed)"; status=1
    fi
  done <<< "$PLUMB_DENYLIST"
fi
[ $status -eq 0 ] && echo "privacy-lint: ok"
exit $status
