#!/usr/bin/env python3
"""Minimal Provider initialize probe: try environment combinations and report
the initialize result/fault for each, without any Owner mutation."""
import json
import os
import subprocess
import sys

BIN = sys.argv[1] if len(sys.argv) > 1 else "/tmp/provider-live/ca-client-tools"
PROTO = "ca-client-tools.provider/v2"

BASE = {
    "PATH": os.environ["PATH"],
    "HOME": os.environ.get("HOME", "/tmp"),
}

COMBOS = {
    "mas-only": {
        "CA_OPENAMSM_MAS_INVOKE_ORIGIN": "http://10.30.20.4:7777",
        "CA_OPENAMSM_ORCH_TOKEN": "change-me",
    },
    "mas+smf": {
        "CA_OPENAMSM_MAS_INVOKE_ORIGIN": "http://10.30.20.4:7777",
        "CA_OPENAMSM_ORCH_TOKEN": "change-me",
        "CA_OPENAMSM_SMF_SBI_ORIGIN": "http://10.30.20.4:7777",
        "CA_OPENAMSM_QUERY_TOKEN": "change-me",
    },
    "mas+smf+metrics": {
        "CA_OPENAMSM_MAS_INVOKE_ORIGIN": "http://10.30.20.4:7777",
        "CA_OPENAMSM_ORCH_TOKEN": "change-me",
        "CA_OPENAMSM_SMF_SBI_ORIGIN": "http://10.30.20.4:7777",
        "CA_OPENAMSM_QUERY_TOKEN": "change-me",
        "CA_OPENAMSM_SMF_METRICS_ORIGIN": "http://10.30.20.4:9090",
    },
}

frame = {
    "protocolVersion": PROTO,
    "type": "request",
    "requestId": "probe-1",
    "method": "initialize",
    "params": {
        "hostInstanceId": "host-probe",
        "providerInstanceId": "provider-probe",
        "limits": {"maxFrameBytes": 8388608, "maxInFlight": 8, "maxCallDurationMs": 60000},
    },
}

for name, extra in COMBOS.items():
    env = dict(BASE)
    env.update(extra)
    proc = subprocess.run(
        [BIN, "provider", "serve"],
        input=json.dumps(frame).encode() + b"\n",
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        env=env,
        timeout=20,
    )
    out = proc.stdout.decode().strip().splitlines()
    response = json.loads(out[-1]) if out else {}
    print(f"== {name}: exit={proc.returncode}")
    print(json.dumps(response, indent=2)[:1200])
    if proc.stderr:
        print("stderr:", proc.stderr.decode()[:800])
