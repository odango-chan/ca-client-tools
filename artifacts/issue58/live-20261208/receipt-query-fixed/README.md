# Re-verification of the Provider evidence READ on PR #59 head `919ceac` (fixed build)

**Result: FAIL — the live evidence read is *still* not reachable over the Provider
protocol; this is NOT upgraded to PASS.** The Owner side is proven good; the
blocking layer is the Provider's **protocol catalog argument declaration** for the
evidence binding.

## Pins

| item | value |
|---|---|
| PR #59 source head | `919ceac73de34484accffdf46f85145a3f30f7ff` (`fix(evidence): forward the Owner receipt scope (ue_identity/psi) on receipt and reconcile reads`) |
| fixed Provider build | `/tmp/provider-live/ca-client-tools-fixed`, sha256 `dd92763665f22650713aef7323d3b7e95eb6b20e88210eb658de4a59c5f8b9ac` |
| changed source files | hashes in `provider-source-file-sha256.txt` (`internal/openamsm/smf/mas/receipt.go`, `internal/providerapp/runtime.go`, `internal/catalog/typed_mas.go`) |
| Owner | identity-matched real OpenAMSM, patches `0001`,`0006`–`0024` (no 0025), `OPENAMSM_MAS_RECEIPT_DIR=/tmp/provider-live/receipts-live`, `OPENAMSM_BUILD_IDENTITY=sha256:5837a9a0…fe35b` (see `owner-process-environment.txt`) |
| canonical occurrence | `occ-provider-live-upn-modify-qos-delta-final-01`, deployment `urn:connectionagent:deployment:ac-lab`, owner instance `urn:openamsm:owner-instance:smf-local-wsl`, `ue_identity=imsi-999700000000001`, `psi=6` |

## What was done

1. Rebuilt PR #59 head `919ceac` in WSL (`GOWORK=off go build -o
   /tmp/provider-live/ca-client-tools-fixed ./cmd/ca-client-tools`), recorded
   sha256/buildinfo.
2. Started the identity-matched Owner lab with the canonical durable receipts
   (`/tmp/provider-live/receipts-live`), verified the SMF process environment.
3. Ran the fixed Provider (`provider serve`), `initialize` + `catalog` for
   `openamsm.smf.mas.receipt.query`, then invoked the evidence READ twice:
   * **scope-bearing** invocation (`originalInvocationId`, `deploymentId`,
     `ownerInstanceId`, `ue_identity`, `psi: 6`);
   * **legacy occurrence-only** invocation (the old call shape).
4. Independently read the same receipt from the Owner over h2c
   (`/nsmf-mas-orchestration/v1/receipt`) with the same scope.

## Result

| check | result | detail |
|---|---|---|
| fixed build / source head | PASS | sha256 `dd927636…` from `919ceac73…` |
| Provider catalog declares evidence-read scope arguments | **FAIL** | catalog binding for `openamsm.smf.mas.receipt.query` still declares only `originalInvocationId`, `deploymentId`, `ownerInstanceId` (`provider-catalog.json`) |
| wire invoke with `ue_identity`+`psi` | **FAIL** | Provider protocol returns `BACKEND_ARGUMENTS_INVALID` **before any Owner I/O** (`receipt-query-response.json`) |
| wire invoke without scope (legacy) | **FAIL** | same `BACKEND_ARGUMENTS_INVALID` (the dispatcher now requires the scope fields, but the protocol layer strips/rejects them first) |
| Owner direct durable-receipt read (h2c) | **PASS** | `receiptId=sha256:26862f82ee7a9ad147832f485cb408a9a2660de3c4724cb788bcad8d8f83720d`, `phase=TERMINAL`, `state=COMMITTED`, `commit.commitState=COMMITTED`, `owner.buildIdentity=sha256:5837a9a0…` (`owner-receipt-direct.json`) |
| Owner log shows a Provider receipt request | **FAIL (absent)** | the Provider rejection happens before I/O; no receipt request from the Provider appears in `smf-window.txt` |

### Exact frame

`provider-frames.json` request `prov-receipt-fixed-003`:

```json
{"backendOperationId":"openamsm.smf.mas.receipt.query",
 "arguments":{"originalInvocationId":"occ-provider-live-upn-modify-qos-delta-final-01",
   "deploymentId":"urn:connectionagent:deployment:ac-lab",
   "ownerInstanceId":"urn:openamsm:owner-instance:smf-local-wsl",
   "ue_identity":"imsi-999700000000001","psi":6}}
```

Response:

```json
{"ok":false,"error":{"code":"BACKEND_ARGUMENTS_INVALID",
 "message":"Backend operation arguments are invalid."}}
```

## Root cause (measured)

The head `919ceac` change is in the **providerapp runtime dispatcher**
(`internal/providerapp/runtime.go invokeMASEvidence`), which now *requires*
`ue_identity` and `psi` and forwards them to the Owner (`internal/openamsm/smf/mas/receipt.go`
does send them). But the **Provider protocol layer validates the invoke
arguments against the catalog binding before the runtime is called**
(`internal/provider/server.go handleInvoke` → `validateArguments`), and the
catalog evidence binding is still built by
`internal/catalog/typed_mas.go masEvidenceBindings()` with only the three
occurrence fields. So:

* scope-bearing wire invoke → rejected as an unknown argument;
* legacy wire invoke → rejected because the dispatcher requires the scope fields.

The new unit tests call `runtime.Invoke(...)` **directly**, bypassing the
protocol `validateArguments` layer, which is why `go test ./...` is green while
the wire path still fails. The previous failure mode (Owner HTTP 400 →
`REMOTE_TRANSPORT_ERROR`) has at least become a **fail-closed pre-I/O**
`BACKEND_ARGUMENTS_INVALID`; nothing reaches the Owner.

## Minimal fix (not applied here; outside this verification task)

In `internal/catalog/typed_mas.go masEvidenceBindings()`, add the scope fields
to the evidence-read argument declarations (both receipt and reconcile, since
the Owner `handle_receipt`/`handle_reconcile` require them):

```go
common := []Argument{
    {Name: "originalInvocationId", Type: "string", Required: true},
    {Name: "deploymentId", Type: "string", Required: true},
    {Name: "ownerInstanceId", Type: "string", Required: true},
    {Name: "ue_identity", Type: "string", Required: true},
    {Name: "psi", Type: "integer", Required: true, Minimum: intPointer(1), Maximum: intPointer(15)},
}
```

…and add a **wire-level** protocol test (drive `provider serve`/`handleInvoke`,
not `runtime.Invoke` directly) so the catalog declaration and the dispatcher
contract cannot drift again. With that change the same frame in
`provider-frames.json` should reach the Owner and return receipt
`sha256:26862f82…` with `state=COMMITTED` (the Owner already serves exactly that
receipt, proven above).

## Evidence inventory

| file | content |
|---|---|
| `provider-fixed-sha256.txt`, `provider-fixed-buildinfo.txt`, `provider-source-head.txt`, `provider-source-file-sha256.txt` | build identity and pins |
| `provider-initialize.json`, `provider-catalog.json`, `provider-frames.json` | real protocol frames (token never appears in a frame) |
| `receipt-query-request.json`, `receipt-query-response.json`, `receipt-query-legacy-response.json` | scope-bearing and legacy invoke requests/responses |
| `receipt-query-fixed-result.json` | machine-readable FAIL with failed checks and exact errors |
| `owner-receipt-direct.json`, `owner-receipt-direct-summary.json` | independent h2c Owner receipt read (PASS, canonical receipt) |
| `owner-process-environment.txt`, `smf-config-used.yaml`, `smf-baseline.yaml`, `environment.txt` | identity-matched lab proof |
| `smf-window.txt`, `smf-receipt-lines.txt` | Owner-side log window for the run (shows no Provider receipt request) |
| `run.log`, `leftover-processes.txt`, `SHA256SUMS` | harness log, cleanup proof, digests |

Reproduce: `../run-receipt-query-fixed.sh` with `PROVIDER_HEAD=919ceac73…`.
The lab was stopped, the configuration restored, and the processes cleaned up.
