#!/usr/bin/env bash
# Takes the previous versions from the history of the repository, to try the
# update button: only the current version stays in the main branch.
set -euo pipefail
for x in v0.1.0-beta.5:b8a0c7b v0.1.0-beta.6:de7d71b; do
  OLD=${x%:*}; FULL=$(git rev-parse "${x#*:}^{commit}" 2>/dev/null) || { echo "fetch the whole history first" >&2; exit 1; }
  [ -d "$OLD" ] || git archive "$FULL" "$OLD" | tar x
  echo "$OLD"
done
