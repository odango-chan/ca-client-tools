#!/usr/bin/env python3
"""Strict Owner-receipt / commit-proof validation for the Provider->Owner
mutation in this live run.

The verdict is FAIL unless the Owner receipt itself says TERMINAL/COMMITTED with
a matching commit proof and every declared binding matches the exact Provider
invocation and Host scope. HTTP 200 alone is never evidence.

Usage:
  validate-receipt.py --evidence <dir> --contracts <provider-worktree>/contracts/owner/openamsm-mas/1.6.0 \
      --runtime-binding-id upn-modify-qos-delta --callable UPN.MODIFY_QOS_DELTA \
      --mas UPN --op MODIFY_UP_SESSION --step-id c-apply \
      --deployment-id urn:connectionagent:deployment:ac-lab \
      --owner-instance-id urn:openamsm:owner-instance:smf-local-wsl \
      --original-invocation-id occ-provider-live-upn-modify-qos-delta-01 \
      --supi imsi-999700000000001 --psi 6 --session-ref provider-live-session-20261208 \
      --build-identity sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from jsonschema import Draft202012Validator, RefResolver


def load(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def schema_validator(schema_path: Path, store: dict[str, dict]) -> Draft202012Validator:
    schema = load(schema_path)
    resolver = RefResolver(base_uri=schema_path.as_uri(), referrer=schema, store=store)
    return Draft202012Validator(schema, resolver=resolver)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--evidence", required=True)
    parser.add_argument("--contracts", required=True)
    parser.add_argument("--runtime-binding-id", default="upn-modify-qos-delta")
    parser.add_argument("--callable", default="UPN.MODIFY_QOS_DELTA")
    parser.add_argument("--mas", default="UPN")
    parser.add_argument("--op", default="MODIFY_UP_SESSION")
    parser.add_argument("--step-id", default="c-apply")
    parser.add_argument("--deployment-id", required=True)
    parser.add_argument("--owner-instance-id", required=True)
    parser.add_argument("--original-invocation-id", required=True)
    parser.add_argument("--supi", required=True)
    parser.add_argument("--psi", type=int, required=True)
    parser.add_argument("--session-ref", required=True)
    parser.add_argument("--build-identity", required=True)
    parser.add_argument("--expect-qfi", default="1")
    parser.add_argument("--expect-five-qi", default="9")
    parser.add_argument("--expect-gfbr-ul", default="200000")
    parser.add_argument("--expect-gfbr-dl", default="400000")
    parser.add_argument("--expect-mfbr-ul", default="500000")
    parser.add_argument("--expect-mfbr-dl", default="1000000")
    parser.add_argument("--output", default="")
    parser.add_argument("--qos-delta-state", default="APPLIED")
    args = parser.parse_args()

    evidence = Path(args.evidence)
    contracts = Path(args.contracts)
    checks: list[dict] = []

    def check(name: str, ok: bool, detail: object = "") -> None:
        checks.append({"check": name, "ok": bool(ok), "detail": detail})

    mutation = load(evidence / "mutation-response.json")
    observation = (mutation.get("response") or {}).get("observation") or {}
    outputs = observation.get("outputs") or {}
    receipt_inline = observation.get("receipt")
    check("provider_http_200", mutation.get("httpStatus") == 200, mutation.get("httpStatus"))
    check("observation_code_wire_ok", observation.get("code") == "WIRE_OK", observation.get("code"))
    check("owner_http_200", observation.get("httpStatus") == 200, observation.get("httpStatus"))
    check("qos_delta_state", outputs.get("qos_delta_state") == args.qos_delta_state,
          outputs.get("qos_delta_state"))
    check("n1n2_dispatched", outputs.get("n1n2_dispatched") == "1",
          outputs.get("n1n2_dispatched"))
    for name, expected in (
        ("qfi", args.expect_qfi),
        ("five_qi", args.expect_five_qi),
        ("gfbr_ul", args.expect_gfbr_ul),
        ("gfbr_dl", args.expect_gfbr_dl),
        ("mfbr_ul", args.expect_mfbr_ul),
        ("mfbr_dl", args.expect_mfbr_dl),
    ):
        check(f"owner_output_{name}", outputs.get(name) == expected, outputs.get(name))
    check("inline_receipt_present", isinstance(receipt_inline, dict), type(receipt_inline).__name__)

    receipt = receipt_inline
    evidence_read_status = []
    query_path = evidence / "receipt-query-response.json"
    query_error_path = evidence / "receipt-query-error.json"
    if query_path.is_file():
        query = load(query_path)
        queried = (query.get("response") or {}).get("receipt")
        evidence_read_status.append({"check": "provider_receipt_query",
                                     "ok": isinstance(queried, dict),
                                     "detail": type(queried).__name__})
        if isinstance(queried, dict) and isinstance(receipt_inline, dict):
            same = queried.get("receiptId") == receipt_inline.get("receiptId")
            evidence_read_status.append({"check": "provider_receipt_query_matches_inline",
                                         "ok": same,
                                         "detail": {"query": queried.get("receiptId"),
                                                    "inline": receipt_inline.get("receiptId")}})
        if isinstance(queried, dict):
            receipt = queried
    elif query_error_path.is_file():
        # The Owner 1.6.0 receipt READ (POST /nsmf-mas-orchestration/v1/receipt)
        # additionally requires ue_identity/psi in the body, while the Provider
        # MAS.RECEIPT_QUERY binding sends only the exact occurrence
        # (originalInvocationId/deploymentId/ownerInstanceId). The Owner answers
        # 400 and the Provider maps it to REMOTE_TRANSPORT_ERROR. This is an
        # evidence-READ binding gap, not a commit failure: the mutation response
        # itself carries the Owner receipt inline and the Owner's durable record
        # is read independently below.
        evidence_read_status.append({
            "check": "provider_receipt_query",
            "ok": False,
            "detail": {"fault": load(query_error_path).get("providerFault"),
                       "ownerContractNote": "Owner receipt READ requires ue_identity/psi"},
        })
    else:
        evidence_read_status.append({"check": "provider_receipt_query",
                                     "ok": False, "detail": "not run"})

    direct_path = evidence / "owner-receipt-direct.json"
    if direct_path.is_file():
        direct = (load(direct_path).get("receipt") or {})
        same_id = (isinstance(receipt, dict) and direct.get("receiptId") == receipt.get("receiptId"))
        evidence_read_status.append({
            "check": "owner_direct_receipt_matches_inline",
            "ok": same_id and direct.get("state") == "COMMITTED",
            "detail": {"directReceiptId": direct.get("receiptId"),
                       "directState": direct.get("state")},
        })

    if not isinstance(receipt, dict):
        verdict = {"verdict": "FAIL", "reason": "no Owner receipt in the Provider observation",
                   "checks": checks}
        print(json.dumps(verdict, indent=2))
        return 1

    # JSON Schema validation against the pinned Owner 1.6.0 publication.
    proof_schema = load(contracts / "proof.schema.json")
    receipt_schema_path = contracts / "receipt.schema.json"
    store = {
        proof_schema["$id"]: proof_schema,
        receipt_schema_path.as_uri(): load(receipt_schema_path),
    }
    validator = schema_validator(receipt_schema_path, store)
    schema_errors = sorted(validator.iter_errors(receipt), key=lambda e: list(e.path))
    check("receipt_schema_valid", not schema_errors,
          [f"{'/'.join(map(str, e.path))}: {e.message}" for e in schema_errors][:8])

    commit = receipt.get("commit") or {}
    commit_schema_errors = []
    if not isinstance(commit, dict) or not commit:
        commit_schema_errors = ["receipt.commit missing"]
    else:
        proof_validator = schema_validator(contracts / "proof.schema.json", store)
        commit_schema_errors = sorted(proof_validator.iter_errors(commit),
                                      key=lambda e: list(e.path))
    check("commit_proof_schema_valid", not commit_schema_errors,
          [f"{'/'.join(map(str, e.path))}: {e.message}" for e in commit_schema_errors][:8])

    check("receipt_schema_version",
          receipt.get("schemaVersion") == "openamsm.mas-mutation-receipt/v1",
          receipt.get("schemaVersion"))
    check("receipt_phase_terminal", receipt.get("phase") == "TERMINAL", receipt.get("phase"))
    check("receipt_state_committed", receipt.get("state") == "COMMITTED", receipt.get("state"))
    check("commit_state_committed", commit.get("commitState") == "COMMITTED",
          commit.get("commitState"))
    check("original_invocation_id",
          receipt.get("originalInvocationId") == args.original_invocation_id,
          receipt.get("originalInvocationId"))
    check("commit_original_invocation_id",
          commit.get("originalInvocationId") == args.original_invocation_id,
          commit.get("originalInvocationId"))
    operation = receipt.get("operation") or {}
    check("operation_callable", operation.get("callable") == args.callable,
          operation.get("callable"))
    check("operation_mas", operation.get("mas") == args.mas, operation.get("mas"))
    check("operation_op", operation.get("op") == args.op, operation.get("op"))
    check("operation_step_id", operation.get("stepId") == args.step_id, operation.get("stepId"))
    check("operation_effect", operation.get("effect") == "MUTATION", operation.get("effect"))
    owner = receipt.get("owner") or {}
    check("owner_id", owner.get("id") == "openamsm.smf.mas", owner.get("id"))
    check("owner_instance_id", owner.get("instanceId") == args.owner_instance_id,
          owner.get("instanceId"))
    check("owner_deployment_id", owner.get("deploymentId") == args.deployment_id,
          owner.get("deploymentId"))
    check("owner_build_identity", owner.get("buildIdentity") == args.build_identity,
          owner.get("buildIdentity"))
    scope = receipt.get("scope") or {}
    check("scope_supi", scope.get("supi") == args.supi, scope.get("supi"))
    check("scope_psi", scope.get("psi") == args.psi, scope.get("psi"))
    check("scope_session_ref", scope.get("sessionRef") == args.session_ref,
          scope.get("sessionRef"))
    check("scope_session_generation",
          isinstance(scope.get("sessionGeneration"), str) and scope["sessionGeneration"] != "",
          scope.get("sessionGeneration"))
    transaction = receipt.get("transaction") or {}
    check("transaction_correlation_id",
          isinstance(transaction.get("correlationId"), str) and transaction["correlationId"] != "",
          transaction.get("correlationId"))
    n4 = transaction.get("n4Seid")
    check("transaction_n4_seid_decimal",
          isinstance(n4, str) and n4.isdigit() and str(int(n4)) == n4, n4)
    check("receipt_id_present",
          isinstance(receipt.get("receiptId"), str) and receipt["receiptId"].startswith("sha256:"),
          receipt.get("receiptId"))
    check("result_digest_present",
          isinstance(receipt.get("resultDigest"), str) and receipt["resultDigest"].startswith("sha256:"),
          receipt.get("resultDigest"))

    failed = [c for c in checks if not c["ok"]]
    evidence_failed = [c for c in evidence_read_status if not c["ok"]]
    verdict = {
        "verdict": "PASS" if not failed else "FAIL",
        "commitVerdict": "PASS" if not failed else "FAIL",
        "evidenceReadVerdict": "PASS" if not evidence_failed else "FAIL",
        "runtimeBindingId": args.runtime_binding_id,
        "callable": args.callable,
        "originalInvocationId": args.original_invocation_id,
        "receiptId": receipt.get("receiptId"),
        "phase": receipt.get("phase"),
        "state": receipt.get("state"),
        "commitState": commit.get("commitState"),
        "ownerBuildIdentity": owner.get("buildIdentity"),
        "n4Seid": n4,
        "checks": checks,
        "evidenceReadChecks": evidence_read_status,
        "failedChecks": [c["check"] for c in failed],
    }
    rendered = json.dumps(verdict, indent=2)
    print(rendered)
    if args.output:
        Path(args.output).write_text(rendered + "\n", encoding="utf-8")
    return 0 if not failed else 1


if __name__ == "__main__":
    raise SystemExit(main())
