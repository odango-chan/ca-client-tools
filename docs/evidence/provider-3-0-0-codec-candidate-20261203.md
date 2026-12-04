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

## 6. Strongest-review remediation round (2026-12-04): P1-1 / P1-2

Fixed head of this round: `568c349086d2dfc6264a0c8b575a1e22e66af60d` was the
reviewed head; the remediation commit follows on the same branch. Base is
unchanged (`99541d9c987ca867f289b98b6ba009eafe3c23af`). Only the two P1 findings
are addressed; nothing is merged, released or tagged.

### 6.1 P1-1 — N2 container qualification is per root, not per present IE

**Finding.** `n2InputWithinEvidence` only checked that the Protocol IE IDs that
*appeared* were inside `ScopeIEIDs`. A Setup Request that projected the fields it
carried and re-encoded byte-identically was therefore `SUCCESS` / `qualified`
even when it omitted the transport or the QoS flows needed to establish a
session.

**Fix.**

- `protocol/codec/evidence.go` — `n2ContainerContracts` fixes, per container
  root, the mandatory Protocol IE IDs and the minimal typed projection:
  - `PDUSessionResourceSetupRequestTransfer` requires IE 134 (PDU Session Type),
    136 (QoS Flow Setup Request List) and 139 (UL NGU UP TNL Information). IE 130
    (Session AMBR) is inside the evidenced scope but is not mandatory: the first
    registered vector carries no IE 130 and still sets the session up.
  - `PDUSessionResourceModifyRequestTransfer` requires IE 135 (QoS Flow
    Add Or Modify Request List).
  - Both roots require a non-empty `qosFlows` list whose entries carry `qfi` and
    `fiveQi`; the Setup Request additionally requires `pduSessionType` and a
    `ulUpTransport` with `teid` and `transportLayerAddress`.
- The `SubKeys` / `ItemKeys` clauses are how unsupported nested branches are
  refused: a transport branch the projection does not represent leaves
  `teid` / `transportLayerAddress` empty, and a QoS characteristic that is not
  the supported non-dynamic 5QI branch leaves `fiveQi` absent. The input stays
  decodable but cannot be qualified.
- `n2InputWithinEvidence` now returns an explicit verdict, evaluated before the
  status switch, so the result names the precise reason:
  `NGAP_REQUIRED_IE_MISSING` or `NGAP_PROJECTION_INCOMPLETE` (both
  `NOT_QUALIFIED`, both new closed diagnostic codes in the Output Schema). An IE
  outside `ScopeIEIDs` keeps reporting `NGAP_NOT_QUALIFIED`.
- The six frozen roots, the exact-vector rule for the four non-container roots
  and the ABSENCE of a Setup Unsuccessful root are unchanged.

**Regression coverage.** `protocol/codec/family_container_contract_test.go`:
complete Setup Request qualifies; a Setup Request missing IE 139 / 136 / 134 is
`NOT_QUALIFIED` + `NGAP_REQUIRED_IE_MISSING` while `structuralParse`,
`projectionValid` and `reencodeVerified` stay true; a dynamic-5QI Setup Request
and Modify Request are `NOT_QUALIFIED` + `NGAP_PROJECTION_INCOMPLETE` with the
flow still projected; a Modify Request without IE 135 stays out of scope; the
contract table is proven to be a subset of the evidenced IE scope; a
non-evidenced Release Command stays `NOT_QUALIFIED` (exact-vector rule intact).

**The tests are load-bearing.** Bypassing the container contract gate makes
`TestN2SetupRequestMandatoryIEs` (three subtests),
`TestN2SetupRequestRequiresSupportedQosBranch`,
`TestN2ModifyRequestMandatoryIEAndProjection/unsupported_qos_branch` and
`.../missing_qos_list` fail with `SUCCESS {Qualified:true}` — the exact behaviour
the review reported.

### 6.2 P1-2 — the projection contract is fixed in the public Output Schemas

**Finding.** Both published Output Schemas declared `"projection": {"type":
"object", "additionalProperties": true}` with no fields and no types, so a
consumer using only the published Schema could not reject a wrongly typed field,
an undeclared field or a Requested QoS carrying an authorization field.

**What the validators actually support (checked first).**

- `internal/schemacheck` (the validator the Provider runtime uses on the
  published bytes) implements `type`, `properties`, `required`,
  `additionalProperties`, `items`, `enum`, `const`, `minimum`, `maximum`,
  `minLength`, `maxLength`, `pattern`, `oneOf` — and rejects every other keyword
  fail-closed.
- The Compiler `/2` consumer path (`ca-skill-compiler @ 996b536`,
  `internal/compiler/schema_g4.go`) enforces the frozen CA-SL **G.4** keyword
  allowlist for every exported Schema it walks: `$schema`, `$id`, `title`,
  `description`, `default`, `examples`, `$ref`, `type`, `properties`, `required`,
  `additionalProperties`, `items`, `minItems`, `maxItems`, `minLength`,
  `maxLength`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`,
  `enum`, `const`. **`oneOf`, `if`/`then`, `dependentSchemas`, `allOf`, `$defs`
  and `pattern` are not in it**, and the package declares these Schemas as
  dialect `g4`.

**Fix (both Schemas).**

- `projection` is now closed (`additionalProperties: false`) and every field is
  typed and structurally closed: `cause5gsm`, `qosRules[]`, `sessionAmbr`,
  `pduAddress`, `snssai`, `backoffTimer`, `rqTimer`, `allowedSSCMode`,
  `integrityProtectionMaxDataRate`, `capability5GSM`, `requestedQosFlows[]`,
  `authorizedQosFlows[]`, `requestedQosHasUnauthorizedFiveQi`, `alwaysOn*`,
  `maxSupportedPacketFilters`, `accessType`, `sscMode`, `pduSessionType` (NAS);
  `sessionAmbr`, `ulUpTransport`, `ulUpTransportList[]`, `dlUpTransport`,
  `dlQosFlowPerTnl`, `additionalDlQosFlowPerTnl[]`, `qosFlows[]`,
  `qosFlowsFailed[]`, `qosFlowsToRelease[]`, `networkInstance`,
  `pduSessionType`, `cause` (N2).
- **Requested / Authorized QoS boundary.** A `requestedQosFlows` entry declares
  `qfi`, `operation`, `fiveQiWithoutAuthorization` and the four bit-rate fields
  and **does not declare `fiveQi`**, so a Requested QoS that publishes an
  authorization field is rejected by the Schema alone. An `authorizedQosFlows`
  entry requires `fiveQi` and does not declare `fiveQiWithoutAuthorization`.
- The two new N2 diagnostic codes are added to the closed diagnostics enum.
- One projection key had to be renamed to keep "one key, one type": a Modify
  Request projected its uplink/downlink transport pairs under `ulUpTransport`
  (a list) while a Setup Request projects a single transport object under the same
  key. The list is now `ulUpTransportList`;
  `n2IEProjectionKeys["ULNGUUPTNLModifyList"]` follows.
- `protocol/codec/projection_profiles.go` binds the closed field set to the
  profile that owns it (`nasProjectionProfiles`, `n2ProjectionProfiles`) and
  `CheckNASFamilyInvariants` / `CheckN2FamilyInvariants` reject a projection
  field the result's message type or root cannot have. This is the producer half
  of the same published contract and is guarded against drift by
  `TestPublishedSchemasBindProjectionFieldsToProfiles`.
- Numeric fields are declared as `integer` without invented ranges: the pinned
  APER readers do not enforce the ASN.1 value bounds, so a range in the Schema
  would turn a decodable-but-out-of-range peer value into a Provider fault
  instead of a closed protocol result.

**Consumer-side coverage (uses the Schema bytes the candidate package exports).**
`protocol/codec/family_schema_contract_test.go` compiles
`providerbindings.NAS5GSMDecodeOutputSchema` / `...N2SMTransferDecodeOutputSchema`
exactly as the runtime does and covers: every registered vector of both families
accepted; a wrongly typed top-level, nested and list-item field rejected; an
undeclared top-level and nested field rejected; a Requested QoS carrying
`fiveQi` rejected while the 0xCB authorized control stays valid and an authorized
entry carrying `fiveQiWithoutAuthorization` is rejected; the N2 equivalents; and
the profile-table/Schema cross-check.

**Dialect guard.** `internal/interfacepkg/schema_dialect_test.go` walks every
Schema the package exports and fails on any keyword outside the frozen G.4
allowlist (plus the Compiler's `$ref`-fragment and `required`-is-declared rules).
The Compiler only walks the closure a Skill references, so this guard is what
keeps every exported Schema usable by a G.4 consumer.

**Recorded dialect gap (handed back for a contract decision).** G.4 has no
conditional construct, so a single exported Schema document cannot select a
projection branch by `messageType` / `root`. What is enforced by the published
Schema alone: the closed field set, field types, nested structure and the
Requested/Authorized QoS boundary. What is enforced by the Producer invariant of
the same contract: which of those fields a given message type or root may
publish. The per-profile field ownership is also declared, per profile, in the
`projection` description of both Schemas. Making the Schema itself
profile-conditional would require either a G.4 dialect extension or a per-profile
Schema export; both are contract decisions outside this P1 fix.

### 6.3 Gates re-run on this round

| Command | Result |
|---|---|
| `go test ./...` | PASS |
| `go test -tags providerfixture ./...` | PASS |
| `go vet ./...` | PASS |
| `go vet -tags providerfixture ./...` | PASS |
| `go test -race ./internal/...` | PASS |
| `go mod tidy -diff` | empty |
| `git diff --check` | clean |
| `gofmt -l .` | clean |
| `generate` / `verify` Provider 3.0.0 candidate | PASS, 9 interface files, 4 Capability / 4 Callable / 8 Schema |
| Compiler `/2` link gate (`CA_SKILLC2`, pinned 996b536) | PASS (`TestCompiler2*`) |

Candidate identities for this round (version 3.0.0):
`interfaceSnapshotDigest = sha256:d46116adf6f7a6bb5941b9f2546fccb51ecedbf84a39ab54356dd94e597107ad`,
`backendCatalogDigest` unchanged
(`sha256:fc61d50706e76d36929cd340bd9e0099ccee3d68fa1fc9d598aa99f76f9432b9`).

Unchanged by this round: four NAS message types stay unqualified
(`0xCA`/`0xCC`/`0xCD`/`0xD2`), non-container N2 roots stay exact-vector matched,
and Provider 3.0.0 publication, Mock AMF, Host/T2 consumption, Skills/Bundle and
the real Create → Modify → Release E2E remain **NOT_RUN**.

## 7. D-026-P12 closing work (2026-12-04): the O-01 whitelist guard

Central contract: [ca-agent-next PR #201](https://github.com/odango-chan/ca-agent-next/pull/201)
(SR-026 §3.3 / F03.05 §8.2.4). Driven by the review finding that a consumer
holding only the family Output Schema could not check profile field ownership.

### 7.1 Carrier: an explicit normative block

The per-profile field whitelist is carried in `projection.description`, because
the frozen G.4 dialect allows no extension keyword. The previous text was
readable but not unambiguously parseable as a contract:

- the declaration list had no explicit boundary, so the start of the list was
  anchored only by an English prose sentence;
- the last row was terminated by `.` while every other row used `;`;
- whitespace, duplicate rows and duplicate fields were not specified;
- `UNKNOWN = none` was present but its role was undefined.

Minimal adjustment applied to both Schemas: keep every row exactly as published,
wrap the list in `[[profile-field-ownership]]` … `[[/profile-field-ownership]]`
and terminate the last row with `;`. The prose before the block stays
illustrative and is never parsed (rule R-2).

### 7.2 Rules (normative, see SR-026 §3.3)

| Rule | Requirement |
|---|---|
| R-1 | Exactly one open marker and one close marker, in that order, no nesting |
| R-2 | Text outside the markers is illustrative and never parsed |
| R-3 | Rows are `profile = fields ;`; whitespace allowed around `=`, `\|`, `;` and between rows, never inside a token; a row without `;` is an error |
| R-4 | `none` is the empty set and must be the only token; an empty right-hand side is an error |
| R-5 | A profile is declared exactly once |
| R-6 | A field appears at most once per profile |
| R-7 | The declared profile set equals the family's profile set (12 NAS lifecycle types + `UNKNOWN`, 6 N2 roots + `UNKNOWN`) |
| R-8 | Each declared field set equals the Producer execution table entry |
| R-9 | Each declared field exists in the same Schema's `projection.properties` |
| R-10 | `UNKNOWN` is declared and empty |

### 7.3 Guard

`protocol/codec/projection_whitelist_test.go` reads the Schema bytes the
candidate Interface Package exports (`providerbindings.NAS5GSMDecodeOutputSchema`
/ `N2SMTransferDecodeOutputSchema`, copied byte-for-byte into the package),
parses the block with R-1…R-6 and checks R-7…R-10 against
`nasProjectionProfiles` / `n2ProjectionProfiles` and the Schema's own
`projection.properties`.

Negative coverage, each mutating the real exported document so the same code
path is exercised: missing block, duplicate block, reversed markers, row without
terminator, missing empty-set token, `none` combined with fields, duplicate
field, invalid field token, duplicate profile, unknown profile, missing profile,
drift from the execution table, missing `UNKNOWN`, non-empty `UNKNOWN`, syntax
error in a row, and a whitelist field the Schema no longer declares. One positive
case proves illustrative text outside the block cannot change the parse.

Both directions were ablated: dropping a field from the execution table and
removing the block opener each make the guard fail with the exact reason.

### 7.4 Results

| Command | Result |
|---|---|
| `go test ./...` | PASS |
| `go test -tags providerfixture ./...` | PASS |
| `go vet ./...` | PASS |
| `go vet -tags providerfixture ./...` | PASS |
| `go test -race ./internal/...` | PASS |
| `go mod tidy -diff` | empty |
| `git diff --check` | clean |
| `gofmt -l .` | clean |
| `generate` / `verify` Provider 3.0.0 candidate | PASS, 9 interface files, 4 Capability / 4 Callable / 8 Schema |
| Compiler `/2` link gate (`CA_SKILLC2`, pinned 996b536) | PASS |

Package identity after the carrier adjustment:
`interfaceSnapshotDigest = sha256:a3d4778fdeffa79bb5094d068d29fc56b18eb8342622c84d65190b0071f8038a`;
`backendCatalogDigest` unchanged
(`sha256:fc61d50706e76d36929cd340bd9e0099ccee3d68fa1fc9d598aa99f76f9432b9`).

### 7.5 Scope

O-01 is a published-contract consistency guard. It does not add a consumer
parser, does not change profile ownership, qualification scope or Provider
runtime behaviour, and does not run Host/T2 consumption (AC-026-16 / AC-026-18
stay **NOT_RUN**). P1-2 stays `PARTIAL / CONTRACT_DECISION_REQUIRED` until the
owner confirms D-026-P12, O-01 passes on the final head and an independent review
confirms this PR against that decision.
