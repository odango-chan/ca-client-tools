#!/usr/bin/env bash
# Start the Mock AMF peer on the Scheme-C hold scenario in the background and
# wait until the established session reaches the explicit `await-control`
# barrier. Exits 0 only when the peer reports the barrier event.
set -uo pipefail

OUT="${OUT:-/tmp/provider-live}"
HERE="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
SCENARIO="${SCENARIO:-$HERE/mock-amf-scheme-c-hold.yaml}"
MOCK="${MOCK:-$OUT/mock-amf-linux}"
PEER=http://127.0.0.1:18092

mkdir -p "$OUT"
rm -f "$OUT/mock-amf-result.json" "$OUT/mock-amf.log" "$OUT/mock-amf.pid"
nohup "$MOCK" run --config "$SCENARIO" --json \
  > "$OUT/mock-amf-result.json" 2> "$OUT/mock-amf.log" &
echo $! > "$OUT/mock-amf.pid"

for _ in $(seq 1 120); do
  if curl -s --http2-prior-knowledge --max-time 3 "$PEER/mock-amf/v1/events" \
      2>/dev/null | grep -q 'scenario.await_control'; then
    echo "BARRIER_REACHED"
    curl -s --http2-prior-knowledge --max-time 5 "$PEER/mock-amf/v1/sessions" \
      > "$OUT/peer-sessions-at-barrier.json" 2>/dev/null || true
    curl -s --http2-prior-knowledge --max-time 5 "$PEER/mock-amf/v1/events" \
      > "$OUT/peer-events-at-barrier.json" 2>/dev/null || true
    exit 0
  fi
  if ! kill -0 "$(cat "$OUT/mock-amf.pid")" 2>/dev/null; then
    echo "MOCK_AMF_EXITED_EARLY"
    tail -20 "$OUT/mock-amf.log" || true
    exit 1
  fi
  sleep 1
done
echo "BARRIER_TIMEOUT"
tail -20 "$OUT/mock-amf.log" || true
exit 1
