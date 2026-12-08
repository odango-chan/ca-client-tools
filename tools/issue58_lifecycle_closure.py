"""Issue #58 phase B: derive the lifecycle callable closure.

Reads the three CA-SL 1.6.0 lifecycle Skills (ca-skills PR #105) and the Owner
1.6.0 capability contracts, then emits the EXACT set of Owner Callables the Demo
lifecycle requires.

This is deliberately derived from the Skills, not from "all 21 Owner mutations":
#58 requires binding only what Create/Modify(QoS)/Release actually use.

Write the result next to the delta so the sidecar generation step consumes a
recorded closure instead of a hand-maintained list.

    python tools/issue58_lifecycle_closure.py \
        --skills-root <ca-skills> \
        --owner-capability-contracts <owner>/capability-contracts.yaml \
        --provider-root . \
        --out artifacts/issue58/lifecycle-callable-closure.json
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any

LIFECYCLE_SKILLS = (
    ("create", "establish-pdu-session-mas"),
    ("modify", "modify-pdu-session-mas"),
    ("release", "release-pdu-session-mas"),
)

#: Capabilities satisfied by the family-level Free5GC Codec READ surface, not by a
#: business Owner mutation. They must never be turned into business Callables.
PROTOCOL_CODEC_CAPABILITIES = frozenset(
    {
        "protocol.nas.5gsm.decode",
        "protocol.ngap.n2-sm-transfer.decode",
    }
)

#: Host-side observation capabilities served by Provider READs.
PROVIDER_READ_CAPABILITIES = frozenset({"openamsm.smf.mas.context.read"})


def load_skill_capabilities(skills_root: Path) -> dict[str, list[str]]:
    import yaml

    result: dict[str, list[str]] = {}
    for phase, skill in LIFECYCLE_SKILLS:
        contract = skills_root / "skills" / skill / "assurance" / "contract.yaml"
        if not contract.is_file():
            raise SystemExit(f"missing skill contract: {contract}")
        document = yaml.safe_load(contract.read_text(encoding="utf-8"))
        capabilities = document.get("capabilities")
        if not isinstance(capabilities, list) or not capabilities:
            raise SystemExit(f"{contract}: capabilities must be a non-empty list")
        result[phase] = [str(item) for item in capabilities]
    return result


def load_owner_capabilities(path: Path) -> dict[str, dict[str, Any]]:
    import yaml

    document = yaml.safe_load(path.read_text(encoding="utf-8"))
    capabilities = document.get("spec", {}).get("capabilities")
    if not isinstance(capabilities, list):
        raise SystemExit("owner capability-contracts: spec.capabilities missing")
    result: dict[str, dict[str, Any]] = {}
    for capability in capabilities:
        capability_id = capability.get("id")
        callables = capability.get("callables")
        if not isinstance(capability_id, str) or not isinstance(callables, list):
            raise SystemExit("owner capability contract entry is malformed")
        if len(callables) != 1:
            raise SystemExit(
                f"{capability_id}: Owner 1.6.0 requires exactly one Callable per "
                f"Capability, found {len(callables)}"
            )
        result[capability_id] = callables[0]
    return result


def build_closure(
    skill_capabilities: dict[str, list[str]],
    owner_capabilities: dict[str, dict[str, Any]],
    provider_typed: set[str],
) -> dict[str, Any]:
    per_skill: dict[str, Any] = {}
    required_mutations: dict[str, dict[str, Any]] = {}
    required_codec: set[str] = set()
    required_provider_reads: set[str] = set()
    unresolved: list[str] = []

    for phase, capabilities in skill_capabilities.items():
        entries: list[dict[str, Any]] = []
        for capability_id in capabilities:
            if capability_id in PROTOCOL_CODEC_CAPABILITIES:
                required_codec.add(capability_id)
                entries.append(
                    {
                        "capabilityId": capability_id,
                        "kind": "protocol-codec-read",
                        "note": "family-level Free5GC Codec READ; not a business Callable",
                    }
                )
                continue
            if capability_id in PROVIDER_READ_CAPABILITIES:
                required_provider_reads.add(capability_id)
                entries.append(
                    {
                        "capabilityId": capability_id,
                        "kind": "provider-read",
                        "note": "Provider READ observation; never enters the Mutation Journal",
                    }
                )
                continue
            callable_entry = owner_capabilities.get(capability_id)
            if callable_entry is None:
                unresolved.append(capability_id)
                continue
            callable_id = callable_entry.get("id")
            if callable_entry.get("effect") != "MUTATION":
                raise SystemExit(
                    f"{capability_id}: Owner effect is not MUTATION "
                    f"({callable_entry.get('effect')!r})"
                )
            has_handler = callable_id in provider_typed
            if not has_handler:
                unresolved.append(capability_id)
            required_mutations[callable_id] = {
                "capabilityId": capability_id,
                "callableId": callable_id,
                "effect": callable_entry["effect"],
                "kind": callable_entry.get("kind"),
                "providerTypedHandler": has_handler,
                "requiredBy": sorted(
                    {
                        *(required_mutations.get(callable_id, {}).get("requiredBy", [])),
                        phase,
                    }
                ),
            }
            entries.append(
                {
                    "capabilityId": capability_id,
                    "kind": "owner-mutation",
                    "callableId": callable_id,
                    "effect": callable_entry["effect"],
                }
            )
        per_skill[phase] = {"skill": dict(LIFECYCLE_SKILLS)[phase], "entries": entries}

    # Recompute requiredBy deterministically across phases.
    for phase, capabilities in skill_capabilities.items():
        for capability_id in capabilities:
            entry = owner_capabilities.get(capability_id)
            if entry is None:
                continue
            record = required_mutations.get(entry["id"])
            if record is not None:
                phases = set(record["requiredBy"])
                phases.add(phase)
                record["requiredBy"] = sorted(phases)

    return {
        "kind": "LifecycleCallableClosure",
        "issue": "odango-chan/ca-client-tools#58",
        "parentGoal": "odango-chan/ca-agent-next#197",
        "skillsSource": "ca-skills PR #105 (CA-SL 1.6.0 YAML lifecycle Skills)",
        "perSkill": per_skill,
        "requiredOwnerMutations": dict(sorted(required_mutations.items())),
        "requiredOwnerMutationCount": len(required_mutations),
        "requiredProtocolCodecReads": sorted(required_codec),
        "requiredProviderReads": sorted(required_provider_reads),
        "unresolvedCapabilities": sorted(set(unresolved)),
        "deliberatelyExcluded": {
            "ownerMutationsNotRequiredByLifecycle": [
                callable_id
                for callable_id in sorted(provider_typed)
                if callable_id not in required_mutations
                and callable_id
                not in {
                    "SSM.PARSE_N1_MODIFY",
                    "SSM.PARSE_N1_RELEASE",
                }
            ],
            "note": (
                "#58 requires binding only what the three lifecycle Skills use. "
                "Every other Owner mutation stays unbound for this Demo."
            ),
        },
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--skills-root", required=True, type=Path)
    parser.add_argument("--owner-capability-contracts", required=True, type=Path)
    parser.add_argument("--provider-root", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    arguments = parser.parse_args()

    import re

    bindings_src = (
        arguments.provider_root
        / "internal"
        / "openamsm"
        / "smf"
        / "mas"
        / "bindings.go"
    ).read_text(encoding="utf-8")
    provider_typed = set(
        re.findall(r'"([A-Z]+\.[A-Z_0-9]+)":\s*\{', bindings_src)
    )

    closure = build_closure(
        load_skill_capabilities(arguments.skills_root),
        load_owner_capabilities(arguments.owner_capability_contracts),
        provider_typed,
    )
    arguments.out.parent.mkdir(parents=True, exist_ok=True)
    arguments.out.write_text(
        json.dumps(closure, indent=2, sort_keys=True) + "\n", encoding="utf-8"
    )
    print(f"wrote {arguments.out}")
    print("required owner mutations:", closure["requiredOwnerMutationCount"])
    for callable_id, record in closure["requiredOwnerMutations"].items():
        print(f"  {callable_id:28s} <- {record['capabilityId']:32s} {record['requiredBy']}")
    print("protocol codec reads:", closure["requiredProtocolCodecReads"])
    print("provider reads:", closure["requiredProviderReads"])
    print("unresolved:", closure["unresolvedCapabilities"])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
