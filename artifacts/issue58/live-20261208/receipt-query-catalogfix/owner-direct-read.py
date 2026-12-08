#!/usr/bin/env python3
"""Direct h2c Owner durable-receipt read for diagnostics (no Provider)."""
import json
import socket
import sys
import h2.config
import h2.connection
import h2.events

HOST, PORT = "10.30.20.4", 7777
TOKEN = "change-me"
BODY = json.dumps(
    {
        "originalInvocationId": "occ-provider-live-upn-modify-qos-delta-final-01",
        "deploymentId": "urn:connectionagent:deployment:ac-lab",
        "ownerInstanceId": "urn:openamsm:owner-instance:smf-local-wsl",
        "ue_identity": "imsi-999700000000001",
        "psi": 6,
    }
).encode()


def main() -> int:
    conn = h2.connection.H2Connection(config=h2.config.H2Configuration(client_side=True))
    sock = socket.create_connection((HOST, PORT), timeout=15)
    conn.initiate_connection()
    sock.sendall(conn.data_to_send())
    conn.send_headers(
        1,
        [
            (":method", "POST"),
            (":scheme", "http"),
            (":authority", f"{HOST}:{PORT}"),
            (":path", "/nsmf-mas-orchestration/v1/receipt"),
            ("content-type", "application/json"),
            ("content-length", str(len(BODY))),
            ("x-openamsm-orch-token", TOKEN),
        ],
    )
    conn.send_data(1, BODY, end_stream=True)
    sock.sendall(conn.data_to_send())
    status, data = None, b""
    for _ in range(400):
        try:
            chunk = sock.recv(65535)
        except socket.timeout:
            break
        if not chunk:
            break
        for event in conn.receive_data(chunk):
            if isinstance(event, h2.events.ResponseReceived):
                for key, value in event.headers:
                    if key == b":status":
                        status = value.decode()
            elif isinstance(event, h2.events.DataReceived):
                data += event.data
                conn.acknowledge_received_data(event.flow_controlled_length, event.stream_id)
        sock.sendall(conn.data_to_send())
        if status and data:
            break
    sock.close()
    print(json.dumps({"status": status, "body": data.decode(errors="replace")[:1500]}, indent=2))
    return 0 if status == "200" else 1


if __name__ == "__main__":
    sys.exit(main())
