# Provider evidence READ re-verification — PASS (catalog scope fix)

**Result: PASS.** The Provider evidence read `MAS.RECEIPT_QUERY` is now reachable
over the real Provider v2 protocol on the wire, and returns the canonical
durable Owner receipt unchanged.

Supersedes `../receipt-query-fixed/` (which recorded the earlier FAIL: the
providerapp dispatcher forwarded the scope but the protocol catalog declaration
still rejected `ue_identity`/`psi` before I/O). Both historical failures are kept
as evidence that the fix was driven by real runs, not by relabelling.

## Pins

| item | value |
| --- | --- |
| Provider source | PR #59 head `5752f51` (`fix(evidence): declare the Owner receipt scope on the wire evidence catalog`) on top of `919ceac` / `2f64df7c` / `5ed30fe` |
| Provider binary | `/tmp/provider-live/ca-client-tools-catalogfix`, sha256 `2179833e1270dba4cc447fcf58a2ff405f4871f2ff24430d2254ccc704c7972f` |
| Provider build digest (initialize) | `sha256:2179833e…c7972f`; catalog digest `sha256:470d3058…a5967`; `providerVersion=1.1.0-dev` (source build, not the packaged v3.0.0 release) |
| Owner | real OpenAMSM 2.8.0, upstream `c27e1761`, patches `0001`, `0006`–`0024` (no `0025`), `owner.buildIdentity=sha256:5837a9a0…e35b` (matches the pinned owner-mas-1.6.0 contract) |
| Owner receipt store | `OPENAMSM_MAS_RECEIPT_DIR=/tmp/provider-live/receipts-live` (canonical run receipts), `OPENAMSM_BUILD_IDENTITY=sha256:5837a9a0…`; process env captured as root (`owner-process-environment.txt`) |
| Canonical occurrence | `occ-provider-live-upn-modify-qos-delta-final-01`, deployment `urn:connectionagent:deployment:ac-lab`, owner instance `urn:openamsm:owner-instance:smf-local-wsl`, `ue_identity=imsi-999700000000001`, `psi=6` |

## What was fixed

1. `internal/openamsm/smf/mas/receipt.go`: `ReceiptScope` carries `SUPI`/`PSI`;
   `ReceiptQuery`/`Reconcile` forward `ue_identity` + integer `psi` (the Owner
   `handle_receipt`/`handle_reconcile` require them; without them the Owner
   answers 400/404).
2. `internal/providerapp/runtime.go`: the evidence dispatcher accepts the
   schema-required scope fields, normalises PSI (1..15, number or canonical
   string), fails closed before I/O on malformed values.
3. `internal/catalog/typed_mas.go`: the wire catalog declaration of
   `openamsm.smf.mas.receipt.query` / `.reconcile` now declares `ue_identity`
   and `psi` (with 1..15 range) — previously `provider/server.go`
   `validateArguments` rejected them before the dispatcher ran, which kept the
   read unreachable over the protocol. Pinned by
   `internal/catalog/evidence_bindings_test.go`.

## Live verification method

1. Identity-matched Owner started with the canonical receipt store and pinned
   build identity; process environment verified from `/proc/<smf-pid>/environ`.
2. Independent direct Owner h2c read of the same receipt (no Provider):
   `owner-direct-receipt.json` → HTTP 200, `receiptId=sha256:26862f82…`,
   `phase=TERMINAL`, `state=COMMITTED`, `commit.commitState=COMMITTED`.
3. Fixed Provider `provider serve` started with
   `CA_OPENAMSM_MAS_INVOKE_ORIGIN=http://10.30.20.4:7777` and the lab orch token;
   real protocol frames sent: `initialize`, `catalog` for
   `openamsm.smf.mas.receipt.query`, then `invoke` with the five Owner scope
   arguments. Frames and responses are in `frames.json`.
4. `result.json` derives the verdict from those captured frames only (no I/O in
   the derivation step).

## Result

| check | result |
| --- | --- |
| provider initialize | PASS |
| catalog declares `ue_identity` + `psi` | PASS |
| wire invoke with full Owner scope (`ok=true`) | PASS |
| Owner HTTP status 200 | PASS |
| Owner receipt returned | PASS |
| `phase=TERMINAL`, `state=COMMITTED`, `commit.commitState=COMMITTED` | PASS |
| receipt identity (`sha256:26862f82…`, pinned build identity, original invocation) | PASS |
| Owner-scope fields in receipt (`supi=imsi-999700000000001`, `psi=6`) | PASS |

Returned receipt: `receiptId=sha256:26862f82ee7a9ad147832f485cb408a9a2660de3c4724cb788bcad8d8f83720d`,
`state=COMMITTED`, `commit.originalInvocationId=occ-provider-live-upn-modify-qos-delta-final-01`,
`owner.buildIdentity=sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b`.

## Boundaries

- This proves the **evidence-read path only**; it does not change any
  mutation/release receipt or commit-proof evidence, and it does not publish the
  Provider v1 sidecar or the packaged `v3.0.0` binary.
- `providerVersion` is the source build stamp (`1.1.0-dev`); the packaged
  release remains a separate publication step.
- Host-driven Create, Host reconcile wiring and the SR-013 CEL/When runtime
  remain outside this verification.
- Lab stopped afterwards, SMF config restored, no leftover processes/aliases.

## Files

| file | content |
| --- | --- |
| `frames.json` | real Provider protocol frames: initialize, catalog, invoke + responses |
| `result.json` | verdict and checks derived from `frames.json` |
| `owner-direct-receipt.json` | independent Owner h2c durable-receipt read (diagnostic) |
| `owner-process-environment.txt` | SMF `/proc/<pid>/environ` receipt-dir/identity proof |
| `smf-config-used.yaml`, `stack-start.log`, `stack-stop.log`, `smf-receipt-lines.txt` | Owner config and run logs |
| `provider-sha256.txt`, `source-head.txt`, `owner-build-identity.txt` | pins |
| `SHA256SUMS` | digests of all files in this directory |
