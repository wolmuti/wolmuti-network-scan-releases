#!/usr/bin/env bash
# Takes the previous version from the history of the repository, to try the
# update button: only the current version stays in the main branch.
set -euo pipefail
OLD=v0.1.0-beta.5 COMMIT=b8a0c7b
FULL=$(git rev-parse "$COMMIT^{commit}" 2>/dev/null) || { echo "fetch the whole history first"; exit 1; }
[ -d "$OLD" ] || git archive "$FULL" "$OLD" | tar x
echo "$OLD"
