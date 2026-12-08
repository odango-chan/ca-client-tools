#!/usr/bin/env bash
set -u
LOG=/tmp/provider-live/build-no0025.log
echo "lines=$(wc -l < "$LOG")"
for pat in "recreating staged source" "applying 00" "ninja: build stopped" "Linking target" "installing" "build patch identity"; do
  n=$(grep -a -c -F "$pat" "$LOG" 2>/dev/null || true)
  echo "count[$pat]=$n"
done
echo "--- head of phase markers ---"
grep -a -n -E "^\[(INFO|PASS|FAIL)\]" "$LOG" | head -40
