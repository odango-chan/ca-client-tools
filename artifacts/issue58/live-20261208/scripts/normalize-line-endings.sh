#!/usr/bin/env bash
# Normalize CRLF line endings to LF for harness scripts copied from the M1
# evidence bundle, so the committed bytes match the recorded SHA256SUMS.
set -euo pipefail
cd "${1:-/mnt/c/Users/z00587616/Documents/ConnectionAgent/_wt-provider59/artifacts/issue58/live-20261208}"
for file in "$@"; do :; done
shift || true
for file in scripts/patch-smf-scheme-c.py scripts/patch-smf-trace-debug.py; do
  python3 - "$file" <<'PY'
import sys
from pathlib import Path
path = Path(sys.argv[1])
data = path.read_bytes()
normalized = data.replace(b"\r\n", b"\n")
if normalized != data:
    path.write_bytes(normalized)
    print(f"normalized: {path}")
else:
    print(f"already LF: {path}")
PY
done
