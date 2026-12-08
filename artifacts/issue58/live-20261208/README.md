# Live Provider -> Owner acceptance, 2026-12-08

**Scope**: CA Provider v3.0.0 (PR
[#59](https://github.com/odango-chan/ca-client-tools/pull/59) build,
`feat/issue-58-owner-delta-inventory-20261207` @ `5ed30fe`) against the official
Owner MAS 1.6.0 publication served by a **real OpenAMSM SMF/UPF** over the wire,
one real PDU session, one real private typed MUTATION through the Provider's own
mutation binding, one real Owner Receipt + Commit Proof, and one real
release-side mutation.

No mocks in the Owner path. The Mock AMF is only the AMF-side SBI *test peer*
that terminates the N1/N2 legs of the establishment (as in the M1 harness); it
never answers for the SMF, never produces a receipt and never mutates Owner
state. The Provider never calls the Owner directly from the Host side: all
Owner calls in this evidence were made by the Provider process itself over its
typed runtime binding (`CA_OPENAMSM_MAS_INVOKE_ORIGIN` /
`CA_OPENAMSM_ORCH_TOKEN`), except the explicitly labelled independent reads
(`/pdu-info`, UPF metrics, direct durable-receipt read) used to prove the
result from outside both components.

## Verdict

| step | verdict | evidence |
|---|---|---|
| real PDU session created (Scheme C, real SMF/UPF, PFCP established) | **PASS** | `session-at-barrier.json`, `pdu-info-at-barrier.json` |
| Provider process against the real Owner | **PASS** | `provider-initialize.json` (catalogVersion 3) |
| Provider -> Owner live READ | **PASS** | `owner-read-response.json` (Owner UPN context `AVAILABLE`, live `n4Seid`) |
| one typed MUTATION `UPN.MODIFY_QOS_DELTA` through the Provider binding | **PASS** | `mutation-response.json`, `owner-invoke-request.json`, `owner-invoke-response.json` |
| strict Owner Receipt + Commit Proof (schema + exact-binding validation) | **PASS** | `receipt-validation.json`: `phase=TERMINAL`, `state=COMMITTED`, `commit.commitState=COMMITTED` |
| Owner build identity matches the published owner-mas-1.6.0 contract | **PASS** | `owner.buildIdentity=sha256:5837a9a0…` in `receipt-validation.json` |
| independent SMF state `/pdu-info` shows modified GBR/MBR | **PASS** | `pdu-info-pre.json` vs `pdu-info-post.json` |
| independent PFCP 52/53 `Update QER` with the requested bitrates | **PASS** | `pfcp-update-qer-summary.txt`, `mutation-pfcp.pcap` |
| UPF session count | **PASS** | `upf-metrics-post.txt` = 1 |
| release-side mutation `UPN.DELETE_UP_SESSION` through the Provider binding | **PASS** | `release-response.json`, `release-validation.json` (COMMITTED, PFCP_DELETE) |
| independent PFCP 54/55 Session Deletion, UPF count 0 | **PASS** | `release-pfcp-messages.tsv`, `upf-metrics-after-release.txt` |
| Provider `MAS.RECEIPT_QUERY` evidence READ against this Owner | **FAIL (reported)** | `receipt-query-error.json`: Owner 1.6.0 requires `ue_identity`+`psi`; Provider binding sends only the exact occurrence -> Owner 400 -> `REMOTE_TRANSPORT_ERROR` |
| Provider `MAS.RECEIPT_QUERY` evidence READ re-verified on PR #59 head `919ceac` (fixed build `dd927636...`) | **FAIL (still blocked; not a PASS)** | `receipt-query-fixed/`: Owner direct read PASS with `receiptId=sha256:26862f82...`, but the Provider wire invoke is rejected `BACKEND_ARGUMENTS_INVALID` before I/O because the **protocol catalog binding** still declares only the occurrence args; see `receipt-query-fixed/README.md` for root cause and minimal fix |

Machine-readable digest of the same table: `result-summary.json`,
`RESULT-TABLE.md`.

### Round-5 re-verification of the evidence READ (PR #59 head `919ceac`)

The old recorded FAIL was the Provider forwarding no `ue_identity`/`psi` to the
Owner (Owner HTTP 400 -> `REMOTE_TRANSPORT_ERROR`). PR #59 head `919ceac`
changes the providerapp dispatcher and the Owner request body, but the
**Provider protocol catalog** for the evidence binding still declares only
`originalInvocationId`/`deploymentId`/`ownerInstanceId`; `validateArguments`
therefore rejects both the scope-bearing and the legacy wire frames with
`BACKEND_ARGUMENTS_INVALID` **before any Owner I/O**. The Owner itself still
serves the canonical receipt correctly when read directly over h2c
(`sha256:26862f82...`, `TERMINAL`/`COMMITTED`, pinned build identity).

Evidence and the exact frame: `receipt-query-fixed/` (README, frames, result,
Owner direct read, SMF log window). This row stays **FAIL**; the path is not
live-verified. The minimal fix (declare `ue_identity` + integer `psi` in
`internal/catalog/typed_mas.go masEvidenceBindings()` and add a wire-level
protocol test) is recorded there and was not applied by this verification.

### The mutation

| field | value |
|---|---|
| runtime binding | `upn-modify-qos-delta` |
| Owner callable | `UPN.MODIFY_QOS_DELTA` (mas `UPN`, op `MODIFY_UP_SESSION`, stepId `c-apply`) |
| scope | `imsi-999700000000001` / PSI 6, `sessionRef=provider-live-session-20261208`, `smContextRef=1` |
| requested delta (Owner contract unit: string **bit/s**) | QFI `1`, 5QI `9`, GFBR UL/DL `200000`/`400000`, MFBR UL/DL `500000`/`1000000` |
| original invocation | `occ-provider-live-upn-modify-qos-delta-final-01` |
| Owner receipt | `receiptId=sha256:26862f82…`, `phase=TERMINAL`, `state=COMMITTED` |
| Owner commit proof | `commit.commitState=COMMITTED`, `commit.originalInvocationId=occ-provider-live-upn-modify-qos-delta-final-01` |
| Owner build identity | `sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b` |
| transaction | `correlationId` SHA-256 (mutation `3b7f6db7…`, release `055d205a…`), `n4Seid` decimal, `commitBasis=PFCP_TRANSACTION` |
| Owner outputs | `qos_delta_state=APPLIED`, `n1n2_dispatched=1`, `qfi=1`, `five_qi=9`, GFBR/MFBR echo, `n4_seid` |

The same receipt object is present in three independent places, byte-identical
in the bound fields:

1. inside the Provider's mutation observation (`mutation-response.json`,
   `observation.receipt`);
2. inside the Owner's HTTP MAS invoke response captured in the SMF debug window
   (`owner-invoke-response.json`);
3. in the Owner's durable receipt store (`owner-receipts/*.json`) read back
   directly from the Owner (`owner-receipt-direct.json`).

The receipt is rendered by the Owner (`env-openamsm` patch
`0023-mas-durable-receipt.patch`), not by the Provider: the Provider only
forwards the Owner receipt verbatim.

### Independent state proof

`/pdu-info` before the mutation:

```json
"qos_flows":[{"qfi":1,"5qi":9}]
```

`/pdu-info` after the mutation (same session, still `pdu_state=active`):

```json
"qos_flows":[{"qfi":1,"5qi":9,"gbr_ul":200000,"gbr_dl":400000,
              "mbr_ul":500000,"mbr_dl":1000000}]
```

PFCP captured on `lo` (`mutation-pfcp.pcap`, decoded by tshark 4.6.4):

```text
Message Type: PFCP Session Modification Request (52)
    Update QER : QER ID: 1
        MBR  UL MBR: 500   DL MBR: 1000
        GBR  UL GBR: 200   DL GBR: 400
Message Type: PFCP Session Modification Response (53)
```

The values in the PFCP `Update QER` and in `/pdu-info` are the requested
200/400 kbps GFBR and 500/1000 kbps MFBR.

### Release side (step 5 of the task)

`openamsm.smf.mas.upn.delete_up_session` (`UPN.DELETE_UP_SESSION`, stepId `r2`)
was also invoked through the Provider binding on the same session:

* Owner observation `WIRE_OK`, output `released=1`;
* Owner receipt `sha256:9789163597217efd…`, `phase=TERMINAL`,
  `state=COMMITTED`, `commit.commitState=COMMITTED`,
  `commitBasis=PFCP_DELETE`, same `owner.buildIdentity`;
* PFCP `Session Deletion Request (54)` / `Response (55)` captured
  (`release-pfcp-messages.tsv`);
* UPF active sessions `1 -> 0` (`upf-metrics-post.txt` vs
  `upf-metrics-after-release.txt`).

The SMF still lists the PDU session as `active` after the UPN delete because
`UPN.DELETE_UP_SESSION` releases the user plane (N4) only; the SM context is
removed by a later `SC.RELEASE_SM_CONTEXT_C` step, which was not exercised.
That is recorded as-is in `pdu-info-after-release.json`.

## Topology (WSL2, `env-openamsm` local profile)

```text
 Mock AMF peer (test)            real lab stack (all 11 NFs)             Provider (PR #59 build)
 127.0.0.1:18092                  NRF/AUSF/UDM/UDR/PCF/NSSF/BSF/AMF/SCP   ca-client-tools provider serve
      |  Nmsf Create (SCP)               SMF 10.30.20.4:7777                     |  NDJSON frames (stdin/stdout)
      v                                  UPF 10.30.20.7                         v
   SCP 10.30.20.200:7777  --relay-->  NW-Agent Scheme C facade 127.0.0.1:18091
      |                                  |  s1..s13 Orchestration invoke
      +----------------------------------+-----------------------------> SMF MAS orchestration
                                                                          /nsmf-mas-orchestration/v1/invoke
```

* Session establishment is the Scheme C path of the M1 harness: Mock AMF ->
  SCP -> NW-Agent facade -> real SMF/UPF; real PFCP session establishment,
  real N1/N2, `/pdu-info` `active`.
* The Provider is started once, initialized once, and its own typed binding
  performs the QoS-delta mutation and the release mutation. The NW-Agent is used
  by the Owner to relay the N1/N2 modify command to the Mock AMF; it never
  performs the Provider's mutation.

## Pins and identities

### Provider (PR #59 build)

| item | value |
|---|---|
| repo / worktree | `ca-client-tools` worktree `_wt-provider59` |
| branch | `feat/issue-58-owner-delta-inventory-20261207` |
| commit | `5ed30febfe71fa7d99d2c90de0de35e91a6062d5` (PR #59 head, Draft) |
| build | `cd /mnt/c/.../_wt-provider59 && GOWORK=off go build -o ca-client-tools ./cmd/ca-client-tools` (WSL2, go1.26.8 linux/amd64, CGO_ENABLED=1) |
| binary sha256 | `a3409607a081340936fba3c86636deb812be6dbdf0a78392ca33050202efbc46` (15,911,296 bytes) |
| reported by `initialize` | `providerId=ca-client-tools.sbi`, `providerVersion=1.1.0-dev`, `catalogVersion=3`, `backendBindingCatalogDigest=sha256:fc61d50706e76d36929cd340bd9e0099ccee3d68fa1fc9d598aa99f76f9432b9` |

`providerVersion` is a release stamp (`-X ...ProviderVersion=3.0.0`, see
`cmd/ca-client-tools-release generate --provider-version`), not source content;
a plain `go build` of the same PR head reports the development default
`1.1.0-dev`. The runtime binding closure under test is the PR #59 closure
(22 v1 bindings: 21 MUTATION + `MAS.RECEIPT_QUERY`; sidecar
`artifacts/issue58/sidecar160/runtime-bindings.yaml`).

Exact Provider invocation used (token redacted):

```bash
CA_OPENAMSM_MAS_INVOKE_ORIGIN=http://10.30.20.4:7777 \
CA_OPENAMSM_ORCH_TOKEN=<lab-orch-token> \
CA_OPENAMSM_SMF_SBI_ORIGIN=http://10.30.20.4:7777 \
CA_OPENAMSM_QUERY_TOKEN=<lab-query-token> \
CA_OPENAMSM_SMF_METRICS_ORIGIN=http://10.30.20.4:9090 \
/tmp/provider-live/ca-client-tools provider serve
```

### Owner (official MAS 1.6.0, real OpenAMSM 2.8.0 lab)

| item | value |
|---|---|
| upstream | OpenAMSM 2.8.0, commit `c27e1761ae09957a474cc2b0208d227cde64aabf` |
| normalized source tree | `sha256:7dfe5a3db4d4bc920bfaa7b844b80336698f90f6c7086b060b93afa4c8556c8d` |
| patch set | `0001`, `0006`–`0024` (20 patches; **without** `0025-nw-agent-release-pti.patch`, so the receipt build identity matches the published contract) |
| build patch identity / `owner.buildIdentity` | `sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b` — **exactly** the `owner.buildIdentity` of `contracts/owner/openamsm-mas/1.6.0/deployment-binding.yaml` |
| contract publication | `urn:openamsm:mas:tool-contracts` 1.6.0, publication digest `sha256:630e8206…`, manifest digest `sha256:8fa47d2b…`, 23 operations |
| lab | `env-openamsm` local profile, addresses SMF `10.30.20.4`, UPF `10.30.20.7`, SCP `10.30.20.200` |
| binaries | `owner-binary-sha256.txt` |
| SMF receipt environment | `owner-process-environment.txt` proves the SMF process received `OPENAMSM_MAS_RECEIPT_DIR` and `OPENAMSM_BUILD_IDENTITY` (verified from `/proc/<smf-pid>/environ`) |

Owner lab start command (tokens redacted):

```bash
cd /tmp/env-main
ENV_OPENAMSM_QUERY_TOKEN=<lab-query-token> ./bin/env-openamsm configure --profile local
OPENAMSM_ORCH_TOKEN=<lab-orch-token> python3 <M1>/patch-smf-scheme-c.py .runtime/config/openamsm/local/smf.yaml
python3 <M1>/patch-smf-trace-debug.py .runtime/config/openamsm/local/smf.yaml <trace.jsonl>
sudo env OPENAMSM_MAS_RECEIPT_DIR=/tmp/provider-live/receipts-live \
          OPENAMSM_BUILD_IDENTITY=sha256:5837a9a0… \
          ./bin/env-openamsm start --profile local
```

### Test-side peer (not Owner authority)

| item | value |
|---|---|
| Mock AMF | `env-5gc-sim` `cmd/mock-amf`, module `v0.1.2-0.20261204050335-fb8aa523167d`, binary sha256 `7fda27b6…`, scenario `mock-amf-scheme-c-hold.yaml` |
| NW-Agent | `build/openamsm-source/tools/nw-agent/server.py` from the same patched staged source, python `h2` 4.4.1 venv |

## Reproduce

Prerequisites: WSL2 Ubuntu with the lab from `/tmp/env-main` built without patch
`0025` (see pins), `go` in WSL, `tshark`, `tcpdump`, `jq`,
`python3`+`jsonschema`, the pinned Mock AMF binary and the NW-Agent venv.

```bash
cd /mnt/c/.../_wt-provider59
GOWORK=off go build -o /tmp/provider-live/ca-client-tools ./cmd/ca-client-tools

cd artifacts/issue58/live-20261208
ORIGINAL_INVOCATION_ID=occ-provider-live-upn-modify-qos-delta-final-01 \
RELEASE_INVOCATION_ID=occ-provider-live-upn-delete-up-session-final-01 \
bash run-provider-live.sh
```

The driver is idempotent: it stops any stale runtime, re-renders the lab config
from the pins, recreates the session, runs the Provider read+mutations, captures
PFCP and Owner logs, validates the receipts strictly, writes the result table
and `SHA256SUMS`, then stops the lab and restores the pristine config. Exit code
is 0 when the driver completed; read `run-outcome.txt` /
`receipt-validation.json` for the receipt verdict. `--no-release` skips the
release side; `--keep-running` leaves the lab up for debugging.

A failed earlier qualification attempt is preserved under `attempts/` so the
raw path is visible; it is **not** the claimed run:

* `attempts/attempt-01-wrong-bitrate-units/` — the four bitrate inputs were sent
  as kbps instead of the Owner's `<bits/s>` contract; the Owner encoded GFBR 0
  in the N1 modification command, the Mock AMF rejected the N1/N2 leg, the
  Owner failed closed with a TERMINAL `UNKNOWN` receipt (correct fail-closed
  behavior; no rollback of the already-applied PFCP QER, by Owner design).
* `attempts/attempt-02-stale-mock-transaction/` — correct bit/s values, but the
  Mock AMF still held the rejected `tx-1-1` N1N2 transfer and answered
  `SESSION_CONFLICT`; a fresh lab session was required.

## Findings / gaps (recorded, not hidden)

1. **Provider `MAS.RECEIPT_QUERY` evidence READ is incompatible with this Owner
   build.** The Provider's `openamsm.smf.mas.receipt.query` binding POSTs
   `{originalInvocationId, deploymentId, ownerInstanceId}` to
   `/nsmf-mas-orchestration/v1/receipt`; the Owner 1.6.0 handler requires
   `ue_identity` and `psi` in addition and answers 400, which the Provider maps
   to `REMOTE_TRANSPORT_ERROR` (`receipt-query-error.json`). Receipt delivery
   through the mutation observation is unaffected and was validated; the
   independent durable receipt read used the full Owner scope. This is a
   Provider/Owner contract delta for issue #58 follow-up.
2. **`providerVersion`**: the PR #59 `ca-client-tools` binary built without the
   release ldflags reports `1.1.0-dev`; the release path stamps `3.0.0`
   (sidecar `providerVersion: 3.0.0`). The tested source/closure is the PR #59
   head, not a packaged release.
3. **`scope.sessionGeneration` is `"0"`** in both Owner receipts. It is present
   and schema-valid for the mutation (schema requires `minLength: 1`); note that
   the Owner's release receipt schema `if`-branch (TERMINAL/UNKNOWN DELETE)
   would require `^[1-9][0-9]*$`. Recorded for Owner follow-up; not fabricated.
4. **`/pdu-info` does not expose GBR/MBR before the modification** (only
   `qfi`/`5qi`); it exposes the modified `gbr_*`/`mbr_*` after the QoS-delta
   mutation (`pdu-info-pre.json` vs `pdu-info-post.json`). The bitrate proof is
   additionally independent on the N4 wire (PFCP 52/53).
5. **Not run / out of scope here**: the Host-driven path (real `ca-agent` Host
   adapter invoking this Provider binding and validating the receipt through its
   journal), publication/release packaging, and the full Scheme C release
   sequence (`SC.RELEASE_SM_CONTEXT_C` etc.).
6. The orchestration token is redacted as `<lab-orch-token>` everywhere in this
   evidence; no token value is stored in captured protocol frames (the Provider
   injects it from its trusted environment).
