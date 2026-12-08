#!/usr/bin/env python3
"""Strict validation of the release-side Owner receipt / commit proof captured
through the Provider's UPN.DELETE_UP_SESSION binding."""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from jsonschema import Draft202012Validator, RefResolver


def load(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def validator_for(schema_path: Path, store: dict) -> Draft202012Validator:
    schema = load(schema_path)
    return Draft202012Validator(
        schema, resolver=RefResolver(base_uri=schema_path.as_uri(), referrer=schema, store=store))


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--evidence", required=True)
    parser.add_argument("--contracts", required=True)
    parser.add_argument("--deployment-id", required=True)
    parser.add_argument("--owner-instance-id", required=True)
    parser.add_argument("--original-invocation-id", required=True)
    parser.add_argument("--supi", required=True)
    parser.add_argument("--psi", type=int, required=True)
    parser.add_argument("--session-ref", required=True)
    parser.add_argument("--build-identity", required=True)
    parser.add_argument("--callable", default="UPN.DELETE_UP_SESSION")
    parser.add_argument("--mas", default="UPN")
    parser.add_argument("--op", default="DELETE_UP_SESSION")
    parser.add_argument("--step-id", default="r2")
    parser.add_argument("--output", default="")
    args = parser.parse_args()

    evidence = Path(args.evidence)
    contracts = Path(args.contracts)
    response = load(evidence / "release-response.json")
    observation = (response.get("response") or {}).get("observation") or {}
    outputs = observation.get("outputs") or {}
    receipt = observation.get("receipt") or {}
    commit = receipt.get("commit") or {}
    checks: list[dict] = []

    def check(name, ok, detail=""):
        checks.append({"check": name, "ok": bool(ok), "detail": detail})

    check("provider_http_200", response.get("httpStatus") == 200, response.get("httpStatus"))
    check("observation_code_wire_ok", observation.get("code") == "WIRE_OK",
          observation.get("code"))
    check("released_output", outputs.get("released") == "1", outputs.get("released"))

    proof_schema = load(contracts / "proof.schema.json")
    receipt_schema_path = contracts / "receipt.schema.json"
    store = {proof_schema["$id"]: proof_schema,
             receipt_schema_path.as_uri(): load(receipt_schema_path)}
    errors = sorted(validator_for(receipt_schema_path, store).iter_errors(receipt),
                    key=lambda e: list(e.path))
    check("receipt_schema_valid", not errors,
          [f"{'/'.join(map(str, e.path))}: {e.message}" for e in errors][:8])
    commit_errors = sorted(validator_for(contracts / "proof.schema.json", store).iter_errors(commit),
                           key=lambda e: list(e.path))
    check("commit_proof_schema_valid", not commit_errors,
          [f"{'/'.join(map(str, e.path))}: {e.message}" for e in commit_errors][:8])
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
    owner = receipt.get("owner") or {}
    check("owner_build_identity", owner.get("buildIdentity") == args.build_identity,
          owner.get("buildIdentity"))
    check("owner_deployment_id", owner.get("deploymentId") == args.deployment_id,
          owner.get("deploymentId"))
    check("owner_instance_id", owner.get("instanceId") == args.owner_instance_id,
          owner.get("instanceId"))
    scope = receipt.get("scope") or {}
    check("scope_supi", scope.get("supi") == args.supi, scope.get("supi"))
    check("scope_psi", scope.get("psi") == args.psi, scope.get("psi"))
    check("scope_session_ref", scope.get("sessionRef") == args.session_ref,
          scope.get("sessionRef"))
    transaction = receipt.get("transaction") or {}
    check("transaction_correlation_id", bool(transaction.get("correlationId")),
          transaction.get("correlationId"))
    check("commit_basis_pfcp_delete", receipt.get("commitBasis") == "PFCP_DELETE",
          receipt.get("commitBasis"))

    failed = [c for c in checks if not c["ok"]]
    verdict = {
        "verdict": "PASS" if not failed else "FAIL",
        "receiptSchemaValid": not errors,
        "commitProofValid": not commit_errors,
        "receiptId": receipt.get("receiptId"),
        "phase": receipt.get("phase"),
        "state": receipt.get("state"),
        "commitState": commit.get("commitState"),
        "commitBasis": receipt.get("commitBasis"),
        "ownerBuildIdentity": owner.get("buildIdentity"),
        "failedChecks": [c["check"] for c in failed],
        "checks": checks,
    }
    rendered = json.dumps(verdict, indent=2)
    print(rendered)
    if args.output:
        Path(args.output).write_text(rendered + "\n", encoding="utf-8")
    return 0 if not failed else 1


if __name__ == "__main__":
    raise SystemExit(main())
