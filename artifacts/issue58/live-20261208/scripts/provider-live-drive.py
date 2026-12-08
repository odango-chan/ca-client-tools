#!/usr/bin/env python3
"""Drive the real Provider process (`ca-client-tools provider serve`) against
the real OpenAMSM Owner over the NDJSON Provider protocol v2.

Phase 1 (read):   prove the Provider talks to the real SMF via an Owner READ
                  (MAS context query) and report the live Owner data.
Phase 2 (mutate): invoke exactly one private typed MUTATION through the
                  Provider binding UPN.MODIFY_QOS_DELTA
                  (`openamsm.smf.mas.upn.modify_qos_delta`).
Phase 3 (read):   read back the durable Owner receipt through the Provider's
                  MAS.RECEIPT_QUERY evidence binding.

Every request/response frame is recorded verbatim; the orchestration token is
never inside a frame (it is injected by the Provider from trusted environment).
"""

from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

PROTOCOL_VERSION = "ca-client-tools.provider/v2"

DEFAULT_SUPI = "imsi-999700000000001"
DEFAULT_PSI = 6
DEFAULT_SM_CONTEXT_REF = "1"


def now_utc() -> datetime:
    return datetime.now(timezone.utc)


def rfc3339(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


class Provider:
    def __init__(self, binary: str, env: dict[str, str], workdir: Path, log_path: Path):
        self.binary = binary
        self.env = env
        self.request_seq = 0
        self.frames: list[dict] = []
        self.stderr_path = log_path.with_suffix(".stderr.log")
        self._stderr = self.stderr_path.open("wb")
        self.proc = subprocess.Popen(
            [binary, "provider", "serve"],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=self._stderr,
            env=env,
            cwd=str(workdir),
            bufsize=0,
        )

    def _next_id(self, label: str) -> str:
        self.request_seq += 1
        return f"prov-{label}-{self.request_seq:03d}"

    def call(self, method: str, params: dict, label: str) -> dict:
        request_id = self._next_id(label)
        frame = {
            "protocolVersion": PROTOCOL_VERSION,
            "type": "request",
            "requestId": request_id,
            "method": method,
            "params": params,
        }
        encoded = json.dumps(frame, separators=(",", ":"))
        self.proc.stdin.write(encoded.encode() + b"\n")
        self.proc.stdin.flush()
        line = self.proc.stdout.readline()
        if not line:
            raise RuntimeError(
                f"provider closed stdout before responding to {method}; "
                f"stderr: {self.stderr_path.read_text(errors='replace')[-2000:]}"
            )
        response = json.loads(line)
        self.frames.append(
            {"label": label, "request": frame, "response": response,
             "at": rfc3339(now_utc())}
        )
        if not response.get("ok"):
            raise RuntimeError(f"{method} failed: {json.dumps(response.get('error'))}")
        return response.get("result", {})

    def close(self) -> int:
        try:
            self.proc.stdin.close()
        except Exception:
            pass
        try:
            return self.proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            self.proc.kill()
            return -1
        finally:
            self._stderr.close()


def build_invocation(label: str, deadline_seconds: int = 90) -> dict:
    return {
        "invocationId": f"runtime-{label}-20261208",
        "producerInvocationId": f"producer-{label}-20261208",
        "deadline": rfc3339(now_utc() + timedelta(seconds=deadline_seconds)),
    }


def host_invocation(supi: str, psi: int, sm_context_ref: str,
                    deployment_id: str, owner_instance_id: str,
                    session_ref: str, original_invocation_id: str) -> dict:
    return {
        "version": "openamsm.mas-host-invocation/v1",
        "deploymentId": deployment_id,
        "ownerInstanceId": owner_instance_id,
        "originalInvocationId": original_invocation_id,
        "sessionRef": session_ref,
        "smContextRef": sm_context_ref,
        "supi": supi,
        "psi": psi,
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--provider", required=True, help="ca-client-tools binary")
    parser.add_argument("--out", required=True, help="evidence output directory")
    parser.add_argument("--supi", default=DEFAULT_SUPI)
    parser.add_argument("--psi", type=int, default=DEFAULT_PSI)
    parser.add_argument("--sm-context-ref", default=DEFAULT_SM_CONTEXT_REF)
    parser.add_argument("--mas-origin", default="http://10.30.20.4:7777")
    parser.add_argument("--query-token", default="change-me")
    parser.add_argument("--orch-token", default="change-me")
    parser.add_argument("--deployment-id", default="urn:connectionagent:deployment:ac-lab")
    parser.add_argument("--owner-instance-id",
                        default="urn:openamsm:owner-instance:smf-local-wsl")
    parser.add_argument("--session-ref", default="provider-live-session-20261208")
    parser.add_argument("--original-invocation-id",
                        default="occ-provider-live-upn-modify-qos-delta-01")
    parser.add_argument("--release-invocation-id",
                        default="occ-provider-live-upn-delete-up-session-01")
    parser.add_argument("--phase", default="all",
                        choices=["all", "read", "mutate", "receipt", "release"])
    # Owner contract units: the QoS-delta profile declares the four bitrate
    # inputs in bits per second (Owner source comment: "<bits/s>"). 200/400
    # kbps GFBR and 500/1000 kbps MFBR are therefore 200000/400000/500000/
    # 1000000 decimal strings.
    parser.add_argument("--qos", default="1:9:200000:400000:500000:1000000",
                        help="qfi:five_qi:gfbr_ul:gfbr_dl:mfbr_ul:mfbr_dl (bit/s)")
    args = parser.parse_args()

    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)

    env = dict(os.environ)
    env.update({
        "CA_OPENAMSM_MAS_INVOKE_ORIGIN": args.mas_origin,
        "CA_OPENAMSM_ORCH_TOKEN": args.orch_token,
        "CA_OPENAMSM_SMF_SBI_ORIGIN": args.mas_origin,
        "CA_OPENAMSM_QUERY_TOKEN": args.query_token,
        # Typed metrics read (SMF /pdu-info HTTP/1.1 listener) is also a live
        # Owner read; it is optional for the mutation itself.
        "CA_OPENAMSM_SMF_METRICS_ORIGIN": "http://10.30.20.4:9090",
    })

    provider = Provider(args.provider, env, out, out / "provider-frames.json")
    try:
        initialized = provider.call("initialize", {
            "hostInstanceId": "host-provider-live-20261208",
            "providerInstanceId": "provider-live-20261208",
            "limits": {
                "maxFrameBytes": 8388608,
                "maxInFlight": 8,
                "maxCallDurationMs": 30000,
            },
        }, "initialize")
        (out / "provider-initialize.json").write_text(
            json.dumps(initialized, indent=2) + "\n", encoding="utf-8")

        binding_ids = [
            "openamsm.smf.mas.context.read",
            "openamsm.smf.mas.receipt.query",
            "openamsm.smf.mas.upn.modify_qos_delta",
            "openamsm.smf.mas.upn.delete_up_session",
        ]
        catalog = provider.call("catalog", {"backendOperationIds": binding_ids}, "catalog")
        (out / "provider-catalog.json").write_text(
            json.dumps(catalog, indent=2) + "\n", encoding="utf-8")

        if args.phase in ("all", "read", "mutate", "receipt"):
            read = provider.call("invoke", {
                "backendOperationId": "openamsm.smf.mas.context.read",
                "arguments": {
                    "supi": args.supi,
                    "pduSessionId": args.psi,
                    "contextKind": "upn",
                },
                "invocation": build_invocation("owner-read"),
            }, "owner-read")
            (out / "owner-read-response.json").write_text(
                json.dumps(read, indent=2) + "\n", encoding="utf-8")

        if args.phase in ("all", "mutate", "receipt"):
            qfi, five_qi, gfbr_ul, gfbr_dl, mfbr_ul, mfbr_dl = args.qos.split(":")
            host = host_invocation(
                args.supi, args.psi, args.sm_context_ref,
                args.deployment_id, args.owner_instance_id,
                args.session_ref, args.original_invocation_id)
            mutation = provider.call("invoke", {
                "backendOperationId": "openamsm.smf.mas.upn.modify_qos_delta",
                "arguments": {
                    "ue_identity": args.supi,
                    "psi": args.psi,
                    "qos_flows_delta": "1",
                    "qfi": qfi,
                    "five_qi": five_qi,
                    "gfbr_ul": gfbr_ul,
                    "gfbr_dl": gfbr_dl,
                    "mfbr_ul": mfbr_ul,
                    "mfbr_dl": mfbr_dl,
                },
                "invocation": build_invocation("upn-modify-qos-delta"),
                "hostInvocation": host,
            }, "upn-modify-qos-delta")
            (out / "mutation-response.json").write_text(
                json.dumps(mutation, indent=2) + "\n", encoding="utf-8")

        if args.phase in ("all", "receipt"):
            try:
                receipt = provider.call("invoke", {
                    "backendOperationId": "openamsm.smf.mas.receipt.query",
                    "arguments": {
                        "originalInvocationId": args.original_invocation_id,
                        "deploymentId": args.deployment_id,
                        "ownerInstanceId": args.owner_instance_id,
                    },
                    "invocation": build_invocation("owner-receipt-query"),
                }, "owner-receipt-query")
                (out / "receipt-query-response.json").write_text(
                    json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
            except RuntimeError as error:
                # The Owner 1.6.0 receipt READ additionally requires
                # ue_identity/psi in the body; the Provider binding sends only
                # the exact occurrence. Record the real fault instead of
                # failing the mutation evidence capture.
                (out / "receipt-query-error.json").write_text(
                    json.dumps({"providerFault": str(error)}, indent=2) + "\n",
                    encoding="utf-8")

        if args.phase == "release":
            host = host_invocation(
                args.supi, args.psi, args.sm_context_ref,
                args.deployment_id, args.owner_instance_id,
                args.session_ref, args.release_invocation_id)
            release = provider.call("invoke", {
                "backendOperationId": "openamsm.smf.mas.upn.delete_up_session",
                "arguments": {
                    "ue_identity": args.supi,
                    "psi": args.psi,
                    "trigger": 1,
                },
                "invocation": build_invocation("upn-delete-up-session"),
                "hostInvocation": host,
            }, "upn-delete-up-session")
            (out / "release-response.json").write_text(
                json.dumps(release, indent=2) + "\n", encoding="utf-8")
    finally:
        exit_code = provider.close()
        (out / "provider-frames.json").write_text(
            json.dumps(provider.frames, indent=2) + "\n", encoding="utf-8")
        (out / "provider-exit.json").write_text(
            json.dumps({"exitCode": exit_code}, indent=2) + "\n", encoding="utf-8")
    print(f"provider frames: {len(provider.frames)}; evidence: {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
