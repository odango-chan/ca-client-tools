#!/usr/bin/env bash
# Finalize one live-run evidence directory: strict Owner receipt validation for
# both the mutation and the release occurrence, the result table, and the
# immutable SHA256SUMS digest set.
#
# Usage: finalize-evidence.sh [evidence-dir]
# Environment: CONTRACTS, DEPLOYMENT_ID, OWNER_INSTANCE_ID, SESSION_REF,
#              ORIGINAL_INVOCATION_ID, RELEASE_INVOCATION_ID,
#              OWNER_BUILD_IDENTITY, MUTATION_VALIDATION_EXIT,
#              RELEASE_VALIDATION_EXIT (optional, for run-outcome)
set -uo pipefail

HERE="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
OUT="${1:-$HERE}"
CONTRACTS="${CONTRACTS:-/mnt/c/Users/z00587616/Documents/ConnectionAgent/_wt-provider59/contracts/owner/openamsm-mas/1.6.0}"
DEPLOYMENT_ID="${DEPLOYMENT_ID:-urn:connectionagent:deployment:ac-lab}"
OWNER_INSTANCE_ID="${OWNER_INSTANCE_ID:-urn:openamsm:owner-instance:smf-local-wsl}"
SESSION_REF="${SESSION_REF:-provider-live-session-20261208}"
ORIGINAL_INVOCATION_ID="${ORIGINAL_INVOCATION_ID:-occ-provider-live-upn-modify-qos-delta-final-01}"
RELEASE_INVOCATION_ID="${RELEASE_INVOCATION_ID:-occ-provider-live-upn-delete-up-session-final-01}"
OWNER_BUILD_IDENTITY="${OWNER_BUILD_IDENTITY:-sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b}"

mkdir -p "$OUT"

MUTATION_RC=1
if [ -s "$OUT/mutation-response.json" ]; then
  /usr/bin/python3 "$HERE/scripts/validate-receipt.py" \
    --evidence "$OUT" --contracts "$CONTRACTS" \
    --runtime-binding-id upn-modify-qos-delta --callable UPN.MODIFY_QOS_DELTA \
    --mas UPN --op MODIFY_UP_SESSION --step-id c-apply \
    --deployment-id "$DEPLOYMENT_ID" --owner-instance-id "$OWNER_INSTANCE_ID" \
    --original-invocation-id "$ORIGINAL_INVOCATION_ID" \
    --supi imsi-999700000000001 --psi 6 --session-ref "$SESSION_REF" \
    --build-identity "$OWNER_BUILD_IDENTITY" \
    --output "$OUT/receipt-validation.json" > "$OUT/receipt-validation.log" 2>&1
  MUTATION_RC=$?
else
  echo "mutation-response.json missing" > "$OUT/receipt-validation.log"
fi

RELEASE_RC=1
if [ -s "$OUT/release-response.json" ]; then
  /usr/bin/python3 "$HERE/scripts/validate-release.py" \
    --evidence "$OUT" --contracts "$CONTRACTS" \
    --deployment-id "$DEPLOYMENT_ID" --owner-instance-id "$OWNER_INSTANCE_ID" \
    --original-invocation-id "$RELEASE_INVOCATION_ID" \
    --supi imsi-999700000000001 --psi 6 --session-ref "$SESSION_REF" \
    --build-identity "$OWNER_BUILD_IDENTITY" \
    --output "$OUT/release-validation.json" > "$OUT/release-validation.log" 2>&1
  RELEASE_RC=$?
fi

/usr/bin/python3 "$HERE/scripts/summarize.py" "$OUT" > "$OUT/result-table.out" 2>&1 || true

printf 'mutation_receipt_validation_exit=%s\nrelease_receipt_validation_exit=%s\n' \
  "$MUTATION_RC" "$RELEASE_RC" > "$OUT/run-outcome.txt"

# run.log keeps growing while a run is live; it is intentionally not part of
# the immutable digest set.
(
  cd "$OUT" || exit 1
  find . -type f ! -name SHA256SUMS ! -name run.log -print0 \
    | sort -z | xargs -0 sha256sum > SHA256SUMS
)

echo "mutation receipt validation exit=$MUTATION_RC"
echo "release receipt validation exit=$RELEASE_RC"
[ -f "$OUT/RESULT-TABLE.md" ] && cat "$OUT/RESULT-TABLE.md"
exit 0
