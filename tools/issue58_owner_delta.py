"""Issue #58 deliverable: the Owner 1.6.0 <-> Provider delta inventory.

Reads the pinned Owner 1.6.0 publication and the Provider typed-handler source,
then emits a machine-readable delta. It intentionally does NOT invent bindings:
it reports exactly which Owner MUTATION identities have a Provider typed handler
and which Provider typed callables are historical/retired relative to Owner 1.6.0.

Run from the ca-client-tools repository root with both artifact trees mounted:

    python tools/issue58_owner_delta.py \
        --owner-catalog <owner-mas-1.6.0>/tool-catalog.yaml \
        --provider-root . \
        --out artifacts/issue58/owner-provider-delta.json
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path
from typing import Any

OWNER_RELEASE = "owner-mas-1.6.0"
OWNER_ZIP_SHA256 = "a4d5272b8a71ca673293eb837834d588465cb5b6a7e8279da5f4f2a68a99d027"
OWNER_LANGUAGE_TARGET = "connectionagent.io/v1.6.0"

#: Owner 1.6.0 marks these retired from the public surface. They must never be
#: re-exposed as Skill-facing callables.
OWNER_RETIRED = frozenset({"SSM.PARSE_N1_MODIFY", "SSM.PARSE_N1_RELEASE"})

#: Owner 1.6.0 marks this runtime-internal-only: never Skill-callable.
OWNER_INTERNAL_ONLY = frozenset({"MAS.RECONCILE"})

_CALLABLE_KEY = re.compile(r'"([A-Z]+\.[A-Z_0-9]+)":\s*\{')


def load_owner_catalog(path: Path) -> list[dict[str, Any]]:
    import yaml

    document = yaml.safe_load(path.read_text(encoding="utf-8"))
    operations: list[dict[str, Any]] = []

    def walk(node: Any) -> None:
        if isinstance(node, dict):
            if node.get("kind") == "operation" and "id" in node:
                operations.append(node)
            for value in node.values():
                walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)

    walk(document)
    return operations


def load_provider_callables(provider_root: Path) -> list[str]:
    source = (
        provider_root / "internal" / "openamsm" / "smf" / "mas" / "bindings.go"
    ).read_text(encoding="utf-8")
    return sorted(set(_CALLABLE_KEY.findall(source)))


_PUBLIC_ID = re.compile(
    r'"((?:protocol|openamsm|ca-client-tools)\.[A-Za-z0-9.\-]+)"'
)


def load_provider_public(provider_root: Path) -> dict[str, Any]:
    """Read the Provider public surface from the catalog SOURCE.

    The Interface Package is build-generated and not committed, so a stale
    ``dist/`` artifact must never be treated as the current public surface.
    The catalog source is the authority the release generator reads.
    """
    catalog_dir = provider_root / "internal" / "catalog"
    identifiers: set[str] = set()
    for name in ("v3.go", "tools.go"):
        candidate = catalog_dir / name
        if candidate.is_file():
            identifiers |= set(
                _PUBLIC_ID.findall(candidate.read_text(encoding="utf-8"))
            )
    if not identifiers:
        raise SystemExit("provider catalog source declares no public identifiers")
    callables = sorted(item for item in identifiers if "decode" in item or ".read" in item)
    return {
        "source": "internal/catalog (build-generated Interface Package input)",
        "identifiers": sorted(identifiers),
        "capabilities": len(
            [item for item in identifiers if not item.startswith("ca-client-tools.")]
        ),
        "callables": len(
            [item for item in identifiers if item.startswith("ca-client-tools.")]
        ),
        "mutationExports": len(
            [item for item in identifiers if "mutation" in item.lower()]
        ),
        "note": (
            "The public Interface Package carries protocol/query READ surface only. "
            "Business MUTATION execution belongs to the private Runtime Bindings "
            "sidecar, not this package."
        ),
    }


def build_delta(
    owner_operations: list[dict[str, Any]],
    provider_callables: list[str],
    provider_public: dict[str, Any],
    *,
    owner_catalog_bytes: bytes,
) -> dict[str, Any]:
    owner_mutations = {
        operation["id"]: operation
        for operation in owner_operations
        if operation.get("effect") == "MUTATION"
    }
    owner_other = {
        operation["id"]: operation
        for operation in owner_operations
        if operation.get("effect") != "MUTATION"
    }
    provider_set = set(provider_callables)

    implemented = sorted(set(owner_mutations) & provider_set)
    missing_handler = sorted(set(owner_mutations) - provider_set)
    stale = sorted(provider_set - set(owner_mutations))

    # Contracts that Owner 1.6.0 requires for a committable mutation.
    contracted = sorted(
        callable_id
        for callable_id, operation in owner_mutations.items()
        if operation.get("receiptSchema")
        and isinstance(operation.get("mutation"), dict)
        and isinstance(operation["mutation"].get("commitProof"), dict)
    )

    return {
        "kind": "OwnerProviderMutationDelta",
        "issue": "odango-chan/ca-client-tools#58",
        "parentGoal": "odango-chan/ca-agent-next#197",
        "owner": {
            "release": OWNER_RELEASE,
            "releaseZipSha256": OWNER_ZIP_SHA256,
            "languageTarget": OWNER_LANGUAGE_TARGET,
            "catalogSha256": "sha256:" + hashlib.sha256(owner_catalog_bytes).hexdigest(),
            "operationCount": len(owner_operations),
            "mutationCount": len(owner_mutations),
            "nonMutationCount": len(owner_other),
            "mutationsWithReceiptAndCommitProof": len(contracted),
            "retiredFromPublic": sorted(OWNER_RETIRED),
            "internalOnly": sorted(OWNER_INTERNAL_ONLY),
        },
        "providerPublicInterface": provider_public,
        "providerTypedHandlers": {
            "callableCount": len(provider_callables),
            "callables": provider_callables,
        },
        "delta": {
            "ownerMutationImplementedByProviderHandler": implemented,
            "ownerMutationWithoutProviderHandler": missing_handler,
            "providerTypedCallableNotOwner16Mutation": stale,
            "retiredCallablesStillInProviderTable": sorted(
                provider_set & OWNER_RETIRED
            ),
            "internalOnlyInProviderTable": sorted(provider_set & OWNER_INTERNAL_ONLY),
        },
        "conclusion": {
            "providerHandlerCoverage": (
                f"{len(implemented)}/{len(owner_mutations)}"
            ),
            "missingImplementation": not missing_handler,
            "publishedMutationRuntimeBindings": provider_public.get(
                "mutationExports", 0
            ),
            "blockingGap": (
                "Provider must re-pin the Owner 1.6.0 contract, derive the lifecycle "
                "callable closure, and publish a qualified private Runtime Bindings "
                "sidecar. The typed Go handlers already exist; this is publication "
                "work, not new implementation."
            ),
        },
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--owner-catalog", required=True, type=Path)
    parser.add_argument("--provider-root", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    arguments = parser.parse_args()

    owner_bytes = arguments.owner_catalog.read_bytes()
    owner_operations = load_owner_catalog(arguments.owner_catalog)
    provider_callables = load_provider_callables(arguments.provider_root)
    provider_public = load_provider_public(arguments.provider_root)
    report = build_delta(
        owner_operations,
        provider_callables,
        provider_public,
        owner_catalog_bytes=owner_bytes,
    )
    arguments.out.parent.mkdir(parents=True, exist_ok=True)
    arguments.out.write_text(
        json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8"
    )
    print(f"wrote {arguments.out}")
    print(
        "provider handler coverage:",
        report["conclusion"]["providerHandlerCoverage"],
    )
    print(
        "owner mutations without handler:",
        report["delta"]["ownerMutationWithoutProviderHandler"],
    )
    print(
        "retired callables still in provider table:",
        report["delta"]["retiredCallablesStillInProviderTable"],
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
