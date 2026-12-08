#!/usr/bin/env bash
# Re-verify the PR #59 head 919ceac Provider evidence READ live.
#
# Starts the identity-matched Owner lab with the durable receipts of the
# canonical issue #58 live run, runs the fixed Provider build, invokes
# MAS.RECEIPT_QUERY for the canonical receipt (scope-bearing invocation and
# legacy occurrence-only invocation), and independently reads the same receipt
# from the Owner over h2c. Every byte of evidence is real; tokens are redacted.
set -uo pipefail

HERE="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
BASE="$(cd -- "$HERE/../../.." && pwd -P)"
OUT=${OUT:-$BASE/artifacts/issue58/live-20261208/receipt-query-fixed}
WORK=${WORK:-/tmp/provider-receipt-fixed}
ENVROOT=${ENVROOT:-/tmp/env-main}
PROVIDER_BIN=${PROVIDER_BIN:-/tmp/provider-live/ca-client-tools-fixed}
RECEIPTS_DIR=${RECEIPTS_DIR:-/tmp/provider-live/receipts-live}
MAS_ORIGIN=${MAS_ORIGIN:-http://10.30.20.4:7777}
TOKEN=${OPENAMSM_ORCH_TOKEN:-change-me}
QUERY_TOKEN=${OPENAMSM_QUERY_TOKEN:-change-me}
SUPI=imsi-999700000000001
PSI=6
ORIGINAL=occ-provider-live-upn-modify-qos-delta-final-01
EXPECTED_BUILD=sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b
EXPECTED_HEAD=919ceac73de34484accffdf46f85145a3f30f7ff

rm -rf "$WORK"; mkdir -p "$OUT" "$WORK"
RUNLOG="$OUT/run.log"; : > "$RUNLOG"
say() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" | tee -a "$RUNLOG"; }
fail() { say "FAIL: $*"; printf 'FAIL: %s\n' "$*" >> "$OUT/run.log"; cleanup; exit 1; }

cleanup() {
  [ -s "$WORK/pids" ] || return 0
  while read -r pid; do kill "$pid" 2>/dev/null || true; done < "$WORK/pids"
  rm -f "$WORK/pids"
}
trap cleanup EXIT INT TERM

say "=== 0. pins ==="
[ -x "$PROVIDER_BIN" ] || fail "fixed Provider binary missing"
[ -d "$RECEIPTS_DIR" ] || fail "receipt dir missing: $RECEIPTS_DIR"
command -v curl >/dev/null || fail "curl missing"
sha256sum "$PROVIDER_BIN" > "$OUT/provider-fixed-sha256.txt"
go version -m -v "$PROVIDER_BIN" > "$OUT/provider-fixed-buildinfo.txt" 2>&1 || true
# The WSL checkout's .git file carries a Windows gitdir path, so read the
# embedded build VCS revision instead of shelling out to git in WSL.
BUILT_HEAD="${PROVIDER_HEAD:-}"
[ -n "$BUILT_HEAD" ] || fail "PROVIDER_HEAD (the built PR #59 source head) is required"
[ "$BUILT_HEAD" = "$EXPECTED_HEAD" ] \
  || fail "fixed Provider source head ($BUILT_HEAD) != PR #59 head $EXPECTED_HEAD"
echo "$BUILT_HEAD" > "$OUT/provider-source-head.txt"
sha256sum   "$BASE/internal/openamsm/smf/mas/receipt.go"   "$BASE/internal/providerapp/runtime.go"   "$BASE/internal/catalog/typed_mas.go"   > "$OUT/provider-source-file-sha256.txt"
{
  echo "run_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "provider_head=$EXPECTED_HEAD"
  echo "provider_bin=$PROVIDER_BIN"
  echo "receipts_dir=$RECEIPTS_DIR"
  echo "mas_origin=$MAS_ORIGIN"
  echo "orch_token=<redacted>"
  echo "query_token=<redacted>"
  echo "deployment_id=urn:connectionagent:deployment:ac-lab"
  echo "owner_instance_id=urn:openamsm:owner-instance:smf-local-wsl"
  echo "original_invocation_id=$ORIGINAL"
  echo "scope=$SUPI psi=$PSI"
  echo "envroot=$ENVROOT"
  echo "go=$(go version 2>&1)"
} > "$OUT/environment.txt"
cat "$OUT/provider-fixed-sha256.txt" | tee -a "$RUNLOG"

say "=== 1. reset lab, render identity-matched receipt profile ==="
( cd "$ENVROOT" && sudo ./bin/env-openamsm stop --profile local ) >>"$RUNLOG" 2>&1 || true
sudo rm -f "$ENVROOT"/.runtime/state/run/*.json 2>/dev/null || true
( cd "$ENVROOT" && ENV_OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" ./bin/env-openamsm configure --profile local ) >>"$RUNLOG" 2>&1 || tail -2 "$RUNLOG"
SMF_YAML="$ENVROOT/.runtime/config/openamsm/local/smf.yaml"
cp "$SMF_YAML" "$OUT/smf-baseline.yaml"
python3 "$HERE/scripts/patch-smf-orchestration.py" "$SMF_YAML" "$TOKEN" | tee -a "$RUNLOG" || fail "orchestration overlay failed"
cp "$SMF_YAML" "$OUT/smf-config-used.yaml"
grep -q 'plan_provider: local' "$SMF_YAML" || fail "lab profile is not local-plan"

say "=== 2. start the real Owner with the canonical durable receipts ==="
( cd "$ENVROOT" && sudo env \
    OPENAMSM_MAS_RECEIPT_DIR="$RECEIPTS_DIR" \
    OPENAMSM_BUILD_IDENTITY="$EXPECTED_BUILD" \
    ./bin/env-openamsm start --profile local ) > "$WORK/runtime-start.log" 2>&1
grep -q 'full-5gc processes started' "$WORK/runtime-start.log" || fail "lab did not start"
for _ in $(seq 1 200); do ss -lnt 2>/dev/null | grep -q '10.30.20.4:7777' && break; sleep 0.2; done
sleep 2
SMF_PID="$(python3 -c 'import json;print(json.load(open("'"$ENVROOT"'/.runtime/state/run/smf.json"))["pid"])')"
{
  echo "smf_pid=$SMF_PID"
  sudo cat "/proc/$SMF_PID/environ" | tr '\0' '\n' \
    | grep -E 'OPENAMSM_(MAS_RECEIPT_DIR|BUILD_IDENTITY)'
} > "$OUT/owner-process-environment.txt"
grep -qF "OPENAMSM_MAS_RECEIPT_DIR=$RECEIPTS_DIR" "$OUT/owner-process-environment.txt" \
  || fail "SMF did not receive the receipt dir"
grep -qF "OPENAMSM_BUILD_IDENTITY=$EXPECTED_BUILD" "$OUT/owner-process-environment.txt" \
  || fail "SMF did not receive the pinned build identity"
SMF_LOG="$ENVROOT/.runtime/state/log/smf.log"
wc -c "$SMF_LOG" > "$WORK/smf-offset.txt"

say "=== 3. fixed Provider: initialize, catalog, MAS.RECEIPT_QUERY ==="
python3 "$HERE/scripts/provider-receipt-query-fixed.py" \
  --provider "$PROVIDER_BIN" --out "$OUT" \
  --mas-origin "$MAS_ORIGIN" --orch-token "$TOKEN" --query-token "$QUERY_TOKEN" \
  > "$WORK/provider.stdout.json" 2> "$WORK/provider.stderr.log" \
  || fail "provider receipt-query driver failed"
cat "$WORK/provider.stdout.json" | tee -a "$RUNLOG"
cp "$WORK/provider.stderr.log" "$OUT/provider-driver.stderr.log" 2>/dev/null || true

say "=== 4. independent Owner durable-receipt read (h2c) ==="
curl -sS --http2-prior-knowledge --max-time 10 \
  -H 'Content-Type: application/json' -H "x-openamsm-orch-token: $TOKEN" \
  -d "{\"originalInvocationId\":\"$ORIGINAL\",\"deploymentId\":\"urn:connectionagent:deployment:ac-lab\",\"ownerInstanceId\":\"urn:openamsm:owner-instance:smf-local-wsl\",\"ue_identity\":\"$SUPI\",\"psi\":$PSI}" \
  "$MAS_ORIGIN/nsmf-mas-orchestration/v1/receipt" > "$OUT/owner-receipt-direct.json" 2>"$OUT/owner-receipt-direct.err" || true
if command -v python3 >/dev/null; then
  python3 - "$OUT/owner-receipt-direct.json" "$OUT/owner-receipt-direct-summary.json" <<'PY'
import json, sys
from pathlib import Path
try:
    doc = json.loads(Path(sys.argv[1]).read_text())
    receipt = doc.get("receipt") or {}
except Exception as error:  # noqa: BLE001
    doc, receipt = {"error": f"{type(error).__name__}: {error}"}, {}
summary = {"receiptId": receipt.get("receiptId"), "state": receipt.get("state"),
           "phase": receipt.get("phase"),
           "originalInvocationId": receipt.get("originalInvocationId"),
           "ownerBuildIdentity": (receipt.get("owner") or {}).get("buildIdentity"),
           "raw": doc}
Path(sys.argv[2]).write_text(json.dumps(summary, indent=2) + "\n")
print(json.dumps({k: summary[k] for k in
                  ("receiptId", "state", "phase", "originalInvocationId",
                   "ownerBuildIdentity")}, indent=2))
PY
fi

say "=== 5. Owner-side log window (did the Provider reach the Owner?) ==="
SMF_OFF=$(awk '{print $1}' "$WORK/smf-offset.txt")
tail -c +$((SMF_OFF + 1)) "$SMF_LOG" > "$OUT/smf-window.txt"
grep -aiE 'receipt|reconcile|mas-orchestration|r-pa|error' "$OUT/smf-window.txt" > "$OUT/smf-receipt-lines.txt" 2>/dev/null || true

say "=== 6. stop lab, restore config, clean processes ==="
cleanup
( cd "$ENVROOT" && sudo ./bin/env-openamsm stop --profile local ) >>"$RUNLOG" 2>&1 || true
sudo rm -f "$ENVROOT"/.runtime/state/run/*.json 2>/dev/null || true
( cd "$ENVROOT" && ENV_OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" ./bin/env-openamsm configure --profile local ) >>"$RUNLOG" 2>&1 || true
trap - EXIT INT TERM
ps -eo args | grep -E 'open5gs-|ca-client-tools provider serve' | grep -v grep > "$OUT/leftover-processes.txt" 2>/dev/null || true

say "=== 7. package ==="
( cd "$OUT" && find . -type f ! -name SHA256SUMS ! -name run.log -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS ) || true
python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));sys.exit(0 if d.get("verdict")=="PASS" else 1)' \
  "$OUT/receipt-query-fixed-result.json" 2>/dev/null
RC=$?
say "result: $(python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(d.get("verdict"),d.get("failedChecks"))' "$OUT/receipt-query-fixed-result.json" 2>/dev/null || echo unknown)"
say "evidence: $OUT"
say "done rc=$RC"
exit "$RC"
