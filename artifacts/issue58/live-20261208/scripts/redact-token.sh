#!/usr/bin/env bash
# Redact the lab token value from captured evidence files (the token itself is
# a lab placeholder; evidence must carry the literal <lab-orch-token> marker).
set -euo pipefail
OUT="${1:-/mnt/c/Users/z00587616/Documents/ConnectionAgent/_wt-provider59/artifacts/issue58/live-20261208}"
TOKEN_VALUE="${2:-change-me}"
PLACEHOLDER="<lab-orch-token>"

cd "$OUT"
files=$(grep -rl -- "$TOKEN_VALUE" . 2>/dev/null | grep -v '^./scripts/' | grep -v 'run-provider-live.sh' | grep -v 'README.md' || true)
if [ -n "$files" ]; then
  for file in $files; do
    if grep -q -- "$TOKEN_VALUE" "$file"; then
      sed -i "s|$TOKEN_VALUE|$PLACEHOLDER|g" "$file"
      echo "redacted: $file"
    fi
  done
else
  echo "no captured evidence contains the token value"
fi
sha256sum smf-baseline.yaml smf-config-used.yaml > smf-config-sha256.txt 2>/dev/null || true
