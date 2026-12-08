#!/usr/bin/env python3
"""Lab-local MAS orchestration overlay for the rendered OpenAMSM smf.yaml.

The env-openamsm `local` profile renders the standard N11 local-plan SMF but no
`mas.orchestration` block. This acceptance needs the private orchestration
endpoint (POST /nsmf-mas-orchestration/v1/invoke) enabled with the lab token
while keeping `plan_provider: local`, so one real PDU session can be created
with the standard N11 path and then mutated through the Provider's typed MAS
binding.

This edits only the rendered, git-ignored runtime config under
`.runtime/config/openamsm/local/`; it never edits upstream source and never
touches `env-openamsm/upstream/openamsm`.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

BLOCK = """    orchestration:
      enabled: true
      allow_tokens:
        - {token}
"""


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: patch-smf-orchestration.py <smf.yaml> <orch-token>", file=sys.stderr)
        return 2
    path = Path(sys.argv[1])
    token = sys.argv[2]
    lines = path.read_text(encoding="utf-8").splitlines(keepends=True)

    out: list[str] = []
    in_mas = False
    inserted = False
    replaced = False
    i = 0
    while i < len(lines):
        line = lines[i]
        if re.match(r"^  mas:\s*$", line):
            in_mas = True
            out.append(line)
            i += 1
            continue
        if in_mas and re.match(r"^\S", line):
            in_mas = False
        if in_mas and re.match(r"^    orchestration:\s*$", line):
            # Replace the existing block (idempotent re-run).
            out.append(BLOCK.format(token=token))
            i += 1
            while i < len(lines) and (lines[i].startswith("      ") or lines[i].strip() == ""):
                i += 1
            replaced = True
            continue
        out.append(line)
        if in_mas and re.match(r"^    plan_provider:", line) and not inserted:
            out.append(BLOCK.format(token=token))
            inserted = True
        i += 1

    if not inserted and not replaced:
        print("smf.yaml: no `  mas:` block or no `plan_provider` anchor found", file=sys.stderr)
        return 1
    path.write_text("".join(out), encoding="utf-8")
    print(f"smf.yaml: orchestration overlay written ({'replaced' if replaced else 'inserted'})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
