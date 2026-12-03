# Provider 3.0.0 candidate evidence: family-level NAS 5GSM / N2 SM Transfer Codec (2026-12-03)

**Issue:** [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55)
([SR-026] Provider first-batch candidate)

**Status:** IMPLEMENTED CANDIDATE / local gates PASS / Provider 3.0.0
publication, Host/T2 consumption and real lifecycle E2E **NOT_RUN**.

**Central design:**
`odango-chan/ca-agent-next@c9b77420236a5f2b2b20e800e2a12b940dbe0a6d`
(SR-026 v0.3.1 §3/§4/§5/§8, F03 §8.2 family-level Codec boundary).

**Branch:** `feature/issue-55-sr-026-unified-lifecycle-codec`

**Base:** `99541d9c987ca867f289b98b6ba009eafe3c23af` (`origin/main`)

**Functional head:** `163b1ae3943ce44ae3964fed06b54ffb9d5f64be` (implementation,
schemas, Provider wiring and tests). Documentation and this record follow in a
later commit on the same branch.

No merge, release, tag or consumer-pin update is authorized or claimed.

## 1. Implemented scope

- **Single Go facade.** `protocol/codec` now exposes two family-level decoders
  over the pinned modules:
  - `github.com/free5gc/nas v1.3.1` — NAS 5GSM: 0xC1/C2/C3, 0xC9/CA/CB/CC/CD,
    0xD1/D2/D3/D4.
  - `github.com/free5gc/ngap v1.2.0` — N2 SM Transfer: Setup/Modify/Release
    Request and Response roots (six roots).
  - Trusted Encode helpers (`EncodeNAS5GSM`, `EncodeN2Transfer`) live in the
    same package for Mock AMF/test integration. They are not Callables.
- **Closed family results.** Each family has its own Provider-owned Output
  Schema and a matching Go result type. A result carries protocol, status,
  messageType/root, lifecycle, direction, raw length, header (NAS), typed
  projection, per-IE evidence, qualification flags and stable diagnostics. Raw
  N1/N2 bytes are never returned; the Host Artifact Store keeps them.
- **Provider 3.0.0 candidate closure.** Private Catalog v3 publishes exactly
  4 Capability / 4 Callable:
  - `protocol.nas.5gsm.decode` ↔ `ca-client-tools.codec.nas.5gsm.decode`
  - `protocol.ngap.n2-sm-transfer.decode` ↔
    `ca-client-tools.codec.ngap.n2-sm-transfer.decode`
  - the two existing generic READ queries
    (`openamsm.smf.mas.context.read`, `openamsm.nf.metrics.read`).
- **Frozen N2 inputs.** slot `n2Message`, pointer `/n2_sm`, registered media
  type `application/vnd.3gpp.ngap`, `required=true`; the transfer root is the
  Host-owned private argument `n2_root` with a closed six-value enum. NAS
  inputs are unchanged (`n1Message`, `/n1_sm`,
  `application/vnd.3gpp.5gnas`).
- **Same-process execution.** `internal/providerapp` calls the facade directly.
  There is no Python worker, no second Manager/Registry and no new IPC path.
- **Old surface.** The D1-only public Capability/Callable/Schema is removed from
  the candidate package. The legacy Go API (`DecodeReleaseRequest`, its
  `Output`/Schema invariant helpers) remains callable for migration, and its
  normative Schema plus the 32-case conformance fixture are preserved under
  `testdata/legacy-d1/` as evidence. `protocol/nas5gsm` and the OpenAMSM C
  oracle remain test evidence; neither is a public Codec entry.

## 2. Qualification evidence (AC-026-10 / 11 / 15)

`go test ./protocol/codec` runs the full matrix. Per-message qualification is
independent of upstream decodability:

| Lifecycle | Message | Code | Direction | Expected decode | Evidence |
|---|---|---:|---|---|---|
| Create | Establishment Request | 0xC1 | UE→NW | SUCCESS / qualified | matrix + schema conformance |
| Create | Establishment Accept | 0xC2 | NW→UE | SUCCESS / qualified | matrix + schema conformance |
| Create | Establishment Reject | 0xC3 | NW→UE | SUCCESS / qualified | matrix + schema conformance |
| Modify | Modification Request | 0xC9 | UE→NW | SUCCESS / qualified | matrix + schema conformance |
| Modify | Modification Reject | 0xCA | NW→UE | NOT_QUALIFIED | matrix + schema conformance |
| Modify | Modification Command | 0xCB | NW→UE | SUCCESS / qualified | matrix + schema conformance |
| Modify | Modification Complete | 0xCC | UE→NW | NOT_QUALIFIED | matrix + schema conformance |
| Modify | Modification Command Reject | 0xCD | UE→NW | NOT_QUALIFIED | matrix + schema conformance |
| Release | Release Request | 0xD1 | UE→NW | SUCCESS / qualified | matrix + schema conformance |
| Release | Release Reject | 0xD2 | NW→UE | NOT_QUALIFIED | matrix + schema conformance |
| Release | Release Command | 0xD3 | NW→UE | SUCCESS / qualified | matrix + schema conformance |
| Release | Release Complete | 0xD4 | UE→NW | SUCCESS / qualified | matrix + schema conformance |

0xCA/0xCC/0xCD/0xD2 are decodable but have no independent CA vector, so they
report `NOT_QUALIFIED` + `NAS_MESSAGE_OUT_OF_EVIDENCE_SET` and never claim
`qualified=true`. The four statuses are not collapsed: `SUCCESS` requires
structural parse, complete projection, byte-identical re-encode and an
evidence-backed message type.

N2 coverage (`TestN2RootMatrix`, `TestN2ModifyRequestCoverage`,
`TestN2FamilyOutputConformance`, `TestProviderCodecCatalogAndInvoke`): all six
frozen roots decode with the exact lifecycle/direction, per-IE evidence and
byte-identical re-encode. `TestDecodeN2SetupRequestVector` uses the pinned
Free5GC `PDUSessionResourceSetupRequestTransfer` vector verbatim.

Negative conformance:

| Case | Result |
|---|---|
| Truncated NAS header/IE | `INVALID` + `NAS_LENGTH_INVALID` |
| Wrong NAS EPD / PSI / PTI | `INVALID` + `NAS_HEADER_INVALID` |
| Unknown NAS message type | `UNSUPPORTED_MESSAGE` + `MESSAGE_TYPE_UNKNOWN` |
| Unknown NAS IEI | `UNSUPPORTED_IE` + `NAS_UNKNOWN_IEI` (IEI captured) |
| Duplicate NAS IEI | `DUPLICATE_IE` + `NAS_DUPLICATE_IEI` (D1/C9/CB/D3/D4 and the other profiled messages) |
| ePCO present (projection-only) | `NOT_QUALIFIED` + `NAS_UNPROJECTED_IE`; raw bytes stay with the Host |
| IE present outside the typed profile | `NOT_QUALIFIED` + `NAS_UNPROJECTED_IE` |
| NAS IEToDo (upstream skipped IE) | `PARTIAL` + `NAS_IE_TODO` with the IEI list |
| Unknown N2 root | `UNSUPPORTED_MESSAGE` + `NGAP_ROOT_UNKNOWN` |
| Truncated/empty N2 root | `INVALID` + `NGAP_CONTAINER_INVALID` |
| Unknown N2 container IE item | `NOT_QUALIFIED` + `NGAP_UNKNOWN_IE`, `extensionRisk=true` |
| Duplicate N2 IE ID | `DUPLICATE_IE` + `NGAP_DUPLICATE_IE` |
| N2 extension container present | `NOT_QUALIFIED` + `NGAP_EXTENSION_PRESENT`, `extensionRisk=true` |
| N2 non-byte-identical re-encode | `NOT_QUALIFIED` + `NGAP_ROUND_TRIP_MISMATCH` |

Coverage limits recorded honestly:

- NAS duplicate detection uses an explicit IE framing profile per message type.
  0xC2 (Establishment Accept) has no framing profile here, so a duplicated IE
  there is caught by the re-encode mismatch (`NOT_QUALIFIED` +
  `NAS_ROUND_TRIP_MISMATCH`), not by `DUPLICATE_IE`.
- Complete NGAP PDUs are out of scope: only the six standalone transfer roots
  are qualified.
- The N2 unknown-container-item path is exercised by construction in the
  facade; the pinned generated structs cannot encode a _new_ unknown IE ID, so
  the negative case asserts the reporting path (`extensionRisk`), not a forged
  wire vector.

## 3. Provider package evidence (AC-026-12 / 13 / 20)

Candidate generation (no release):

```
go run ./cmd/ca-client-tools-release generate \
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml \
  --out <tmp>/provider-3.0.0 --version 3.0.0 --provider-version 3.0.0
go run ./cmd/ca-client-tools-release verify ... (same arguments)
```

Observed on the functional head:

- `packageVersion=3.0.0`, `providerVersion=3.0.0`, 9 interface files.
- Interface Package exports: **4 capability / 4 callable / 8 schema**.
- `backendCatalogDigest`
  `sha256:fc61d50706e76d36929cd340bd9e0099ccee3d68fa1fc9d598aa99f76f9432b9`.
- `interfaceSnapshotDigest`
  `sha256:fef8862c82256e0d694a8025b6db334e67e07de4700146a2f5d3b868a6233b55`.
- Runtime Bindings sidecar still `ca.tool-provider-runtime-bindings/v2`; the
  N2 binding declares `n2_root` as a `PRIVATE_MATERIAL` argument and the
  `n2Message`/`application/vnd.3gpp.ngap` artifact slot.
- Provider wire protocol remains `ca-client-tools.provider/v2`; Host Artifact
  Channel remains `ca-host.artifact-store/v2`; private Catalog remains
  `ca-client-tools.provider-bindings/v3`.

Real Provider process evidence: `TestProviderCodecCatalogAndInvoke` starts the
real Provider stdio process, initializes with the seven-field Channel v2,
catalogs both Codec bindings (slot descriptors compared), invokes NAS and N2
with Host-injected artifact refs, and asserts the closed results contain no raw
bytes. `TestProviderProcessCodecReadWithArtifactChannelV2` asserts the
generated `/2` package identity, 4/4 closure and the same NAS wire behavior.

## 4. Commands and local results

Environment: Windows 11 native, `go version go1.26.6 windows/amd64`,
`GOWORK=off` (the repository is not part of the parent `go.work`).

| Command | Result |
|---|---|
| `go test ./... -count=1` | PASS (all packages) |
| `go test -tags providerfixture ./... -count=1` | PASS (all packages) |
| `go vet ./...` | PASS |
| `go vet -tags providerfixture ./...` | PASS |
| `go test -race -count=1 ./internal/...` | PASS |
| `go mod tidy -diff` | empty (no diff) |
| `git diff --check` | clean |
| native `go build ./...` | PASS |

CI: the branch head is pushed and the repository workflow is bound to that
head. CI status is recorded on the Draft PR; no cross-repository pin is claimed
by this record.

## 5. Explicit non-claims and hand-off

- Provider 3.0.0 is a **candidate**. It is not released, tagged, or merged.
- Mock AMF migration ([env-5gc-sim#92]) is **NOT_RUN**; the shared facade commit
  it will consume is not yet fixed.
- Host real initialize/catalog/invoke acceptance (AC-026-16) and the T2
  consumption acceptance (AC-026-18) are **NOT_RUN** in this repository.
- Real Create → Modify → Release E2E (AC-026-19), Skills (AC-026-17), Bundle
  and Provider publication remain **NOT_RUN**.
- The current E2E continues to use CA-SL 1.6.0 YAML and the existing Next
  runtime; the Python runtime stays an independent next-stage project.
- The D1-only Go API remains only as a migration bridge. It will be deleted
  only after `env-5gc-sim#92` fixes the shared facade commit, migration
  completes, and a separate authorization is given.
