#!/usr/bin/env bash
# Print the SMF log window (ANSI stripped) plus receipt-dir state.
# Usage: show-smf-window.sh [lines] [env-root] [receipt-dir]
set -uo pipefail
LINES="${1:-120}"
ENVROOT="${2:-/tmp/env-main}"
RECEIPTS="${3:-/tmp/provider-live/receipts}"

LOG="$ENVROOT/.runtime/state/log/smf.log"
echo "=== smf.log tail ($LINES) ==="
tail -n "$LINES" "$LOG" | sed -e 's/\x1b\[[0-9;]*m//g' | grep -v '^$'
echo "=== receipt dir: $RECEIPTS ==="
ls -la "$RECEIPTS" 2>/dev/null || echo "(missing)"
