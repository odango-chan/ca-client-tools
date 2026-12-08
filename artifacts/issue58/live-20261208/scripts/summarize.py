#!/usr/bin/env python3
"""Build the human result table and the machine result summary for one live run.

Everything is derived from captured evidence files only; nothing is assumed.
"""
from __future__ import annotations

import json
import sys
from pathlib import Path

EXPECTED_BUILD_IDENTITY = (
    "sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b"
)


def read(out: Path, name: str):
    path = out / name
    return json.loads(path.read_text()) if path.is_file() else None


def pdu_summary(pdu) -> str:
    if not pdu:
        return "absent"
    items = pdu.get("items") or []
    if not items:
        return "absent"
    session = (items[0].get("pdu") or [{}])[0]
    flows = session.get("qos_flows") or []
    flow_text = "; ".join(
        f"qfi={f.get('qfi')} 5qi={f.get('5qi')}"
        + (f" gbr={f.get('gbr_ul')}/{f.get('gbr_dl')}" if "gbr_ul" in f else "")
        + (f" mbr={f.get('mbr_ul')}/{f.get('mbr_dl')}" if "mbr_ul" in f else "")
        for f in flows
    )
    return (f"pdu_state={session.get('pdu_state')} [{flow_text}] "
            f"n3_upf_teid={(session.get('n3') or {}).get('upf', {}).get('teid')}")


def upf_session_count(out: Path, name: str):
    path = out / name
    if not path.is_file():
        return None
    for line in path.read_text(errors="replace").splitlines():
        if line.startswith("fivegs_upffunction_upf_sessionnbr"):
            return line.split()[-1]
    return None


def main() -> int:
    out = Path(sys.argv[1])
    validation = read(out, "receipt-validation.json") or {}
    release_validation = read(out, "release-validation.json") or {}
    mutation = read(out, "mutation-response.json") or {}
    observation = (mutation.get("response") or {}).get("observation") or {}
    outputs = observation.get("outputs") or {}
    receipt = observation.get("receipt") or {}
    commit = receipt.get("commit") or {}
    provider = read(out, "provider-initialize.json") or {}
    peer = read(out, "session-at-barrier.json") or {}
    peer0 = (peer.get("sessions") or [{}])[0]
    release = read(out, "release-response.json") or {}
    release_obs = (release.get("response") or {}).get("observation") or {}
    release_receipt = release_obs.get("receipt") or {}
    release_commit = release_receipt.get("commit") or {}
    pdu_pre = read(out, "pdu-info-pre.json")
    pdu_post = read(out, "pdu-info-post.json")
    pdu_release = read(out, "pdu-info-after-release.json")
    direct = read(out, "owner-receipt-direct.json") or {}
    direct_receipt = direct.get("receipt") or {}

    qer_text = ""
    if (out / "pfcp-update-qer-summary.txt").is_file():
        qer_text = (out / "pfcp-update-qer-summary.txt").read_text()

    def qer_value(label: str):
        for line in qer_text.splitlines():
            if label in line and ":" in line:
                return line.split(":", 1)[1].strip()
        return None

    message_types = [line.split(":", 1)[1].strip()
                     for line in qer_text.splitlines() if "Message Type" in line]
    qer = {
        "messageTypes": message_types,
        "qerId": qer_value("QER ID: 1"),
        "ulGbr": qer_value("UL GBR"),
        "dlGbr": qer_value("DL GBR"),
        "ulMbr": qer_value("UL MBR"),
        "dlMbr": qer_value("DL MBR"),
    }
    release_messages = []
    if (out / "release-pfcp-messages.tsv").is_file():
        for line in (out / "release-pfcp-messages.tsv").read_text().splitlines():
            parts = line.split("\t")
            if len(parts) >= 5:
                release_messages.append(parts[4])

    checks = validation.get("checks", [])
    def check_ok(name: str) -> bool:
        return any(c["check"] == name and c["ok"] for c in checks)

    query_read_ok = any(c["check"] == "provider_receipt_query" and c["ok"]
                        for c in validation.get("evidenceReadChecks", []))
    direct_read_ok = any(c["check"] == "owner_direct_receipt_matches_inline" and c["ok"]
                         for c in validation.get("evidenceReadChecks", []))
    pdu_post_text = pdu_summary(pdu_post)
    pdu_post_modified = all(
        token in pdu_post_text for token in
        ("gbr=200000/400000", "mbr=500000/1000000"))

    rows = [
        ("session_create",
         "PASS" if peer0.get("createStatus") == 201 and peer0.get("state") in
         ("UPDATE_ACKNOWLEDGED", "ESTABLISHED") else "FAIL",
         f"createStatus={peer0.get('createStatus')} state={peer0.get('state')} "
         f"smContextRef={str(peer0.get('logicalSmContextUri','')).rsplit('/',1)[-1]}"),
        ("provider_start", "PASS" if provider else "FAIL",
         f"providerId={provider.get('providerId')} "
         f"providerVersion={provider.get('providerVersion')} "
         f"catalogVersion={provider.get('catalogVersion')}"),
        ("provider_owner_read",
         "PASS" if (read(out, "owner-read-response.json") or {}).get("httpStatus") == 200 else "FAIL",
         "Owner UPN context status="
         + str(((read(out, "owner-read-response.json") or {}).get("response") or {}).get("status"))),
    ]
    if "sessionGeneration" in (receipt.get("scope") or {}):
        rows.append(("receipt_scope_generation", "INFO",
                     "scope.sessionGeneration="
                     + str((receipt.get("scope") or {}).get("sessionGeneration"))))
    rows += [
        ("mutation_provider_http",
         "PASS" if mutation.get("httpStatus") == 200 else "FAIL",
         f"httpStatus={mutation.get('httpStatus')}"),
        ("mutation_observation",
         "PASS" if observation.get("code") == "WIRE_OK" else "FAIL",
         f"qos_delta_state={outputs.get('qos_delta_state')} "
         f"n1n2_dispatched={outputs.get('n1n2_dispatched')} qfi={outputs.get('qfi')} "
         f"five_qi={outputs.get('five_qi')} "
         f"gfbr={outputs.get('gfbr_ul')}/{outputs.get('gfbr_dl')} "
         f"mfbr={outputs.get('mfbr_ul')}/{outputs.get('mfbr_dl')}"),
        ("receipt_schema", "PASS" if check_ok("receipt_schema_valid") else "FAIL",
         "Owner mutation-receipt/v1 + commit-proof JSON Schema"),
        ("receipt_phase_state",
         "PASS" if receipt.get("phase") == "TERMINAL" and receipt.get("state") == "COMMITTED" else "FAIL",
         f"phase={receipt.get('phase')} state={receipt.get('state')} "
         f"receiptId={receipt.get('receiptId')}"),
        ("commit_proof", "PASS" if commit.get("commitState") == "COMMITTED" else "FAIL",
         f"commitState={commit.get('commitState')} "
         f"originalInvocationId={commit.get('originalInvocationId')}"),
        ("receipt_identity",
         "PASS" if (receipt.get("owner") or {}).get("buildIdentity") == EXPECTED_BUILD_IDENTITY else "FAIL",
         "owner.buildIdentity=" + str((receipt.get("owner") or {}).get("buildIdentity"))),
        ("owner_durable_receipt_read", "PASS" if direct_read_ok else "FAIL",
         "direct Owner READ receiptId=" + str(direct_receipt.get("receiptId"))
         + " state=" + str(direct_receipt.get("state"))),
        ("provider_receipt_query_read", "PASS" if query_read_ok else "FAIL",
         "MAS.RECEIPT_QUERY evidence READ: " + ("OK" if query_read_ok else
          "Owner 1.6.0 READ requires ue_identity/psi; Provider sends only the exact occurrence "
          "-> Owner 400 -> REMOTE_TRANSPORT_ERROR")),
        ("pfcp_update_qer_52_53",
         "PASS" if qer["messageTypes"] and qer["ulGbr"] == "200" and qer["dlGbr"] == "400"
         and qer["ulMbr"] == "500" and qer["dlMbr"] == "1000" else "FAIL",
         f"{qer['messageTypes']} QER id={qer['qerId']} GBR UL={qer['ulGbr']} DL={qer['dlGbr']} kbps "
         f"MBR UL={qer['ulMbr']} DL={qer['dlMbr']} kbps"),
        ("smf_pdu_info_pre", "PASS" if pdu_pre and "pdu_state=active" in pdu_summary(pdu_pre) else "FAIL",
         pdu_summary(pdu_pre)),
        ("smf_pdu_info_post_modified_qos", "PASS" if pdu_post_modified else "FAIL",
         pdu_summary(pdu_post)),
        ("upf_session_count_post", "PASS" if upf_session_count(out, "upf-metrics-post.txt") == "1" else "FAIL",
         "fivegs_upffunction_upf_sessionnbr=" + str(upf_session_count(out, "upf-metrics-post.txt"))),
        ("release_binding",
         ("PASS" if release.get("httpStatus") == 200 and release_receipt.get("state") == "COMMITTED" else "FAIL")
         if release else "NOT_RUN",
         f"callable=UPN.DELETE_UP_SESSION httpStatus={release.get('httpStatus')} "
         f"code={release_obs.get('code')} receipt_state={release_receipt.get('state')} "
         f"commitState={release_commit.get('commitState')} "
         f"commitBasis={release_receipt.get('commitBasis')}"),
        ("release_receipt_schema",
         ("PASS" if release_validation.get("verdict") == "PASS" else "FAIL")
         if release_validation else "NOT_RUN",
         "receiptSchema=" + str(release_validation.get("receiptSchemaValid"))
         + " commitProof=" + str(release_validation.get("commitProofValid"))),
        ("release_pfcp_delete_54_55",
         ("PASS" if "54" in release_messages and "55" in release_messages else "FAIL")
         if release_messages else "NOT_RUN",
         "PFCP message types=" + str(release_messages)),
        ("smf_pdu_info_after_release", "INFO", pdu_summary(pdu_release)),
        ("upf_session_count_after_release",
         ("PASS" if upf_session_count(out, "upf-metrics-after-release.txt") == "0" else "FAIL")
         if release else "NOT_RUN",
         "fivegs_upffunction_upf_sessionnbr="
         + str(upf_session_count(out, "upf-metrics-after-release.txt"))),
    ]

    lines = ["| step | verdict | detail |", "|---|---|---|"]
    for name, verdict, detail in rows:
        lines.append(f"| {name} | {verdict} | {detail} |")
    table = "\n".join(lines) + "\n"
    (out / "RESULT-TABLE.md").write_text(table,
                                         encoding="utf-8")
    summary = {
        "rows": [{"step": n, "verdict": v, "detail": d} for n, v, d in rows],
        "provider": provider,
        "mutation": {"httpStatus": mutation.get("httpStatus"),
                     "code": observation.get("code"), "outputs": outputs},
        "receipt": {
            "receiptId": receipt.get("receiptId"),
            "phase": receipt.get("phase"),
            "state": receipt.get("state"),
            "commitState": commit.get("commitState"),
            "ownerBuildIdentity": (receipt.get("owner") or {}).get("buildIdentity"),
            "originalInvocationId": receipt.get("originalInvocationId"),
            "scope": receipt.get("scope"),
            "operation": receipt.get("operation"),
            "transaction": receipt.get("transaction"),
        },
        "releaseReceipt": {
            "receiptId": release_receipt.get("receiptId"),
            "phase": release_receipt.get("phase"),
            "state": release_receipt.get("state"),
            "commitState": release_commit.get("commitState"),
            "commitBasis": release_receipt.get("commitBasis"),
            "operation": release_receipt.get("operation"),
            "scope": release_receipt.get("scope"),
            "transaction": release_receipt.get("transaction"),
        },
        "pfcpUpdateQer": qer,
        "releasePfcpMessageTypes": release_messages,
        "pduInfo": {
            "pre": pdu_summary(pdu_pre),
            "post": pdu_summary(pdu_post),
            "afterRelease": pdu_summary(pdu_release),
        },
        "validationVerdict": validation.get("verdict"),
        "commitVerdict": validation.get("commitVerdict"),
        "evidenceReadVerdict": validation.get("evidenceReadVerdict"),
        "releaseValidationVerdict": release_validation.get("verdict"),
        "failedChecks": validation.get("failedChecks", []),
    }
    (out / "result-summary.json").write_text(json.dumps(summary, indent=2) + "\n",
                                             encoding="utf-8")
    print(table)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
