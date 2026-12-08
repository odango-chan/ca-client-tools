#!/usr/bin/env bash
# Real cross-component acceptance: CA Provider v3.0.0 (PR #59 build) ->
# official Owner MAS 1.6.0 (real OpenAMSM SMF/UPF) over the wire.
#
# One real PDU session is established on the real lab stack, the Provider's
# typed READ is proven against the live Owner, and exactly one private typed
# MUTATION (UPN.MODIFY_QOS_DELTA, QFI 1 / 5QI 9 / GFBR 200+400 kbps /
# MFBR 500+1000 kbps) is dispatched through the Provider's own mutation
# binding. The Owner's durable receipt + commit proof and independent on-wire
# PFCP / SMF state are captured and strictly validated.
#
# Idempotent driver: every run re-renders the lab config from the pins, stops
# any stale runtime first, and leaves the WSL environment clean on exit.
#
# Reference topology (WSL2, env-openamsm local profile):
#   SMF 10.30.20.4:7777   SCP 10.30.20.200:7777   UPF 10.30.20.7
#   Mock AMF peer 127.0.0.1:18092, NW-Agent Scheme C facade 127.0.0.1:18091
#
# Usage: run-provider-live.sh [--keep-running] [--no-release] [--out DIR]
set -uo pipefail

HERE="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ENVROOT=${ENVROOT:-/tmp/env-main}
REPO=${REPO:-/mnt/c/Users/z00587616/Documents/ConnectionAgent/_wt-provider59}
OUT=${OUT:-$HERE}
PROVIDER_BIN=${PROVIDER_BIN:-/tmp/provider-live/ca-client-tools}
MOCK_AMF=${MOCK_AMF:-/tmp/m1-20261208/evidence/run-02/tools/mock-amf-linux}
VENV_PY=${VENV_PY:-/home/z00587616/d3-run/venv-h2/bin/python}
TOKEN=${OPENAMSM_ORCH_TOKEN:-change-me}
QUERY_TOKEN=${OPENAMSM_QUERY_TOKEN:-change-me}
MAS_ORIGIN=${MAS_ORIGIN:-http://10.30.20.4:7777}
SMF_STATE=${SMF_STATE:-http://10.30.20.4:9090/pdu-info}
UPF_METRICS=${UPF_METRICS:-http://10.30.20.7:9090/metrics}
DEPLOYMENT_ID=${DEPLOYMENT_ID:-urn:connectionagent:deployment:ac-lab}
OWNER_INSTANCE_ID=${OWNER_INSTANCE_ID:-urn:openamsm:owner-instance:smf-local-wsl}
SESSION_REF=${SESSION_REF:-provider-live-session-20261208}
ORIGINAL_INVOCATION_ID=${ORIGINAL_INVOCATION_ID:-occ-provider-live-upn-modify-qos-delta-01}
RELEASE_INVOCATION_ID=${RELEASE_INVOCATION_ID:-occ-provider-live-upn-delete-up-session-01}
# Published owner-mas-1.6.0 owner.buildIdentity = patch identity of
# 0001,0006-0024 (see contracts/owner/openamsm-mas/1.6.0/deployment-binding.yaml).
EXPECTED_OWNER_BUILD_IDENTITY=sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b
RECEIPTS_DIR=${RECEIPTS_DIR:-/tmp/provider-live/receipts-live}
WORK=${WORK:-/tmp/provider-live}
KEEP_RUNNING=0
DO_RELEASE=1

while (($#)); do
  case "$1" in
    --keep-running) KEEP_RUNNING=1; shift ;;
    --no-release) DO_RELEASE=0; shift ;;
    --out) OUT="$2"; shift 2 ;;
    *) echo "[FAIL] unknown argument: $1" >&2; exit 2 ;;
  esac
done

mkdir -p "$OUT" "$OUT/scripts" "$WORK" "$RECEIPTS_DIR"
chmod 777 "$RECEIPTS_DIR"
# Remove only this harness's own generated evidence, never scripts/ or README.
rm -rf "$OUT/owner-receipts"
rm -f "$OUT"/environment.txt "$OUT"/run.log "$OUT"/run-outcome.txt \
  "$OUT"/provider-*.json "$OUT"/provider-*.txt "$OUT"/provider-*.log \
  "$OUT"/owner-*.json "$OUT"/owner-*.txt "$OUT"/owner-*.log \
  "$OUT"/mutation-*.json "$OUT"/mutation-pfcp.pcap \
  "$OUT"/receipt-*.json "$OUT"/receipt-*.log \
  "$OUT"/pfcp-*.tsv "$OUT"/pfcp-*.txt "$OUT"/pfcp-*.log \
  "$OUT"/pdu-info-*.json "$OUT"/upf-metrics-*.txt \
  "$OUT"/peer-*.json "$OUT"/session-at-barrier.json \
  "$OUT"/nw-agent.log "$OUT"/mock-amf.log "$OUT"/mock-amf-result.json \
  "$OUT"/n4-association.txt "$OUT"/mas-trace.jsonl \
  "$OUT"/smf-baseline.yaml "$OUT"/smf-config-used.yaml "$OUT"/smf-config-sha256.txt \
  "$OUT"/smf-window.txt "$OUT"/smf-key-lines.txt "$OUT"/upf-window.txt "$OUT"/upf-key-lines.txt \
  "$OUT"/log-offsets.txt "$OUT"/leftover-processes.txt "$OUT"/release-*.json "$OUT"/release-*.tsv \
  "$OUT"/release-*.txt "$OUT"/release-*.log "$OUT"/release-pfcp.pcap \
  "$OUT"/RESULT-TABLE.md "$OUT"/result-summary.json "$OUT"/SHA256SUMS "$OUT"/owner-binary-sha256.txt \
  "$OUT"/owner-build-identity.txt "$OUT"/owner-process-environment.txt \
  "$OUT"/smf.log.failure "$OUT"/upf.log.failure
RUNLOG="$OUT/run.log"
: > "$RUNLOG"
say() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" | tee -a "$RUNLOG"; }
fail() {
  say "FAIL: $*"
  printf 'FAIL: %s\n' "$*" > "$OUT/run-outcome.txt"
  collect_tail
  cleanup
  exit 1
}
cleanup() {
  for pidfile in tcpdump.pid mock-amf.pid nw-agent.pid; do
    if [ -s "$WORK/$pidfile" ]; then
      kill "$(cat "$WORK/$pidfile")" 2>/dev/null || true
      rm -f "$WORK/$pidfile"
    fi
  done
  pkill -f 'tcpdump -i lo .*port 8805' 2>/dev/null || true
  pkill -f 'server.py --host 127.0.0.1 --port 18091' 2>/dev/null || true
  pkill -f 'mock-amf-linux run' 2>/dev/null || true
  if [ "$KEEP_RUNNING" = "0" ]; then
    ( cd "$ENVROOT" && sudo ./bin/env-openamsm stop --profile local ) >>"$RUNLOG" 2>&1 || true
    rm -f "$ENVROOT/.runtime/state/run/"*.json 2>/dev/null || true
    # Leave the lab config back at the pristine rendered local profile.
    ( cd "$ENVROOT" && ENV_OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" ./bin/env-openamsm configure --profile local ) >>"$RUNLOG" 2>&1 || true
  fi
}
collect_tail() {
  [ -d "$ENVROOT/.runtime/state/log" ] || return 0
  cp "$ENVROOT/.runtime/state/log/smf.log" "$OUT/smf.log.failure" 2>/dev/null || true
  cp "$ENVROOT/.runtime/state/log/upf.log" "$OUT/upf.log.failure" 2>/dev/null || true
}
trap 'cleanup' EXIT INT TERM

# --------------------------------------------------------------------------
say "=== 0. preflight and environment identity ==="
for cmd in curl jq tshark tcpdump python3 sudo ss; do
  command -v "$cmd" >/dev/null 2>&1 || fail "missing command: $cmd"
done
python3 -c 'import jsonschema' 2>/dev/null || fail "python3 jsonschema missing"
[ -x "$PROVIDER_BIN" ] || fail "Provider binary missing: $PROVIDER_BIN"
[ -x "$MOCK_AMF" ] || fail "Mock AMF binary missing: $MOCK_AMF (pin documented in README)"
[ -x "$VENV_PY" ] || fail "NW-Agent venv python missing: $VENV_PY"
[ -d "$ENVROOT" ] || fail "env-openamsm root missing: $ENVROOT"

{
  echo "run_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "host=$(uname -a)"
  echo "wsl_kernel=$(uname -r)"
  echo "python=$(python3 --version 2>&1)"
  echo "jsonschema=$(python3 -c 'import importlib.metadata as m; print(m.version("jsonschema"))' 2>&1)"
  echo "go=$(go version 2>&1)"
  echo "tshark=$(tshark --version 2>&1 | head -1)"
  echo "tcpdump=$(tcpdump --version 2>&1 | head -1)"
  echo "envroot=$ENVROOT"
  echo "provider_bin=$PROVIDER_BIN"
  echo "mock_amf_bin=$MOCK_AMF"
  echo "venv_python=$VENV_PY"
  echo "mas_origin=$MAS_ORIGIN"
  echo "orch_token=<lab-orch-token>"
  echo "deployment_id=$DEPLOYMENT_ID"
  echo "owner_instance_id=$OWNER_INSTANCE_ID"
  echo "session_ref=$SESSION_REF"
  echo "original_invocation_id=$ORIGINAL_INVOCATION_ID"
  echo "release_invocation_id=$RELEASE_INVOCATION_ID"
  echo "receipts_dir=$RECEIPTS_DIR"
} > "$OUT/environment.txt"
cat "$OUT/environment.txt" | tee -a "$RUNLOG" >/dev/null

sha256sum "$PROVIDER_BIN" > "$OUT/provider-sha256.txt"
go version -m "$PROVIDER_BIN" > "$OUT/provider-buildinfo.txt" 2>&1 || true
sha256sum "$MOCK_AMF" > "$OUT/mock-amf-sha256.txt"
go version -m "$MOCK_AMF" > "$OUT/mock-amf-buildinfo.txt" 2>&1 || true
sha256sum "$ENVROOT/.runtime/install/bin/"open5gs-* > "$OUT/owner-binary-sha256.txt" 2>/dev/null || true

# Owner build identity is recomputed from the exact staged patch set; it must
# equal the published owner-mas-1.6.0 owner.buildIdentity.
bash "$HERE/scripts/compute-owner-identity.sh" "$ENVROOT" > "$OUT/owner-build-identity.txt" 2>&1
OWNER_PATCH_IDENTITY="$(awk -F= '/^patch_identity=/ {print $2}' "$OUT/owner-build-identity.txt")"
[ -n "$OWNER_PATCH_IDENTITY" ] || fail "cannot recompute the Owner build patch identity"
OWNER_BUILD_IDENTITY="sha256:$OWNER_PATCH_IDENTITY"
say "owner build identity: $OWNER_BUILD_IDENTITY"
say "provider sha256: $(cat "$OUT/provider-sha256.txt")"
say "mock-amf sha256: $(cat "$OUT/mock-amf-sha256.txt")"

# --------------------------------------------------------------------------
say "=== 1. reset lab runtime and render the lab profiles ==="
cleanup_soft() {
  pkill -f 'tcpdump -i lo .*port 8805' 2>/dev/null || true
  pkill -f 'server.py --host 127.0.0.1 --port 18091' 2>/dev/null || true
  pkill -f 'mock-amf-linux run' 2>/dev/null || true
}
cleanup_soft
sleep 1
( cd "$ENVROOT" && sudo ./bin/env-openamsm stop --profile local ) 2>&1 | tee -a "$RUNLOG" | tail -1
( cd "$ENVROOT" && ENV_OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" ./bin/env-openamsm configure --profile local ) 2>&1 | tee -a "$RUNLOG" | tail -2
SMF_YAML="$ENVROOT/.runtime/config/openamsm/local/smf.yaml"
cp "$SMF_YAML" "$OUT/smf-baseline.yaml"
OPENAMSM_ORCH_TOKEN="$TOKEN" python3 "$HERE/scripts/patch-smf-scheme-c.py" "$SMF_YAML" | tee -a "$RUNLOG"
python3 "$HERE/scripts/patch-smf-trace-debug.py" "$SMF_YAML" "$OUT/mas-trace.jsonl" | tee -a "$RUNLOG"
grep -qF 'plan_provider: agent_step' "$SMF_YAML" || fail "Scheme C plan_provider not applied"
grep -qF "      - $TOKEN" "$SMF_YAML" || fail "orchestration token not applied"
grep -qF 'level: debug' "$SMF_YAML" || fail "debug logging not applied"
cp "$SMF_YAML" "$OUT/smf-config-used.yaml"
sha256sum "$OUT/smf-baseline.yaml" "$OUT/smf-config-used.yaml" > "$OUT/smf-config-sha256.txt"

say "=== 2. start the real OpenAMSM stack with durable-receipt environment ==="
rm -rf "$RECEIPTS_DIR"; mkdir -p "$RECEIPTS_DIR"; chmod 777 "$RECEIPTS_DIR"
RUNTIME_LOG="$WORK/runtime-start.log"
( cd "$ENVROOT" && sudo env \
    OPENAMSM_MAS_RECEIPT_DIR="$RECEIPTS_DIR" \
    OPENAMSM_BUILD_IDENTITY="$OWNER_BUILD_IDENTITY" \
    ./bin/env-openamsm start --profile local ) >"$RUNTIME_LOG" 2>&1
tail -3 "$RUNTIME_LOG" | tee -a "$RUNLOG"
grep -q 'full-5gc processes started' "$RUNTIME_LOG" || { cat "$RUNTIME_LOG" | tail -20; fail "lab stack did not start"; }

for _ in $(seq 1 150); do
  ss -lnt 2>/dev/null | grep -q '10.30.20.4:9090' && ss -lnt 2>/dev/null | grep -q '10.30.20.200:7777' && break
  sleep 0.2
done
ss -lnt 2>/dev/null | grep -q '10.30.20.4:9090' || fail "SMF metrics listener missing"
ss -lnt 2>/dev/null | grep -q '10.30.20.200:7777' || fail "SCP listener missing"

SMF_PID="$(python3 -c 'import json;print(json.load(open("'"$ENVROOT"'/.runtime/state/run/smf.json"))["pid"])')"
[ -n "$SMF_PID" ] || fail "cannot read the SMF runtime pid"
{
  echo "smf_pid=$SMF_PID"
  echo "smf_openamsm_env:"
  sudo cat "/proc/$SMF_PID/environ" | tr '\0' '\n' | grep -E 'OPENAMSM_(MAS_RECEIPT_DIR|BUILD_IDENTITY)' || true
} > "$OUT/owner-process-environment.txt"
cat "$OUT/owner-process-environment.txt" | tee -a "$RUNLOG" >/dev/null
grep -qF "OPENAMSM_MAS_RECEIPT_DIR=$RECEIPTS_DIR" "$OUT/owner-process-environment.txt" \
  || fail "SMF process did not receive OPENAMSM_MAS_RECEIPT_DIR"
grep -qF "OPENAMSM_BUILD_IDENTITY=$OWNER_BUILD_IDENTITY" "$OUT/owner-process-environment.txt" \
  || fail "SMF process did not receive OPENAMSM_BUILD_IDENTITY"

SMF_LOG="$ENVROOT/.runtime/state/log/smf.log"
N4_BEFORE=$(grep -c 'PFCP associated \[10.30.20.7\]' "$SMF_LOG" 2>/dev/null || true)
N4_BEFORE=${N4_BEFORE:-0}
N4_NOW=$N4_BEFORE
for _ in $(seq 1 300); do
  N4_NOW=$(grep -c 'PFCP associated \[10.30.20.7\]' "$SMF_LOG" 2>/dev/null || true)
  N4_NOW=${N4_NOW:-0}
  [ "$N4_NOW" -gt "$N4_BEFORE" ] && break
  sleep 0.2
done
[ "$N4_NOW" -gt "$N4_BEFORE" ] || fail "SMF did not PFCP-associate with the UPF"
grep 'PFCP associated \[10.30.20.7\]' "$SMF_LOG" | tail -1 > "$OUT/n4-association.txt"
sleep 0.5
say "N4: $(cat "$OUT/n4-association.txt")"

say "=== 3. Mock AMF peer + NW-Agent Scheme C facade ==="
( cd "$ENVROOT/build/openamsm-source/tools/nw-agent" && \
  OPENAMSM_PLAN_PROVIDER=agent_step \
  OPENAMSM_SMF_SBI_BASE="$MAS_ORIGIN" \
  OPENAMSM_AMF_BASE=http://127.0.0.1:18092 \
  OPENAMSM_ORCH_TOKEN="$TOKEN" \
  OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" \
  nohup "$VENV_PY" -u server.py --host 127.0.0.1 --port 18091 \
  > "$WORK/nw-agent.log" 2>&1 & echo $! > "$WORK/nw-agent.pid" )
for _ in $(seq 1 100); do
  timeout 1 bash -c '</dev/tcp/127.0.0.1/18091' 2>/dev/null && break
  sleep 0.1
done
timeout 1 bash -c '</dev/tcp/127.0.0.1/18091' 2>/dev/null || fail "NW-Agent did not listen on 18091"
cp "$WORK/nw-agent.log" "$OUT/nw-agent.log" 2>/dev/null || true
say "NW-Agent: $(head -1 "$OUT/nw-agent.log" 2>/dev/null)"

MOCK_AMF="$MOCK_AMF" OUT="$WORK" bash "$HERE/scripts/establish-scheme-c-hold.sh" 2>&1 | tee -a "$RUNLOG"
if ! grep -q BARRIER_REACHED "$RUNLOG"; then fail "Mock AMF never reached the establish barrier"; fi
cp "$WORK/mock-amf.log" "$OUT/mock-amf.log" 2>/dev/null || true
cp "$WORK/mock-amf-result.json" "$OUT/mock-amf-result.json" 2>/dev/null || true
cp "$WORK/peer-sessions-at-barrier.json" "$OUT/peer-sessions-at-barrier.json" 2>/dev/null || true
cp "$WORK/peer-events-at-barrier.json" "$OUT/peer-events-at-barrier.json" 2>/dev/null || true
wait_for_session() {
  for _ in $(seq 1 50); do
    curl -s --max-time 5 "$SMF_STATE" | grep -q '"pdu_state":"active"' && return 0
    sleep 0.2
  done
  return 1
}
wait_for_session || fail "real SMF did not report an active PDU session"
cp "$OUT/peer-sessions-at-barrier.json" "$OUT/session-at-barrier.json" 2>/dev/null || true
curl -s "$SMF_STATE" > "$OUT/pdu-info-at-barrier.json"
curl -s "$UPF_METRICS" > "$OUT/upf-metrics-at-barrier.txt"
say "session at barrier: $(cat "$OUT/pdu-info-at-barrier.json")"

# --------------------------------------------------------------------------
say "=== 4. pre-mutation independent state and PFCP capture ==="
curl -s "$SMF_STATE" > "$OUT/pdu-info-pre.json"
curl -s "$UPF_METRICS" > "$OUT/upf-metrics-pre.txt"
wc -c "$ENVROOT/.runtime/state/log/smf.log" "$ENVROOT/.runtime/state/log/upf.log" > "$OUT/log-offsets.txt"
: > "$WORK/tcpdump.log"
sudo tcpdump -i lo -U -w "$OUT/mutation-pfcp.pcap" 'udp port 8805' >>"$WORK/tcpdump.log" 2>&1 &
echo $! > "$WORK/tcpdump.pid"
sleep 1
sudo test -s "$OUT/mutation-pfcp.pcap" || fail "PFCP capture did not start"

say "=== 5. Provider serve: initialize, live READ, one typed MUTATION ==="
cd "$WORK" || fail "cannot enter $WORK"
/usr/bin/python3 "$HERE/scripts/provider-live-drive.py" \
  --provider "$PROVIDER_BIN" --out "$OUT" \
  --supi imsi-999700000000001 --psi 6 --sm-context-ref 1 \
  --mas-origin "$MAS_ORIGIN" --query-token "$QUERY_TOKEN" --orch-token "$TOKEN" \
  --deployment-id "$DEPLOYMENT_ID" --owner-instance-id "$OWNER_INSTANCE_ID" \
  --session-ref "$SESSION_REF" --original-invocation-id "$ORIGINAL_INVOCATION_ID" \
  2>&1 | tee -a "$RUNLOG" | tail -3
[ -s "$OUT/mutation-response.json" ] || fail "Provider mutation produced no response"
[ -s "$OUT/provider-frames.json" ] || fail "Provider protocol frames were not recorded"

sleep 1
kill "$(cat "$WORK/tcpdump.pid")" 2>/dev/null || true
rm -f "$WORK/tcpdump.pid"
sleep 0.5

say "=== 6. post-mutation independent state ==="
curl -s "$SMF_STATE" > "$OUT/pdu-info-post.json"
curl -s "$UPF_METRICS" > "$OUT/upf-metrics-post.txt"
SMF_OFF=$(awk '$2 ~ /smf\.log$/ {print $1}' "$OUT/log-offsets.txt")
UPF_OFF=$(awk '$2 ~ /upf\.log$/ {print $1}' "$OUT/log-offsets.txt")
tail -c +$((SMF_OFF + 1)) "$ENVROOT/.runtime/state/log/smf.log" > "$WORK/smf-window.log"
tail -c +$((UPF_OFF + 1)) "$ENVROOT/.runtime/state/log/upf.log" > "$WORK/upf-window.log"
python3 "$HERE/scripts/log-window.py" "$WORK/smf-window.log" > "$OUT/smf-window.txt"
python3 "$HERE/scripts/log-window.py" "$WORK/upf-window.log" > "$OUT/upf-window.txt"
grep -E 'UPDATE_QER|Update QER|qos|QOS|MODIFY_UP_SESSION|PFCP|QER|GBR|MBR' "$OUT/smf-window.txt" \
  > "$OUT/smf-key-lines.txt" 2>/dev/null || true
grep -E '\[Removed\]|\[Added\]|QER|GBR|MBR|PFCP' "$OUT/upf-window.txt" \
  > "$OUT/upf-key-lines.txt" 2>/dev/null || true

# Raw Owner receipt records (root-owned 0600) + direct Owner receipt read.
if sudo ls "$RECEIPTS_DIR"/*.json >/dev/null 2>&1; then
  mkdir -p "$OUT/owner-receipts"
  for file in $(sudo ls "$RECEIPTS_DIR"/*.json); do
    sudo cp "$file" "$OUT/owner-receipts/$(basename "$file")"
  done
  sudo chmod 644 "$OUT/owner-receipts"/*.json 2>/dev/null || true
  sudo chown "$(id -u):$(id -g)" "$OUT/owner-receipts"/*.json 2>/dev/null || true
fi

# Durable receipt READ from the Owner itself (independent of the Provider
# binding). The Owner 1.6.0 READ additionally requires the ue_identity/psi
# scope, which the Provider's MAS.RECEIPT_QUERY evidence binding does not send.
curl -s --http2-prior-knowledge --max-time 10 \
  -H 'Content-Type: application/json' -H "x-openamsm-orch-token: $TOKEN" \
  -d "{\"originalInvocationId\":\"$ORIGINAL_INVOCATION_ID\",\"deploymentId\":\"$DEPLOYMENT_ID\",\"ownerInstanceId\":\"$OWNER_INSTANCE_ID\",\"ue_identity\":\"imsi-999700000000001\",\"psi\":6}" \
  "$MAS_ORIGIN/nsmf-mas-orchestration/v1/receipt" > "$OUT/owner-receipt-direct.json"
head -c 400 "$OUT/owner-receipt-direct.json" | tee -a "$RUNLOG" >/dev/null

say "=== 7. PFCP decode (msg types 52/53 Update QER) ==="
tshark -r "$OUT/mutation-pfcp.pcap" -Y pfcp -T fields \
  -e frame.number -e frame.time_relative -e ip.src -e ip.dst -e pfcp.msg_type -e pfcp.seid \
  > "$OUT/pfcp-messages.tsv" 2>"$OUT/pfcp-tshark-fields.log" || true
tshark -r "$OUT/mutation-pfcp.pcap" -Y 'pfcp.msg_type == 52 || pfcp.msg_type == 53' -V \
  > "$OUT/pfcp-update-qer.txt" 2>"$OUT/pfcp-tshark-detail.log" || true
tshark -r "$OUT/mutation-pfcp.pcap" -Y pfcp -V > "$OUT/pfcp-all-detail.txt" 2>/dev/null || true
say "PFCP messages: $(wc -l < "$OUT/pfcp-messages.tsv")"
grep -E 'Message Type|Update QER|QER ID|GBR|MBR|Guaranteed|Maximum' "$OUT/pfcp-update-qer.txt" \
  > "$OUT/pfcp-update-qer-summary.txt" 2>/dev/null || true
cat "$OUT/pfcp-update-qer-summary.txt" 2>/dev/null | tee -a "$RUNLOG" >/dev/null

say "=== 8. strict Owner receipt / commit-proof validation ==="
/usr/bin/python3 "$HERE/scripts/validate-receipt.py" \
  --evidence "$OUT" --contracts "$REPO/contracts/owner/openamsm-mas/1.6.0" \
  --runtime-binding-id upn-modify-qos-delta --callable UPN.MODIFY_QOS_DELTA \
  --mas UPN --op MODIFY_UP_SESSION --step-id c-apply \
  --deployment-id "$DEPLOYMENT_ID" --owner-instance-id "$OWNER_INSTANCE_ID" \
  --original-invocation-id "$ORIGINAL_INVOCATION_ID" \
  --supi imsi-999700000000001 --psi 6 --session-ref "$SESSION_REF" \
  --build-identity "$OWNER_BUILD_IDENTITY" \
  --output "$OUT/receipt-validation.json" > "$WORK/receipt-validation.stdout" 2>&1
RECEIPT_RC=$?
tail -40 "$WORK/receipt-validation.stdout" | tee -a "$RUNLOG"
cp "$WORK/receipt-validation.stdout" "$OUT/receipt-validation.log"
say "receipt validation exit=$RECEIPT_RC"

# --------------------------------------------------------------------------
say "=== 9. release-side binding attempt (only what actually happens) ==="
RELEASE_RC=1
if [ "$DO_RELEASE" = "1" ]; then
  : > "$WORK/tcpdump.log"
  sudo tcpdump -i lo -U -w "$OUT/release-pfcp.pcap" 'udp port 8805' >>"$WORK/tcpdump.log" 2>&1 &
  echo $! > "$WORK/tcpdump.pid"
  sleep 1
  /usr/bin/python3 "$HERE/scripts/provider-live-drive.py" \
    --provider "$PROVIDER_BIN" --out "$WORK/release" --phase release \
    --supi imsi-999700000000001 --psi 6 --sm-context-ref 1 \
    --mas-origin "$MAS_ORIGIN" --query-token "$QUERY_TOKEN" --orch-token "$TOKEN" \
    --deployment-id "$DEPLOYMENT_ID" --owner-instance-id "$OWNER_INSTANCE_ID" \
    --session-ref "$SESSION_REF" --original-invocation-id "$ORIGINAL_INVOCATION_ID" \
    --release-invocation-id "$RELEASE_INVOCATION_ID" \
    2>&1 | tee -a "$RUNLOG" | tail -2
  if [ -s "$WORK/release/release-response.json" ]; then
    cp "$WORK/release/release-response.json" "$OUT/release-response.json"
    cp "$WORK/release/provider-frames.json" "$OUT/release-provider-frames.json" 2>/dev/null || true
    RELEASE_RC=0
  fi
  sleep 1
  kill "$(cat "$WORK/tcpdump.pid")" 2>/dev/null || true
  rm -f "$WORK/tcpdump.pid"
  sleep 0.5
  tshark -r "$OUT/release-pfcp.pcap" -Y pfcp -T fields \
    -e frame.number -e frame.time_relative -e ip.src -e ip.dst -e pfcp.msg_type -e pfcp.seid \
    > "$OUT/release-pfcp-messages.tsv" 2>/dev/null || true
  tshark -r "$OUT/release-pfcp.pcap" -Y pfcp -V > "$OUT/release-pfcp-detail.txt" 2>/dev/null || true
  curl -s "$SMF_STATE" > "$OUT/pdu-info-after-release.json"
  curl -s "$UPF_METRICS" > "$OUT/upf-metrics-after-release.txt"
  cp "$WORK/release/provider-frames.stderr.log" "$OUT/release-provider-stderr.log" 2>/dev/null || true
  # Direct durable receipt read for the release occurrence as well.
  curl -s --http2-prior-knowledge --max-time 10 \
    -H 'Content-Type: application/json' -H "x-openamsm-orch-token: $TOKEN" \
    -d "{\"originalInvocationId\":\"$RELEASE_INVOCATION_ID\",\"deploymentId\":\"$DEPLOYMENT_ID\",\"ownerInstanceId\":\"$OWNER_INSTANCE_ID\",\"ue_identity\":\"imsi-999700000000001\",\"psi\":6}" \
    "$MAS_ORIGIN/nsmf-mas-orchestration/v1/receipt" > "$OUT/release-receipt-direct.json" 2>/dev/null || true
else
  say "release attempt disabled (--no-release)"
fi
say "release attempt exit=$RELEASE_RC"

# --------------------------------------------------------------------------
say "=== 10. extract Provider protocol I/O and Owner HTTP I/O ==="
/usr/bin/python3 - "$OUT" <<'PY'
import json
import sys
from pathlib import Path

out = Path(sys.argv[1])
frames = json.loads((out / "provider-frames.json").read_text())
by_label = {}
for frame in frames:
    by_label[frame["label"]] = frame
wanted = {
    "upn-modify-qos-delta": "mutation-provider-io.json",
    "owner-read": "owner-read-provider-io.json",
    "owner-receipt-query": "receipt-query-provider-io.json",
}
for label, name in wanted.items():
    if label in by_label:
        (out / name).write_text(json.dumps(by_label[label], indent=2) + "\n")
# The Provider's mutation request is the authoritative Provider->Owner invoke
# scope; save the request frame separately for minute inspection.
if "upn-modify-qos-delta" in by_label:
    (out / "mutation-provider-request.json").write_text(
        json.dumps(by_label["upn-modify-qos-delta"]["request"], indent=2) + "\n")
    (out / "mutation-provider-response.json").write_text(
        json.dumps(by_label["upn-modify-qos-delta"]["response"], indent=2) + "\n")
PY

/usr/bin/python3 - "$OUT" "$WORK/smf-window.log" "$ORIGINAL_INVOCATION_ID" <<'PY'
import json
import re
import sys
from pathlib import Path

out = Path(sys.argv[1])
log = Path(sys.argv[2]) if Path(sys.argv[2]).is_file() else Path("/dev/null")
original = sys.argv[3]
ansi = re.compile(r"\x1b\[[0-9;]*[A-Za-z]")

requests, responses, receipts = [], [], []
for line in log.read_text(encoding="utf-8", errors="replace").splitlines():
    line = ansi.sub("", line)
    if "DEBUG:" not in line and "TRACE" not in line:
        continue
    if original not in line and "UPN.MODIFY_QOS_DELTA" not in line and "c-apply" not in line:
        continue
    start = line.find("{")
    if start < 0:
        continue
    text = line[start:].strip()
    # Open5GS debug lines append the C source location, for example
    # " (../openamsm-source/lib/sbi/nghttp2-server.c:1314)".
    suffix = text.find(" (../")
    if suffix >= 0:
        text = text[:suffix].strip()
    if '"callable"' in text and '"inputs"' in text:
        requests.append(text)
    elif '"receipt"' in text or '"schemaVersion"' in text:
        responses.append(text)
    elif text.startswith("{"):
        receipts.append(text)
json.dump({"raw": list(dict.fromkeys(requests))}, open(out / "owner-invoke-request.raw.json", "w"), indent=2)
json.dump({"raw": list(dict.fromkeys(responses))}, open(out / "owner-invoke-response.raw.json", "w"), indent=2)
json.dump({"raw": list(dict.fromkeys(receipts))}, open(out / "owner-receipt-raw-lines.json", "w"), indent=2)
if requests:
    try:
        json.dump(json.loads(requests[-1]), open(out / "owner-invoke-request.json", "w"), indent=2)
    except json.JSONDecodeError:
        pass
if responses:
    for candidate in reversed(responses):
        try:
            json.dump(json.loads(candidate), open(out / "owner-invoke-response.json", "w"), indent=2)
            break
        except json.JSONDecodeError:
            continue
PY

# --------------------------------------------------------------------------
say "=== 11. result table ==="
/usr/bin/python3 - "$OUT" <<'PY'
import json
import sys
from pathlib import Path

out = Path(sys.argv[1])
def read(name):
    path = out / name
    return json.loads(path.read_text()) if path.is_file() else None

validation = read("receipt-validation.json") or {}
mutation = read("mutation-response.json") or {}
observation = (mutation.get("response") or {}).get("observation") or {}
outputs = observation.get("outputs") or {}
receipt = observation.get("receipt") or {}
commit = receipt.get("commit") or {}
peer = read("session-at-barrier.json") or {}
peer_sessions = peer.get("sessions") or [{}]
peer0 = peer_sessions[0] if peer_sessions else {}
release = read("release-response.json") or {}
release_obs = (release.get("response") or {}).get("observation") or {}
release_receipt = release_obs.get("receipt") or {}
release_commit = release_receipt.get("commit") or {}
pdu_pre = read("pdu-info-pre.json") or {}
pdu_post = read("pdu-info-post.json") or {}
direct = read("owner-receipt-direct.json") or {}
direct_receipt = direct.get("receipt") or {}

qer_text = ""
if (out / "pfcp-update-qer-summary.txt").is_file():
    qer_text = (out / "pfcp-update-qer-summary.txt").read_text()
def qer_value(label):
    for line in qer_text.splitlines():
        if label in line:
            return line.split(":", 1)[1].strip() if ":" in line else line.strip()
    return None
qer = {
    "messageTypes": [line.split(":", 1)[1].strip() for line in qer_text.splitlines() if "Message Type" in line],
    "qerId": qer_value("QER ID: 1"),
    "ulMbr": qer_value("UL MBR"),
    "dlMbr": qer_value("DL MBR"),
    "ulGbr": qer_value("UL GBR"),
    "dlGbr": qer_value("DL GBR"),
}
def pdu_summary(pdu):
    items = pdu.get("items") or []
    if not items:
        return "absent"
    pdu_session = (items[0].get("pdu") or [{}])[0]
    return (f"pdu_state={pdu_session.get('pdu_state')} qfi="
            f"{[q.get('qfi') for q in pdu_session.get('qos_flows') or []]} "
            f"5qi={[q.get('5qi') for q in pdu_session.get('qos_flows') or []]} "
            f"n3_upf_teid={(pdu_session.get('n3') or {}).get('upf', {}).get('teid')}")
upf_post = ""
if (out / "upf-metrics-post.txt").is_file():
    for line in (out / "upf-metrics-post.txt").read_text().splitlines():
        if line.startswith("fivegs_upffunction_upf_sessionnbr"):
            upf_post = line.split()[-1]
receipt_read_ok = next((c["ok"] for c in validation.get("evidenceReadChecks", [])
                        if c["check"] == "owner_direct_receipt_matches_inline"), False)
query_read_ok = next((c["ok"] for c in validation.get("evidenceReadChecks", [])
                      if c["check"] == "provider_receipt_query"), False)

rows = [
    ("session_create", "PASS" if peer0.get("state") in ("UPDATE_ACKNOWLEDGED", "ESTABLISHED") and peer0.get("createStatus") == 201 else "FAIL",
     f"createStatus={peer0.get('createStatus')} state={peer0.get('state')} smContextRef={str(peer0.get('logicalSmContextUri','')).rsplit('/',1)[-1]}"),
    ("provider_start", "PASS" if read("provider-initialize.json") else "FAIL",
     "providerVersion=" + str((read("provider-initialize.json") or {}).get("providerVersion", "")) +
     " catalogVersion=" + str((read("provider-initialize.json") or {}).get("catalogVersion", ""))),
    ("provider_owner_read", "PASS" if (read("owner-read-response.json") or {}).get("httpStatus") == 200 else "FAIL",
     "Owner UPN context status=" + str(((read("owner-read-response.json") or {}).get("response") or {}).get("status", ""))),
    ("mutation_provider_http", "PASS" if mutation.get("httpStatus") == 200 else "FAIL",
     "httpStatus=" + str(mutation.get("httpStatus"))),
    ("mutation_observation", "PASS" if observation.get("code") == "WIRE_OK" else "FAIL",
     f"qos_delta_state={outputs.get('qos_delta_state')} n1n2_dispatched={outputs.get('n1n2_dispatched')} "
     f"qfi={outputs.get('qfi')} five_qi={outputs.get('five_qi')} "
     f"gfbr={outputs.get('gfbr_ul')}/{outputs.get('gfbr_dl')} mfbr={outputs.get('mfbr_ul')}/{outputs.get('mfbr_dl')}"),
    ("receipt_schema", "PASS" if next((c["ok"] for c in validation.get("checks", []) if c["check"] == "receipt_schema_valid"), False) else "FAIL",
     "Owner mutation-receipt/v1 schema + commit-proof schema"),
    ("receipt_phase_state", "PASS" if receipt.get("phase") == "TERMINAL" and receipt.get("state") == "COMMITTED" else "FAIL",
     f"phase={receipt.get('phase')} state={receipt.get('state')} receiptId={receipt.get('receiptId')}"),
    ("commit_proof", "PASS" if commit.get("commitState") == "COMMITTED" else "FAIL",
     f"commitState={commit.get('commitState')} originalInvocationId={commit.get('originalInvocationId')}"),
    ("receipt_identity", "PASS" if (receipt.get("owner") or {}).get("buildIdentity") == "sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b" else "FAIL",
     "owner.buildIdentity=" + str((receipt.get("owner") or {}).get("buildIdentity"))),
    ("owner_durable_receipt_read", "PASS" if receipt_read_ok else "FAIL",
     "direct Owner receiptId=" + str(direct_receipt.get("receiptId")) + " state=" + str(direct_receipt.get("state"))),
    ("provider_receipt_query_read", "PASS" if query_read_ok else "FAIL",
     "MAS.RECEIPT_QUERY evidence READ: " + ("OK" if query_read_ok else "Owner 1.6.0 READ requires ue_identity/psi; Provider sends only exact occurrence -> REMOTE_TRANSPORT_ERROR")),
    ("pfcp_update_qer_52_53", "PASS" if qer["messageTypes"] and qer["ulGbr"] else "FAIL",
     f"{qer['messageTypes']} QER id={qer['qerId']} GBR UL={qer['ulGbr']} DL={qer['dlGbr']} kbps MBR UL={qer['ulMbr']} DL={qer['dlMbr']} kbps"),
    ("smf_pdu_info_pre", "PASS" if "pdu_state=active" in pdu_summary(pdu_pre) else "FAIL", pdu_summary(pdu_pre)),
    ("smf_pdu_info_post", "PASS" if "pdu_state=active" in pdu_summary(pdu_post) else "FAIL", pdu_summary(pdu_post)),
    ("upf_session_count_post", "PASS" if upf_post == "1" else "FAIL", "fivegs_upffunction_upf_sessionnbr=" + upf_post),
    ("release_binding", ("PASS" if release.get("httpStatus") == 200 else "FAIL") if release else "NOT_RUN",
     f"httpStatus={release.get('httpStatus')} code={release_obs.get('code')} "
     f"receipt_state={release_receipt.get('state')} commitState={release_commit.get('commitState')}"),
]
lines = ["| step | verdict | detail |", "|---|---|---|"]
for name, verdict, detail in rows:
    lines.append(f"| {name} | {verdict} | {detail} |")
table = "\n".join(lines) + "\n"
(out / "RESULT-TABLE.md").write_text(table)
(out / "result-summary.json").write_text(json.dumps(
    {"rows": [{"step": n, "verdict": v, "detail": d} for n, v, d in rows],
     "provider": read("provider-initialize.json"),
     "mutation": {"httpStatus": mutation.get("httpStatus"), "code": observation.get("code"),
                  "outputs": outputs},
     "receipt": {"receiptId": receipt.get("receiptId"), "phase": receipt.get("phase"),
                 "state": receipt.get("state"), "commitState": commit.get("commitState"),
                 "ownerBuildIdentity": (receipt.get("owner") or {}).get("buildIdentity"),
                 "originalInvocationId": receipt.get("originalInvocationId"),
                 "scope": receipt.get("scope"), "operation": receipt.get("operation"),
                 "transaction": receipt.get("transaction")},
     "pfcpUpdateQer": qer,
     "pduInfo": {"pre": pdu_summary(pdu_pre), "post": pdu_summary(pdu_post)},
     "validationVerdict": validation.get("verdict"),
     "commitVerdict": validation.get("commitVerdict"),
     "evidenceReadVerdict": validation.get("evidenceReadVerdict"),
     "failedChecks": validation.get("failedChecks", [])}, indent=2) + "\n")
print(table)
PY

say "=== 11b. finalize (release validation + result table + digests) ==="
ORIGINAL_INVOCATION_ID="$ORIGINAL_INVOCATION_ID" \
RELEASE_INVOCATION_ID="$RELEASE_INVOCATION_ID" \
OWNER_BUILD_IDENTITY="$OWNER_BUILD_IDENTITY" \
CONTRACTS="$REPO/contracts/owner/openamsm-mas/1.6.0" \
DEPLOYMENT_ID="$DEPLOYMENT_ID" OWNER_INSTANCE_ID="$OWNER_INSTANCE_ID" \
SESSION_REF="$SESSION_REF" \
bash "$HERE/scripts/finalize-evidence.sh" "$OUT" 2>&1 | tee -a "$RUNLOG" | tail -45
RECEIPT_RC=$(/usr/bin/python3 -c 'import json,sys;print(0 if json.load(open(sys.argv[1])).get("verdict") == "PASS" else 1)' "$OUT/receipt-validation.json" 2>/dev/null || echo 1)
RELEASE_RC=$(/usr/bin/python3 -c 'import json,sys;print(0 if json.load(open(sys.argv[1])).get("verdict") == "PASS" else 1)' "$OUT/release-validation.json" 2>/dev/null || echo 1)
say "final mutation receipt validation exit=$RECEIPT_RC release receipt validation exit=$RELEASE_RC"

if [ "$KEEP_RUNNING" = "0" ]; then
  say "=== 12. stop lab and clean up ==="
  cleanup_soft
  ( cd "$ENVROOT" && sudo ./bin/env-openamsm stop --profile local ) 2>&1 | tee -a "$RUNLOG" | tail -2
  ( cd "$ENVROOT" && ENV_OPENAMSM_QUERY_TOKEN="$QUERY_TOKEN" ./bin/env-openamsm configure --profile local ) >>"$RUNLOG" 2>&1 || true
  trap - EXIT INT TERM
  sleep 1
  pgrep -a 'open5gs-|mock-amf|tcpdump|server.py --host 127.0.0.1 --port 18091' > "$OUT/leftover-processes.txt" 2>/dev/null || true
  if [ -s "$OUT/leftover-processes.txt" ]; then
    say "WARN: leftover processes recorded in leftover-processes.txt"
  fi
fi

say "=== 13. package digests ==="
# run.log keeps growing while the run is live, so it is listed separately as a
# human log rather than inside the immutable evidence digest set.
( cd "$OUT" && find . -type f ! -name SHA256SUMS ! -name run.log -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS ) || true
say "evidence: $OUT"

say "done receipt_rc=$RECEIPT_RC release_rc=$RELEASE_RC"
# A failed commit validation is a failed driver run, even though all evidence
# was captured; the release side is reported but does not gate the mutation.
if [ "$RECEIPT_RC" -ne 0 ]; then
  exit 1
fi
exit 0
