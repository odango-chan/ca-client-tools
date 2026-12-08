#!/usr/bin/env python3
"""Re-verify PR #59 head 919ceac: Provider MAS.RECEIPT_QUERY against the real Owner.

Records the real Provider protocol frames for the fixed build and the exact
result. The Owner durable receipt read requires the receipt scope
(`ue_identity` + integer `psi`); this probe tries both the natural scope-bearing
invocation and the legacy occurrence-only invocation, so the blocking layer is
unambiguous.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

PROTOCOL = "ca-client-tools.provider/v2"
ORIGINAL = "occ-provider-live-upn-modify-qos-delta-final-01"
EXPECTED_RECEIPT = "sha256:26862f82ee7a9ad147832f485cb408a9a2660de3c4724cb788bcad8d8f83720d"
DEPLOYMENT = "urn:connectionagent:deployment:ac-lab"
OWNER_INSTANCE = "urn:openamsm:owner-instance:smf-local-wsl"
SUPI = "imsi-999700000000001"
PSI = 6


def rfc(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


class Provider:
    def __init__(self, binary: str, env: dict, out: Path):
        self.seq = 0
        self.frames: list[dict] = []
        self.stderr_path = out / "provider.stderr.log"
        self._stderr = self.stderr_path.open("wb")
        self.proc = subprocess.Popen(
            [binary, "provider", "serve"], stdin=subprocess.PIPE,
            stdout=subprocess.PIPE, stderr=self._stderr, env=env,
            bufsize=0)

    def call(self, method: str, params: dict) -> tuple[dict, dict]:
        self.seq += 1
        request = {"protocolVersion": PROTOCOL, "type": "request",
                   "requestId": f"prov-receipt-fixed-{self.seq:03d}",
                   "method": method, "params": params}
        self.proc.stdin.write(json.dumps(request).encode() + b"\n")
        self.proc.stdin.flush()
        line = self.proc.stdout.readline()
        if not line:
            raise RuntimeError(
                "provider closed stdout; stderr: "
                + self.stderr_path.read_text(errors="replace")[-1000:])
        response = json.loads(line)
        self.frames.append({"at": rfc(datetime.now(timezone.utc)),
                            "request": request, "response": response})
        return request, response

    def close(self) -> None:
        try:
            self.proc.stdin.close()
        except Exception:
            pass
        try:
            self.proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            self.proc.kill()
        self._stderr.close()


def invocation(label: str) -> dict:
    return {"invocationId": f"runtime-{label}-20261208-fixed",
            "producerInvocationId": f"producer-{label}-20261208-fixed",
            "deadline": rfc(datetime.now(timezone.utc) + timedelta(seconds=60))}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--provider", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--mas-origin", default="http://10.30.20.4:7777")
    parser.add_argument("--orch-token", default="change-me")
    parser.add_argument("--query-token", default="change-me")
    args = parser.parse_args()
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)

    env = dict(os.environ)
    env.update({
        "CA_OPENAMSM_MAS_INVOKE_ORIGIN": args.mas_origin,
        "CA_OPENAMSM_ORCH_TOKEN": args.orch_token,
        "CA_OPENAMSM_SMF_SBI_ORIGIN": args.mas_origin,
        "CA_OPENAMSM_QUERY_TOKEN": args.query_token,
        "CA_OPENAMSM_SMF_METRICS_ORIGIN": "http://10.30.20.4:9090",
    })

    provider = Provider(args.provider, env, out)
    try:
        _, init = provider.call("initialize", {
            "hostInstanceId": "host-receipt-fixed-20261208",
            "providerInstanceId": "provider-receipt-fixed-20261208",
            "limits": {"maxFrameBytes": 8388608, "maxInFlight": 8,
                       "maxCallDurationMs": 30000}})
        (out / "provider-initialize.json").write_text(
            json.dumps(init, indent=2) + "\n")
        _, catalog = provider.call("catalog", {
            "backendOperationIds": ["openamsm.smf.mas.receipt.query"]})
        (out / "provider-catalog.json").write_text(
            json.dumps(catalog, indent=2) + "\n")

        scope_request, scope_response = provider.call("invoke", {
            "backendOperationId": "openamsm.smf.mas.receipt.query",
            "arguments": {
                "originalInvocationId": ORIGINAL,
                "deploymentId": DEPLOYMENT,
                "ownerInstanceId": OWNER_INSTANCE,
                "ue_identity": SUPI,
                "psi": PSI,
            },
            "invocation": invocation("owner-receipt-query-scope"),
        })
        legacy_request, legacy_response = provider.call("invoke", {
            "backendOperationId": "openamsm.smf.mas.receipt.query",
            "arguments": {
                "originalInvocationId": ORIGINAL,
                "deploymentId": DEPLOYMENT,
                "ownerInstanceId": OWNER_INSTANCE,
            },
            "invocation": invocation("owner-receipt-query-legacy"),
        })
    finally:
        provider.close()

    (out / "provider-frames.json").write_text(
        json.dumps(provider.frames, indent=2) + "\n")
    (out / "receipt-query-request.json").write_text(
        json.dumps(scope_request, indent=2) + "\n")
    (out / "receipt-query-response.json").write_text(
        json.dumps(scope_response, indent=2) + "\n")
    (out / "receipt-query-legacy-response.json").write_text(
        json.dumps(legacy_response, indent=2) + "\n")

    scope_error = (scope_response.get("error") or {})
    legacy_error = (legacy_response.get("error") or {})
    result = scope_response.get("result") or {}
    receipt = {}
    if isinstance(result, dict):
        receipt = (result.get("receipt") or result.get("response", {})
                   .get("receipt") or {})
    checks = [
        {"check": "wire_scope_arguments_accepted",
         "ok": bool(scope_response.get("ok")), "detail": scope_error or None},
        {"check": "provider_catalog_declares_scope_arguments",
         "ok": any(arg.get("name") == "ue_identity"
                   for binding in ((catalog.get("result") or {}).get("bindings") or [])
                   for arg in (binding.get("arguments") or [])
                   if binding.get("backendOperationId")
                   == "openamsm.smf.mas.receipt.query")
         and any(arg.get("name") == "psi"
                 for binding in ((catalog.get("result") or {}).get("bindings") or [])
                 for arg in (binding.get("arguments") or [])
                 if binding.get("backendOperationId")
                 == "openamsm.smf.mas.receipt.query"),
         "detail": "provider catalog binding arguments"},
        {"check": "owner_receipt_returned",
         "ok": bool(receipt.get("receiptId")), "detail": receipt or None},
        {"check": "owner_receipt_identity",
         "ok": receipt.get("receiptId") == EXPECTED_RECEIPT
         and receipt.get("state") == "COMMITTED"
         and receipt.get("phase") == "TERMINAL"
         and receipt.get("originalInvocationId") == ORIGINAL,
         "detail": {"receiptId": receipt.get("receiptId"),
                    "state": receipt.get("state"),
                    "phase": receipt.get("phase"),
                    "originalInvocationId": receipt.get("originalInvocationId")}},
        {"check": "legacy_occurrence_only_rejected",
         "ok": legacy_response.get("ok") is False,
         "detail": legacy_error or None},
    ]
    verdict = {"verdict": "PASS" if all(c["ok"] for c in checks) else "FAIL",
               "checks": checks,
               "failedChecks": [c["check"] for c in checks if not c["ok"]],
               "scopeInvokeError": scope_error or None,
               "legacyInvokeError": legacy_error or None,
               "expectedReceiptId": EXPECTED_RECEIPT}
    (out / "receipt-query-fixed-result.json").write_text(
        json.dumps(verdict, indent=2) + "\n")
    print(json.dumps({"verdict": verdict["verdict"],
                      "failedChecks": verdict["failedChecks"],
                      "scopeError": scope_error or None}, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
