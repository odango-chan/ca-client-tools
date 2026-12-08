#!/usr/bin/env python3
"""Print an ANSI-stripped, consecutive-duplicate-collapsed window of an
env-openamsm NF log file.

Usage: log-window.py <logfile> [--grep TEXT] [--tail N] [--from TIME]
Example: log-window.py /tmp/env-main/.runtime/state/log/smf.log --grep 12:09
"""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

ANSI = re.compile(r"\x1b\[[0-9;]*[A-Za-z]")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("logfile")
    parser.add_argument("--grep", default="")
    parser.add_argument("--tail", type=int, default=0)
    parser.add_argument("--from", dest="from_prefix", default="")
    args = parser.parse_args()

    path = Path(args.logfile)
    lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
    stripped = [ANSI.sub("", line) for line in lines]
    if args.from_prefix:
        indexes = [i for i, line in enumerate(stripped) if args.from_prefix in line]
        if indexes:
            stripped = stripped[indexes[0]:]
    if args.grep:
        stripped = [line for line in stripped if args.grep in line]
    if args.tail:
        stripped = stripped[-args.tail:]
    previous = None
    for line in stripped:
        if line == previous:
            continue
        print(line)
        previous = line
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
