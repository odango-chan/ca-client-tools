# CA NAS Codec Engine — Phase B first vertical slice (DescriptorSet-driven)

**Status:** implemented candidate, Draft PR only. Not merged, not released, not a
published Schema Package. Provider 3.0.0, CA-SL 1.6.0, Compiler /2 and Owner 1.6.0
are unchanged.

**Independent-review remediation (2026-12-14):** both original findings are closed and
the final re-review correction is applied. P2 (dropped rule-walk error) is fixed in the
engine. P1 (shortened GFBR/MFBR parameter contents) is fixed in the schema through the
authorized ca-schemas P1 follow-up [PR #41](https://github.com/odango-chan/ca-schemas/pull/41):
the two `QosFlowBitRate` fields declare mandatory presence, and the generic `value_min`
on `unit` was removed so a complete three-octet parameter with unit 0 is accepted on
receive and interpreted as 1 Kbps per TS 24.501 9.11.4.12 NOTE 2. The encode-side
"unit 0 not used for sending" restriction is not expressible in registry v4 metadata, so
it remains an explicitly recorded sender-side limitation. This repository runs its
regressions against the new pinned DescriptorSet. See §11 for the cross-repository
change, the pinned identity and the engine regression evidence.

- Tracking: [ca-client-tools#60](https://github.com/odango-chan/ca-client-tools/issues/60)
- Schema source: [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39),
  [ca-schemas#40](https://github.com/odango-chan/ca-schemas/pull/40) and the P1
  follow-up [ca-schemas#41](https://github.com/odango-chan/ca-schemas/pull/41)
  (all OPEN / Draft, unregistered, unpublished, `rights_status=review-required`)
- Implementation package: `protocol/nasengine`

## 1. Claim and non-claims

**Claim.** A generic, DescriptorSet-driven 5GS NAS Codec Engine can decode a real,
independently sourced NAS wire message into a ProtoBuf message and re-encode it
back to the same NAS wire bytes, using only:

- the pinned ProtoBuf `FileDescriptorSet` with typed NAS custom options,
- the typed rule registry embedded in that descriptor set,
- reusable wire primitives and generic interpreters,

with **no Free5GC NAS runtime dependency** and **no message-specific or IE-specific
handwritten parser/encoder**.

**Non-claims.**

- This is not a complete PDU SESSION MODIFICATION REQUEST implementation. Seven of
  the seventeen optional IEs plus the four mandatory header fields are decodable
  and encodable in this slice; the rest fail closed with an explicit error.
- No 5GMM message, no security-protected message and no NAS Security Processor is
  implemented. Decoding a plain message does not verify integrity or authenticity.
- The schema artifact is not published, registered or redistributed. It remains an
  external, pinned development input.
- No Provider contract, Capability/Callable, Interface Package or Host/Runtime
  integration change is proposed here. Phase E consumes this engine only after its
  own design gate.

## 2. Pinned schema identity

| Item | Value |
|---|---|
| Repository / branch | `odango-chan/ca-schemas`, `feat/nas-qos-flow-bitrate-presence-20261214` (P1 follow-up correction PR #41, based on the PR #40 branch `feat/nas-phase-a-executable-rules-20261211`) |
| Commit | `2d31ebdfc7157f27525d50dbc388474c32918e53` (ca-schemas PR #41 content head; the descriptor artifact is byte-identical at the later evidence-only head) |
| Descriptor artifact | `packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb` |
| Descriptor SHA-256 | `fc032a71e96dab7a2268b8d28cce2550d2c0da20561e97d7df7994ea520461fa` |
| Descriptor size | 164,213 bytes (`--include_imports`, pinned `libprotoc 37.0`) |
| Schema version | `2.1.0` |
| Rule registry version | `4` (101 rules) |
| Specification | 3GPP TS 24.501 V19.6.2 |

The descriptor set is **not committed** to this repository. Tests load it from
`CA_NAS_DESCRIPTOR_SET`; when absent they skip, so the repository's default
`go test ./...` stays green. The dedicated workflow
`.github/workflows/nas-codec-engine.yml` fetches the artifact from the pinned
commit and verifies the SHA-256 through
`scripts/nas-codec/provision-descriptor.sh` before running the engine tests. A
digest mismatch is a hard failure (`ErrDescriptorDigestMismatch`); the engine also
rejects an unsupported schema version or rule registry version.

This keeps the rights boundary intact: no unpublished Schema bytes, no 3GPP
document text and no generated Go protocol model are copied into the repository or
a release package. The only schema-derived facts in the repository are the digest
pin, the option vocabulary the interpreter understands, and the independent test
vectors.

The P1 follow-up changed the pinned identity twice. The first follow-up
(`fc17a210…f9d3`, 164,140 bytes, ca-schemas PR #41 head `be9e731…`) declared the
mandatory presence plus `value_min: 1` on `unit`. The receive-semantics
correction (`fc032a71…61fa`, 164,213 bytes, ca-schemas PR #41 content head
`2d31ebd…`) keeps the mandatory presence, removes the generic `value_min` and
records the NOTE 2 receive interpretation, so a complete three-octet unit=0
parameter decodes correctly. Schema version and registry version are unchanged
because no message, field, type, enum, rule or wire position changed; the
descriptor identity side-car pins the exact bytes. See §11 for the decision
record and PR #41 for the schema evidence.

## 3. Component map

| Component | File | Responsibility |
|---|---|---|
| Descriptor Loader | `schema.go`, `metadata.go` | parse the FileDescriptorSet, verify identity/version, decode typed custom options **dynamically from the descriptor set itself** (no generated Go types), build the rule registry and message index |
| Message Registry | `message.go` | index NAS messages by EPD + message type; derive the message-type selector field from metadata; build the field plan |
| Wire Reader / Writer | `wire.go` | bounded octet read/write, TS 24.007 bit coordinates (multi-octet fields), length indicators, IEI framing |
| IE Interpreter | `decode.go`, `encode.go` | V / TV (full and half octet) / TLV / TLV-E framing; length-format selection; duplicate/unknown IEI handling |
| Rule Interpreter | `decode.go`, `encode.go`, `condition.go` | conditional, element-layout, count, length-derivation and delegated-structure-with-known-boundary execution; explicit fail-closed for everything else |
| ProtoBuf Message Builder | `decode.go` | populates a `dynamicpb.Message` by descriptor reflection; preserves optional presence, oneof selection, repeated order and enum numeric values; serializes to ProtoBuf binary for exchange |
| Validator | `decode.go`, `encode.go` | mandatory header, value ranges, length/count consistency, fixed/spare bit regions, trailing octets, conditional presence, discriminator pairing |

No generated NAS Go structs exist. The only protocol model is the
`FileDescriptorSet`; the Go structs in `metadata.go` are an execution cache derived
from it at load time (documented as such).

## 4. Supported scope

### 4.1 Message

| Message | EPD | MT | Direction | Status |
|---|---|---|---|---|
| PDU SESSION MODIFICATION REQUEST | `0x2E` (5GSM) | `0xC9` | UE to network | Decode + Encode for the IEs listed below |

The message is resolved from the wire EPD + message type through the index built
from `(nas_message)` metadata. There is no `switch` on message type in the engine.

### 4.2 Information elements

| IE | IEI / format | Status |
|---|---|---|
| Extended protocol discriminator | V | supported (header) |
| PDU session identity | V | supported (header) |
| Procedure transaction identity | V | supported (header) |
| Message type | V | supported (header) |
| 5GSM capability | `0x28` TLV | supported (bit fields, spare bits, optional trailing spare octets) |
| 5GSM cause | `0x59` TV | supported (open enum numeric value) |
| Maximum number of supported packet filters | `0x55` TV | supported (11-bit multi-octet field + spare bits) |
| Always-on PDU session requested | `0x0B` TV (type 1) | supported (half-octet IEI, half-octet value) |
| Integrity protection maximum data rate | `0x13` TV | supported (two 8-bit enum values) |
| Requested QoS flow descriptions | `0x79` TLV-E | supported (list of element layouts, derived count octet, derived per-parameter length, sibling-field oneof discriminator, direction-dependent conditional member, delegated unknown-parameter payload with a known length boundary) |
| Ethernet header compression configuration | `0x1F` TLV | supported (2-bit field + spare bits) |

Attempting to decode/encode any other optional IE of 0xC9 fails closed with an
explicit error:

| IE | IEI | Missing capability |
|---|---|---|
| Requested QoS rules | `0x7A` | placement rule (`R-QOSRULE-TRAILER-OCTETS`) and the INCOMPLETE forward-compatibility packet-filter-component rule |
| Mapped EPS bearer contexts | `0x75` / `0x7F` | alternate-IEI rule execution; delegated EPS parameter contents |
| Extended protocol configuration options | `0x7B` | length-width and consistency rules; next-marker list termination |
| Port management information container | `0x74` | **supported delegated framing** (enclosing-remaining octets preserved); not exercised by a committed vector |
| IP header compression configuration | `0x66` | conditional-block layout with delegated container |
| Requested MBS container | `0x70` | conditional-block layout / delegated TMGI value domain |
| Service-level-AA container | `0x72` | conditional-block layout / consistency (sequence pairing) |
| Non-3GPP delay budget | `0x73` | **INCOMPLETE** `R-NON-3GPP-DELAY-BUDGET-ENTRY-LAYOUT` — hard fail-closed |
| URSP rule enforcement reports | `0x36` | not implemented in this slice |
| Non-3GPP device information | `0x7C` | conditional-block layout / multiple delegated payloads |

### 4.3 Rule kinds

| Rule kind | Status | Notes |
|---|---|---|
| conditional | supported | context-flag (`EXECUTABLE_WITH_CONTEXT`, missing key → error), field value/enum, field presence, message direction |
| element-layout | supported | field, length-field, one-of-variant, repeated-element (`element-count`, `container-end`), conditional block (single-binding gate), fixed octets, end |
| count | supported | constant / encoded-element-count with enum-discriminator cases; count-field ↔ list validation on both directions |
| length-derivation | supported | following-octets-in-element (executed); named-field/constant measured on encode where reachable |
| delegated-structure | supported only with a **known** boundary | length-delimited / enclosing-remaining / fixed octets preserved as typed bytes; unknown boundary → `DELEGATION_REQUIRED`; INCOMPLETE → `INCOMPLETE_RULE` |
| placement | **not implemented** | fail closed (`UNSUPPORTED_RULE`) |
| length-width | **not implemented** | fail closed (`UNSUPPORTED_RULE`) |
| alternate-iei | **not implemented** | fail closed (`UNSUPPORTED_RULE`) |
| consistency | **not implemented** | fail closed (`UNSUPPORTED_RULE`) |
| layout steps: discriminator-octet, delegated-payload, next-marker termination | **not implemented** | fail closed (`UNSUPPORTED_RULE` / `DELEGATION_REQUIRED`) |

### 4.4 Wire primitives

Bounded octet reader/writer; big-endian multi-octet integers; 1- and 2-octet
length indicators; TS 24.007 bit fields including multi-octet fields (11-bit packet
filter count, 16-bit bit-rate values, 80-bit spare region); half-octet type-1 IE
IEI/value packing; V, TV, TLV, TLV-E framing; V/LV/… are expressible in element
layouts; explicit truncation and boundary errors with octet offsets.

### 4.5 Deliberate engine semantics

- **Decode is wire-driven**: optional IEs are accepted in received order; the
  engine rejects unknown IEIs, duplicate non-repeatable IEs and trailing octets.
- **Encode is canonical**: IEs are emitted in schema `encoding_order`. For the two
  committed vectors the canonical encoding equals the original wire bytes. The
  engine does not claim that other legal orderings decode→encode byte-identically;
  the original N1 bytes must always be preserved separately for forwarding/replay.
- **ProtoBuf serialization is not NAS encoding.** `Decode` returns a dynamic
  ProtoBuf message; `Encode` accepts one and emits NAS wire bytes. A pure
  ProtoBuf round trip (marshal/parse) is tested separately from the NAS
  Decode→Encode byte-equality test.
- **Context is never fabricated.** Optional-IE inclusion rules for 0xC9 are
  `EXECUTABLE_WITH_CONTEXT`; encoding an included IE without its context key fails
  with `MISSING_CONTEXT` naming the key.
- **Fail-closed is structural.** An IE whose reachable metadata needs an
  unimplemented rule kind or an INCOMPLETE rule is rejected before its bytes are
  interpreted; no partial success is reported.

## 5. Independent golden vectors

### 5.1 OpenAMSM C-oracle vector (existing on `main`)

Source: `testdata/nas5gsm/openamsm-oracle/modify-request.hex` +
`modify-request.expected.json` (pinned OpenAMSM C implementation oracle, used by
the existing CI fixture gate). It is **not** generated by this engine.

```
2e 06 01 c9 79 00 17
01 60 44
02 03 01 00 c8
03 03 01 01 90
04 03 01 01 f4
05 03 01 03 e8
```

Hand verification against TS 24.501 (independently recorded for this PR):

| Octets | Meaning | Expected value |
|---|---|---|
| `2e` | extended protocol discriminator | 5GSM (`0x2E`) |
| `06` | PDU session identity | 6 |
| `01` | procedure transaction identity | 1 |
| `c9` | message type | PDU SESSION MODIFICATION REQUEST |
| `79 00 17` | IEI 0x79, TLV-E value length 23 | Requested QoS flow descriptions |
| `01` | QFI octet: bits 6..1 = 1, bits 8..7 spare = 0 | QFI 1 |
| `60` | operation octet: bits 8..6 = 3 | modify existing QoS flow description |
| `44` | E bit = 1 (bit 7), parameter count bits 6..1 = 4 | 4 parameters |
| `02 03 01 00 c8` | id 2, len 3, unit 1, value 200 | GFBR uplink |
| `03 03 01 01 90` | id 3, len 3, unit 1, value 400 | GFBR downlink |
| `04 03 01 01 f4` | id 4, len 3, unit 1, value 500 | MFBR uplink |
| `05 03 01 03 e8` | id 5, len 3, unit 1, value 1000 | MFBR downlink |

Expected ProtoBuf result: header `0x2E / 6 / 1 / 0xC9`; one QoS flow description
(QFI 1, operation 3, E=1, count 4); four `QosFlowBitRate` parameters with units 1
and values 200/400/500/1000.

### 5.2 Second, hand-assembled vector (CA-owned)

`simpleVector` in `engine_test.go` was assembled octet by octet from TS 24.501
clause 8.3.7 and the clause 9.11.4 figures (not produced by the engine):

```
2e 06 01 c9
28 01 03       5GSM capability TLV: RQoS=1, MH6=1             (order 5)
59 24          5GSM cause TV: regular deactivation 0x24        (order 6)
55 08 00       max packet filters TV: 11-bit value 64          (order 7)
b1             always-on PDU session requested, type 1: APSR=1 (order 8)
13 ff ff       integrity max data rate TV: UL/DL full rate     (order 9)
1f 01 02       Ethernet header compression TLV: CID length 15 bits (order 16)
```

It exercises TV, TLV, TLV-E, type-1 half-octet IEI, multi-octet bit fields, spare
bit regions and canonical IE ordering.

## 6. Test evidence (local)

Environment: Windows 11, Go 1.26.6, `google.golang.org/protobuf v1.36.10`,
pinned DescriptorSet SHA-256 `fc17a210…f9d3` (164,140 bytes, ca-schemas PR #41
head `be9e731…`, verified locally with SHA-256 before use; the artifact is not
committed).

Commands and results (P1 follow-up head, Windows PowerShell; the CI workflow runs
the equivalent Linux commands):

```
# descriptor: packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb at
# ca-schemas be9e731…, copied to %TEMP%\nas_schema.descriptor.pb and SHA-256-verified
$Env:GOWORK = 'off'
$Env:CA_NAS_DESCRIPTOR_SET = "$Env:TEMP\nas_schema.descriptor.pb"
go test ./protocol/nasengine/ -count=1 -v        # PASS (23 tests / 27 subtests)
go test -race ./protocol/nasengine/ -count=1     # PASS
go vet ./protocol/nasengine/                     # PASS
gofmt -l protocol/nasengine/                     # empty
go test ./... -count=1                           # PASS (repository default suite)

# Without the provisioned descriptor the schema-dependent tests skip:
go test ./protocol/nasengine/ -count=1           # PASS (skips only)
```

Coverage of the required test matrix:

| Requirement | Test |
|---|---|
| legal header decode | `TestDecodeOpenAMSMModifyRequest` |
| mandatory field decode | same (4 header fields) |
| optional IE decode | same + `TestDecodeSimpleGoldenVector` (6 IEs) |
| ProtoBuf message content verification | both decode tests (dynamic reflection) |
| ProtoBuf binary serialize/deserialize | `TestProtoBufExchangeThroughEngine` |
| NAS encode | `TestDecodeEncodeRoundTripGoldenVectors` |
| Decode → Encode round trip | same, byte-for-byte for both vectors |
| independent golden vector | §5.1 and §5.2 (not produced by the engine) |
| semantic vs wire round trip distinction | `TestProtoBufExchangeThroughEngine` asserts ProtoBuf bytes ≠ NAS wire |
| illegal message type | `unknown message type` |
| truncated message | `truncated header`, `truncated TLV-E value` |
| illegal length | `invalid IE length` |
| unknown IEI | `unknown IEI` |
| duplicate IE | `duplicate IE` |
| unsupported rule kind | `placement`/`length-width`/`alternate-iei` cases |
| missing mandatory field | `TestEncodeMissingMandatoryField` |
| required context missing | `TestEncodeContextFailsClosed` (missing + contradicting context) |
| INCOMPLETE rule | `TestIncompleteRuleFailsClosed` + `TestForwardCompatibilityIncompleteFailsClosed` |
| unsupported delegation | `TestUnknownDelegationBoundaryFailsClosed` |
| DescriptorSet SHA-256 mismatch | `TestLoadIdentityFailsClosed` |
| schema/registry version rejection | `TestLoadIdentityFailsClosed` |
| spare/reserved bits | `spare bits not zero` |
| direction-dependent rule | `direction-forbidden EPS bearer identity` |
| rule-walk error propagation (review P2) | `TestRuleWalkPropagatesUnresolvedNestedRule` |
| pinned DescriptorSet declares the mandatory GFBR metadata (review P1) | `TestPinnedSchemaDeclaresGFBRMandatoryMetadata` |
| shortened GFBR/MFBR contents rejected (review P1) | `TestShortenedGFBRContentsFailsClosed`: zero-length GFBR (exact review reproducer), unit-only, truncated value, oversized contents and MFBR zero-length, each with an exact error code |
| legal three-octet GFBR parameter with received unit=0 accepted (re-review P1) | `TestReceivedGFBRUnitZeroAccepted` (decodes, derives length 3, preserves raw unit=0/value=0, re-encodes byte-for-byte; the 1 Kbps interpretation is a consumer concern) |
| legal zero bit-rate value is not rejected (review P1) | `TestGFBRZeroValueAccepted` (unit=1/value=0 decodes, derives length 3 and re-encodes byte-for-byte) |
| legal GFBR parameter encodes as three octets (review P1) | `TestEncodeGFBRValidParameter` (unit=1/value=0 → content `02 03 01 00 00`) |
| encode-side unit=0 sender limitation recorded (re-review P1) | `TestEncodeGFBRUnitZeroSenderSideLimitation`: with registry v4 the engine has no direction-scoped value rule, so encoding unit=0 currently succeeds and emits `02 03 00 00 00`; this is documented as a sender-side conformance gap, not claimed as conformant |
| wire primitives | `wire_test.go` (bit coordinates, framing, bounds) |
| no Free5GC NAS runtime | CI step `go list -deps ./protocol/nasengine` |

### 6.1 CI evidence for the implementation head

Code head `a239c1e156295deab2cb0d70de61da8bd53cf27f` (branch
`feat/issue-60-nas-codec-engine-phase-b-20261214`, Draft PR ca-client-tools#62):

| Workflow | Run | Result |
|---|---|---|
| NAS Codec Engine (DescriptorSet-driven) | [49209349532](https://github.com/odango-chan/ca-client-tools/actions/runs/49209349532) | **SUCCESS**: pinned descriptor fetched + SHA-256 verified, 39 test runs (18 tests / 21 subtests) PASS, no Free5GC package in the engine dependency graph, vet + gofmt, race PASS |
| Go CI (repository default) | [49209349413](https://github.com/odango-chan/ca-client-tools/actions/runs/49209349413) | **SUCCESS**: `linux` and `windows` jobs both green |

The CI run and the local run are reported as distinct facts. The evidence commit
that records these run ids is documentation-only; its own CI run is recorded in the
PR and the author self-review comment, not silently conflated with the
implementation-head run above.

### 6.2 CI evidence for the independent-review remediation head

Final remediation code head `3dd6d6da6c9c8f94fdad9d9dc08dfdc11a4e4035` (branch
`feat/issue-60-nas-codec-engine-phase-b-20261214`, Draft PR ca-client-tools#62):

| Workflow | Run | Result |
|---|---|---|
| NAS Codec Engine (DescriptorSet-driven) | [49221122591](https://github.com/odango-chan/ca-client-tools/actions/runs/49221122591) | **SUCCESS**: pinned descriptor fetched + SHA-256 verified, 52 test runs (24 tests / 28 subtests) PASS, 0 skips, no Free5GC package in the engine dependency graph, vet + gofmt, race PASS |
| Go CI (repository default) | [49221122456](https://github.com/odango-chan/ca-client-tools/actions/runs/49221122456) | **SUCCESS**: `linux` and `windows` jobs both green |

The preceding remediation code head `fc7d18c9cc08ca74cc256137223f52df7befef0b`
(first fix, before the regression assertions were tightened) also ran green:
NAS Codec Engine run
[49218814892](https://github.com/odango-chan/ca-client-tools/actions/runs/49218814892)
(51 test runs, 0 skips) and Go CI run
[49218814854](https://github.com/odango-chan/ca-client-tools/actions/runs/49218814854)
(Linux + Windows).

The documentation-only commit that records these ids has its own CI run, reported
separately in PR #62; it is not conflated with the code-head run above. The pinned
DescriptorSet identity used by CI is unchanged
(`NAS_SCHEMA_COMMIT=ca77838e…`, `NAS_DESCRIPTOR_SHA256=3de8e1eb…8658`).

### 6.3 CI evidence for the P1 cross-repository follow-up head

Code head `f6086cec7bfdd3a42b36ead88c3c7dd44fc67778` (branch
`feat/issue-60-nas-codec-engine-phase-b-20261214`, Draft PR ca-client-tools#62):

| Workflow | Run | Result |
|---|---|---|
| NAS Codec Engine (DescriptorSet-driven) | [49228368937](https://github.com/odango-chan/ca-client-tools/actions/runs/49228368937) | **SUCCESS**: pinned DescriptorSet `fc17a210…f9d3` fetched + SHA-256 verified, 50 test runs (23 tests / 27 subtests) PASS, 0 skips, no Free5GC package in the engine dependency graph, vet + gofmt, race PASS |
| Go CI (repository default) | [49228368847](https://github.com/odango-chan/ca-client-tools/actions/runs/49228368847) | **SUCCESS**: `linux` and `windows` jobs both green |

ca-schemas P1 follow-up PR #41 (`feat/nas-qos-flow-bitrate-presence-20261214`,
Draft, based on the PR #40 branch):

| Head | Run | Result |
|---|---|---|
| content head `f1b028115f0018c05d121c2001758dc563a7cc91` | [49227082846](https://github.com/odango-chan/ca-schemas/actions/runs/49227082846) | **SUCCESS**: `nas-proto-schema` pinned protoc 37.0 + drift gate + validator 101/101 + 173 NAS tests (2 external-DOCX skips); `registry` 272 tests (12 skips) + registry/catalog/lock/standardRef/portal gates |
| final evidence head `be9e7314dbaf115bbd4116957c017dc807881366` | [49227720543](https://github.com/odango-chan/ca-schemas/actions/runs/49227720543) | **SUCCESS**: same gates on the head whose descriptor is pinned here |

An earlier dispatched run `49226337993` on commit `e1f4693` failed the ca-schemas
drift gate only because that commit's identity side-car recorded the
CRLF-normalized generator-script hash of the Windows authoring worktree; `f1b0281`
regenerated the identity from the LF checkout without changing descriptor bytes,
generated Python, `conditional-rules.json` or rule coverage, and the same content
passed. Neither run is a pull_request automatic check: the follow-up PR is based
on the PR #40 branch, and the repository workflow's `pull_request` trigger only
targets `main`, so `workflow_dispatch` was used.

The documentation-only commit that records these ids has its own CI run, reported
separately in PR #62; it is not conflated with the code-head runs above.

### 6.4 CI evidence for the unit=0 receive-semantics correction head

Code head `5f22e0bbffdad8c88789b831d187032bfb2e1a51` (branch
`feat/issue-60-nas-codec-engine-phase-b-20261214`, Draft PR ca-client-tools#62):

| Workflow | Run | Result |
|---|---|---|
| NAS Codec Engine (DescriptorSet-driven) | [49233401811](https://github.com/odango-chan/ca-client-tools/actions/runs/49233401811) | **SUCCESS**: pinned DescriptorSet `fc032a71…61fa` fetched from ca-schemas content commit `2d31ebd` + SHA-256 verified, 51 test runs (25 tests / 26 subtests) PASS, 0 skips, no Free5GC package in the engine dependency graph, vet + gofmt, race PASS |
| Go CI (repository default) | [49233401714](https://github.com/odango-chan/ca-client-tools/actions/runs/49233401714) | **SUCCESS**: `linux` and `windows` jobs both green |

ca-schemas P1 follow-up PR #41 (`feat/nas-qos-flow-bitrate-presence-20261214`,
Draft, based on the PR #40 branch; GitHub base retargeted from the PR #39 branch
to `feat/nas-phase-a-executable-rules-20261211` without rewriting commits):

| Head | Run | Result |
|---|---|---|
| correction content head `2d31ebdfc7157f27525d50dbc388474c32918e53` | [49232579686](https://github.com/odango-chan/ca-schemas/actions/runs/49232579686) | **SUCCESS**: `nas-proto-schema` pinned protoc 37.0 + drift gate + validator 101/101 + 173 NAS tests (2 external-DOCX skips); `registry` 272 tests (12 skips) + registry/catalog/lock/standardRef/portal gates, RESOLUTION/CAPABILITY_CALLABLE NOT_RUN |
| final evidence head `8972b905cb92c94d18e2f8cca81d332c867b244c` | [49233629616](https://github.com/odango-chan/ca-schemas/actions/runs/49233629616) | **SUCCESS**: same gates on the head whose descriptor is pinned here; the evidence-only commit does not change the descriptor |

The correction-head CI is an automatic `pull_request` run for ca-client-tools #62
(path filters match), while the stacked ca-schemas PR still requires
`workflow_dispatch` because its base is not `main`. The client-tools evidence-only
commit that records these ids has its own run, reported in PR #62 and not
conflated with the code-head runs above.

## 7. Delivered answers

**Q1 — Can the engine decode a valid 0xC9 NAS message without Free5GC NAS?**
Yes, proven by code and executed tests. Both committed vectors decode; the engine
package graph contains no `free5gc` package (CI gate). The 23-octet OpenAMSM vector
is a real NAS wire message; the second vector covers the remaining supported simple
IEs.

**Q2 — Can it encode back to valid NAS wire from a ProtoBuf message using only the
same DescriptorSet?** Yes, proven. Both vectors decode→encode byte-for-byte after
the optional-IE context is supplied; ProtoBuf serialization/deserialization is
exercised separately between the two directions.

**Q3 — Is there any per-message or per-IE hardcoded protocol parsing?** No
message-type or IE-specific parser exists. The engine resolves the message
descriptor by EPD + message type from metadata, and reads every field through the
typed options and rule payloads. Two engine policies are documented as schema
vocabulary, not message knowledge: (a) the message-type selector is the mandatory
V header field whose enum type enumerates the message's `message_type_code`; (b)
descriptive direction strings `"UE to network"` / `"network to UE"` map to the
closed direction enum. Neither switch names a NAS message or an IE.

**Q4 — Can a new message with a complete Schema be added mainly by adding ProtoBuf
schema and tests without engine message-specific logic?** Structurally yes: the
message index, field plan and interpreters are all DescriptorSet-driven, and the
engine contains no message switch. **NOT_PROVEN by an executed second-message
test**, because the pinned DescriptorSet contains only the 0xC9 sample. Proving it
requires a schema release that adds a second NAS message; that is Phase C work.

**Q5 — Does it reliably fail closed on INCOMPLETE / UNKNOWN rules?** Yes for the
rules reachable from the implemented slice: INCOMPLETE rules (`0x73` and the
forward-compatibility packet-filter-component rule) return `INCOMPLETE_RULE` with
the rule id; unimplemented rule kinds return `UNSUPPORTED_RULE`; unknown delegation
boundaries return `DELEGATION_REQUIRED`; missing context returns
`MISSING_CONTEXT`. The engine never reports success after skipping unknown content.
This is proven for the reachable metadata, not for every rule in the registry.
After the P1 cross-repository follow-up (§11) the shortened GFBR/MFBR parameter
contents are also rejected with explicit error codes.

## 8. Known limitations / next work

1. **Placement, length-width, alternate-IEI and consistency rules** are not
   implemented; four 0xC9 optional IEs depend on them. This is the next increment.
2. **Conditional-block layouts with presence-pairing conditions** (for example IP
   header compression) are not executable because the condition reads a field
   encoded inside the block; this needs an explicit schema/engine semantics
   decision, not a heuristic.
3. **List termination `next-marker`** (ePCO semantic list boundary) is not
   implemented.
4. **Unknown IEI** is rejected; it is not preserved in
   `unknown_information_elements`. The schema models the collection but Phase B
   keeps the stricter fail-closed behavior.
5. **Direction strings**: the descriptive `direction` value must stay one of the
   documented strings; a new string is treated as unknown so direction-dependent
   rules fail closed.
6. **Security** is out of scope: only plain/unprotected 5GSM messages are accepted,
   and a structurally decoded message is never claimed integrity-verified.
7. **No Provider integration**: no Capability/Callable/output-slot change.

The independent-review P1 limitation (shortened GFBR/MFBR parameter contents) is
closed: the authorized ca-schemas P1 follow-up declares the mandatory metadata and
this engine now rejects the shortened encodings against the new pinned
DescriptorSet. The re-review correction also restores the Release 19 receive
semantics for a complete unit=0 parameter. The encode-side "unit 0 not used for
sending" restriction remains unimplemented (registry v4 has no direction-scoped
value rule) and is recorded as a limitation, not a closed finding. See §11.

## 9. Schema feedback (recorded for ca-schemas)

Findings from implementing the engine against registry v4:

1. **Conditional-block evaluation order (P2).** In
   `R-IPHC-CONFIGURATION-LAYOUT`, the conditional block's gate
   (`R-IPHC-ADDITIONAL-PARAMETERS`) evaluates field presence of
   `additional_context_parameters_container`, which is encoded *inside* the block.
   A wire decoder cannot evaluate the gate before decoding the block, so the rule
   is not executable as written for decoding. Suggested fix: express the gate on
   the wire-visible type octet, or give the engine an explicit "presence-pairing
   decoded together" semantic. Reproduce with `0x66` in 0xC9.
2. **Presence and required length of mandatory value fields (independent review
   P1 — resolved).** `QosFlowBitRate.unit` (8 bits) and `QosFlowBitRate.value`
   (16 bits) are always present in a GFBR/MFBR parameter per TS 24.501 §9.11.4.12,
   but the PR #40 descriptor did not declare it, so shortened parameter contents
   were structurally accepted. The authorized ca-schemas P1 follow-up
   [PR #41](https://github.com/odango-chan/ca-schemas/pull/41) adds
   `presence: NAS_IE_PRESENCE_MANDATORY` to both fields. Its first revision also
   added `value_min: 1` to `unit`; the re-review correction removed that generic
   range because TS 24.501 9.11.4.12 table 9.11.4.12.1 NOTE 2 requires a receiver
   to interpret a received unit 0 as 1 Kbps, and a range used by both directions
   rejected a legal receive parameter. Value 0 stays legal. Schema version and
   registry version are unchanged (no model/wire/rule change; the identity
   side-car pins the bytes). This engine now pins the corrected descriptor and its
   regression tests use it directly. The sender-side unit-0 restriction is not
   expressible in registry v4 metadata; it is recorded as a gap rather than
   hardcoded. See §11.
3. No missing wire metadata was found for the seven implemented IEs; the
   INCOMPLETE Non-3GPP delay-budget rule was not needed and correctly fails closed.

No ca-schemas PR #39/#40 branch was modified; the P1 fix is a separate stacked
Draft PR #41 based on the PR #40 head.

## 10. Reproduction

```bash
# Local (Windows or Linux), from the repository root:
bash scripts/nas-codec/provision-descriptor.sh /tmp/nas_schema.descriptor.pb
CA_NAS_DESCRIPTOR_SET=/tmp/nas_schema.descriptor.pb go test ./protocol/nasengine/ -count=1 -v

# Without the provisioned schema the schema-dependent tests skip:
go test ./protocol/nasengine/ -count=1
```

The `provision-descriptor.sh` script is the only path by which schema bytes reach
the test process; the CI workflow is the authoritative execution record.

## 11. Independent review remediation (2026-12-14) — P1 closed cross-repo

### 11.1 Baseline and scope

- Reviewed head: `dcb45e585a7a6de31360946abf7f6f4c43c90902` (implementation
  `a239c1e156295deab2cb0d70de61da8bd53cf27f`, branch
  `feat/issue-60-nas-codec-engine-phase-b-20261214`, PR #62 OPEN / Draft).
- Independent review:
  [PR #62 comment 7688068889](https://github.com/odango-chan/ca-client-tools/pull/62#issuecomment-7688068889),
  conclusion `CHANGES_REQUIRED`, with two findings: P1 (shortened GFBR/MFBR
  parameter accepted) and P2 (dropped rule-walk error).
- After the review, the owner authorized a **minimal cross-repository follow-up**
  limited to the P1 metadata: a new ca-schemas branch/PR stacked on the PR #40
  branch (PR #39/#40 themselves untouched), plus the corresponding re-pin and
  regression tests in this repository. No Phase C work, no additional NAS message
  or 0xC9 IE, no 5GMM, no Provider/Interface Package/Capability/Callable change, no
  Free5GC NAS dependency, no Python Codec Engine, and no second protocol model.

### 11.2 P1 — cross-repository Schema follow-up (closed)

**Reproducer (before the fix).** `2e0601c97900050160410200`:

| Octets | Meaning |
|---|---|
| `2e 06 01 c9` | valid plain 5GSM header (EPD 0x2E, PSI 6, PTI 1, message type 0xC9) |
| `79 00 05` | Requested QoS flow descriptions (TLV-E), value length 5 |
| `01 60 41` | QFI 1, operation 3, E=1, parameter count 1 |
| `02 00` | parameter id 0x02 (GFBR uplink), contents length 0 |

With the PR #40 descriptor the decode succeeded and returned
`QosFlowBitRate {}` for `gfbr_uplink`; re-encoding it produced
`2e0601c9790006016041020100` (one-octet GFBR content). Root cause: the PR #40
descriptor declared no mandatory presence (and no unit range) for
`QosFlowBitRate.unit`/`value`, so a descriptor-driven decoder correctly treated the
fields as skippable, and `R-LENGTH-QOS-FLOW-PARAMETER-CONTENTS` only measures the
following octets. The engine follows the descriptor and must not invent this with a
GFBR/`0xC9`-specific branch.

**Authorized Schema change — ca-schemas
[PR #41](https://github.com/odango-chan/ca-schemas/pull/41)** (Draft, based on the
PR #40 branch `feat/nas-phase-a-executable-rules-20261211`; PR #39/#40 commit
chains not modified). In `packages/ca/protocol/nas/v1/nas_5gsm_ies.proto`,
`message QosFlowBitRate`, the final state after the re-review correction is:

- `unit`: `presence: NAS_IE_PRESENCE_MANDATORY`, **no** `value_min`
  (table 9.11.4.12.1 marks unit 0 as not used for sending, but NOTE 2 of the
  current Release requires a receiver to interpret a received 0 as 1 Kbps);
- `value`: `presence: NAS_IE_PRESENCE_MANDATORY` (value 0 stays legal; no
  `value_min`).

The parameter contents stay one unit octet plus a two-octet value. No field
number, type, cardinality, bit position, message, rule, readiness or registry
changed. The first P1 follow-up declared the mandatory presence **and**
`value_min: 1`; that generic range is evaluated by the engine on both decode and
encode, so it rejected a complete three-octet receive parameter with unit 0. The
correction removes the range and keeps the mandatory presence that closes the
short-parameter defect.

**Encode/decode split (explicit).** Decode accepts a complete three-octet
parameter with unit 0, preserves the raw `unit=0` in the ProtoBuf message and
leaves the 1 Kbps interpretation to the consumer. Encode-side rejection of unit 0
(the "not used for sending" rule) is **not implemented**: registry v4 has no
direction-scoped value-domain rule and no new rule kind/framework is added for
one field. The engine may therefore emit unit 0; this sender-side conformance gap
is recorded and is not claimed as conformant. Adding a GFBR/Parameter-ID branch
to compensate is forbidden.

**PR base correction (P2 metadata finding).** GitHub reported PR #41's base as
`feat/nas-proto-schema-validation-20261210` (the PR #39 branch) even though the
commits are based on the PR #40 head `ca77838e…`. The base was retargeted to
`feat/nas-phase-a-executable-rules-20261211` (the PR #40 branch) without rewriting
commits, without force-push and without touching PR #39/#40. The PR diff is now the
follow-up delta only (11 files) instead of the whole Phase A.

**Version decision.** Schema version stays `2.1.0` and the rule registry stays
`v4`: the change adds no model element or rule, changes no wire position, the
branch records `schema_version` as validation metadata rather than a released
contract version, and the descriptor identity side-car pins the exact bytes
(precedent: option-metadata correction `4f1c58d`). Registry upgrade and new rule
kinds are explicitly out of scope.

**Generated artifacts (ca-schemas, pinned protoc 37.0).** Descriptor set
164,140 → 164,213 bytes, SHA-256 `fc17a210…f9d3` → `fc032a71…61fa`; descriptor
identity, `nas_5gsm_ies_pb2.py` and the 0xC9 rule-coverage digest regenerated;
`conditional-rules.json` unchanged (no rule change) and verified by `--check`.
Schema gates in ca-schemas: `QosFlowBitRateMandatoryTests` (mandatory presence,
no unit value range, NOTE 2 receive note, value-0 legality, unchanged field shape,
exactly three contiguous content octets) and the two `QosFlowBitRate` entries in
`evidence/spec-bit-expectations.json` (the unit entry has no `value_min`).

**Re-pin in this repository.** The pinned identity is ca-schemas PR #41 content
head `2d31ebd…` with descriptor SHA-256 `fc032a71…61fa`:
`PinnedDescriptorSHA256`, the workflow
`NAS_SCHEMA_COMMIT`/`NAS_DESCRIPTOR_SHA256`, the `provision-descriptor.sh`
defaults and §2 were updated together. The in-memory descriptor-patch tests from
the blocking round were removed; the P1 regression tests now run against the real
pinned DescriptorSet, so there is only one test baseline.

### 11.3 P1 engine regression against the pinned DescriptorSet

`protocol/nasengine/review_remediation_test.go` (exact error-code assertions,
shared DescriptorSet provisioned through `CA_NAS_DESCRIPTOR_SET`):

| Input (QoS flow parameter contents) | Result |
|---|---|
| GFBR uplink length 0 (`2e0601c97900050160410200`, exact review reproducer) | `MISSING_MANDATORY` |
| GFBR uplink unit only (length 1) | `MISSING_MANDATORY` |
| GFBR uplink partial value (length 2) | `TRUNCATED` |
| GFBR uplink one octet too many (length 4) | `TRAILING_OCTETS` |
| MFBR downlink length 0 | `MISSING_MANDATORY` |
| GFBR uplink length 3 with unit 0 / value 0 (`2e0601c97900080160410203000000`) | accepted; derived length 3; raw `unit=0` and `value=0` preserved; 1 Kbps interpretation is a consumer concern; byte-for-byte round trip |
| GFBR uplink length 3 with unit 1 / value 0 | accepted; derived parameter length 3; re-encoded content `02 03 01 00 00`; byte-for-byte round trip |
| Encode a GFBR member with unit 1 / value 0 | accepted; content `02 03 01 00 00` |
| Encode a GFBR member with unit 0 | succeeds and emits `02 03 00 00 00`: no direction-scoped rule exists in registry v4, so the sender-side restriction is a recorded limitation, not a claim |
| OpenAMSM C-oracle vector and CA hand-assembled vector | decode, encode, ProtoBuf serialize/deserialize and byte-for-byte NAS wire round trip all still pass |
| `TestPinnedSchemaDeclaresGFBRMandatoryMetadata` | pins the mandatory presence and the absence of a unit value range, so a future re-pin that reintroduces the bidirectional reject fails loudly |

No message-type or parameter-ID branch was added: the engine change is limited to
the generic P2 rule-walk error propagation; P1 is entirely descriptor-driven.

### 11.4 P2 — dropped nested rule-walk error (closed)

`Schema.ieRules`' `walkLayout` helper previously executed
`_ = walkSteps(rule.ElementLayout.Steps)` and dropped the error from a nested
layout step that references an unregistered or kind-mismatched rule, so
`checkIEExecutable` could accept a partial rule set. `walkLayout` now returns the
error from `walkSteps` and every call site propagates it (element-layout steps,
`(nas_wire).layout_rule_id`, `(nas_ie).value_layout_rule_id`, field
`element_layout_rule_id`). `TestRuleWalkPropagatesUnresolvedNestedRule` injects a
synthetic layout whose conditional block references an unregistered rule and
asserts `INVALID_DESCRIPTOR` naming that rule; it was verified to fail on the
review-head code and to pass after the fix. The pinned DescriptorSet is unaffected.

### 11.5 Changed files

ca-schemas PR #41:

- `packages/ca/protocol/nas/v1/nas_5gsm_ies.proto` (QosFlowBitRate metadata);
- `packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb`,
  `…descriptor.identity.json`, `…rule-coverage-0xc9.json`,
  `…spec-bit-expectations.json`, `conformance.json`, `toolchain.json`,
  `commands.md`;
- `packages/ca/protocol/nas/v1/generated/python/nas_5gsm_ies_pb2.py`;
- `tests/test_nas_proto_schema.py` (QosFlowBitRateMandatoryTests);
- `docs/phase-a-rule-readiness.md` (identity digest).

ca-client-tools PR #62:

- `protocol/nasengine/schema.go` (descriptor pin);
- `.github/workflows/nas-codec-engine.yml` (pinned commit/digest env);
- `scripts/nas-codec/provision-descriptor.sh` (pinned defaults);
- `protocol/nasengine/review_remediation_test.go` (pinned P1 regression tests
  including the received unit=0 positive case and the sender-side limitation
  record, P2 negative test; in-memory patch tests removed);
- `docs/nas-codec-engine-phase-b-20261214.md` (this document).

The re-review correction touched the same set of schema/evidence/test files in
ca-schemas PR #41 and the four pin/test/documentation files in ca-client-tools
PR #62; it did not add a file, a rule, a rule kind, a second schema or an engine
branch.

No wire format, ProtoBuf message definition, exported engine API, Provider
contract, Interface Package, Capability or Callable changed; no Python codec,
wrapper, CLI, HTTP service or cross-language test framework was added.

### 11.6 Verification

ca-schemas (local, Windows 11, Python 3.14.6, protobuf runtime 7.37.0, pinned
protoc 37.0):

```
python scripts/generate_nas_proto.py --protoc <pinned protoc>          # OK
python scripts/generate_nas_proto.py --protoc <pinned protoc> --check  # OK
python scripts/validate_nas_rules.py --check-coverage                  # OK 101/101
python -m unittest tests.test_nas_proto_schema tests.test_nas_spec_fixture tests.test_nas_rule_readiness
# 173 tests OK (skipped=2: the two external-DOCX comparisons were not provisioned in this run)
python -m unittest discover -s tests                                   # 272 tests OK (skipped=8)
python scripts/validate_registry.py                                    # PASS (RESOLUTION/CAPABILITY_CALLABLE NOT_RUN)
python scripts/validate_workflows.py .github/workflows/validate.yml    # OK
```

ca-schemas CI for the corrected content head `2d31ebd`
(`workflow_dispatch` because the PR is based on the PR #40 branch and the
repository `validate.yml` pull_request trigger only targets `main`):
run [49232579686](https://github.com/odango-chan/ca-schemas/actions/runs/49232579686)
**SUCCESS** — `nas-proto-schema` job: pinned official protoc 37.0 with SHA-256
verification, generator/identity/projection drift gate, validator 101/101 and 173
tests (2 external-DOCX skips by design); `registry` job: 272 tests (12 skips) plus
registry/catalog/lock/standardRef/portal gates, with RESOLUTION and
CAPABILITY_CALLABLE reported NOT_RUN (inputs not provisioned). The earlier
first-P1-follow-up head `f1b0281` passed run
[49227082846](https://github.com/odango-chan/ca-schemas/actions/runs/49227082846)
and `be9e731` passed run
[49227720543](https://github.com/odango-chan/ca-schemas/actions/runs/49227720543);
those runs describe the superseded `value_min` state, not the corrected
receive semantics. See §6.3 for the client-tools CI table and PR #62/#41 for the
documentation-head runs.

ca-client-tools (local, Windows 11, Go 1.26.6, pinned descriptor
`fc032a71…61fa`):

```
$Env:GOWORK = 'off'
$Env:CA_NAS_DESCRIPTOR_SET = "<ca-schemas worktree>/packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb"
go test ./protocol/nasengine/ -count=1 -v        # PASS 51 runs (25 tests / 26 subtests), 0 skip
go test -race ./protocol/nasengine/ -count=1     # PASS
go vet ./protocol/nasengine/                     # PASS
gofmt -l protocol/nasengine/                     # empty
go test ./... -count=1                           # PASS
go list -deps ./protocol/nasengine               # no free5gc package
```

CI run ids for both repositories are recorded in §6.4 (correction head), in the
PR comments and in the evidence commits; the content-head runs are distinct from
the evidence-only-head runs and are not conflated.

### 11.7 Python ProtoBuf consumption (one-off local check, not committed)

The ca-schemas PR #41 regenerated `generated/python/nas_5gsm_ies_pb2.py`. A
throwaway local check (no Python code committed, no Python NAS codec/wrapper/CLI)
parsed the engine's standard Protobuf binary with the updated ca-schemas Python
bindings:

- the OpenAMSM vector: 73-byte message with the expected header, one QoS flow
  description (QFI 1, operation 3, E bit set, 4 parameters) and all four
  GFBR/MFBR parameter values (unit 1, values 200/400/500/1000, derived length 3);
- the re-review unit=0 wire `2e0601c97900080160410203000000`: 29-byte message,
  one GFBR uplink parameter with length 3 and raw `unit=0` / `value=0`; the
  re-serialization is byte-identical, so the raw coding is preserved and the
  1 Kbps interpretation is left to the consumer;
- the hand-assembled simple vector also parsed and re-serialized without losing
  field values.

Standard ProtoBuf binary does not promise a canonical field order, so the
OpenAMSM/simple re-serializations are equal after re-parsing but not byte-identical
to the engine bytes; only the unit=0 message happens to be byte-identical. This is
direct evidence for the ProtoBuf contract only; it does not prove Python-side NAS
wire handling.

### 11.8 Answers

- **A. Can illegal GFBR/MFBR parameters be reliably rejected?** Shortened and
  oversized contents are rejected with explicit engine error codes, and a legal
  three-octet parameter with unit 0 is now accepted on receive (per TS 24.501
  9.11.4.12 NOTE 2). The encode side does **not** reject unit 0, because registry
  v4 has no direction-scoped value rule and an engine-only GFBR branch is
  forbidden; that sender-side limitation is recorded, not claimed.
- **B. Does the existing valid 0xC9 two-way loop still pass?** Yes: both golden
  vectors decode, encode byte-for-byte, ProtoBuf-exchange and round-trip.
- **C. Is there still only one authoritative NAS Schema?** Yes. The same
  ca-schemas package changed two field-option metadata values (mandatory presence,
  then no unit value range); there is no second schema or protocol model, and the
  engine keeps only a descriptor pin.
- **D. Can Python consume the Go engine's ProtoBuf binary without a Python Codec
  Engine?** By contract yes, and a one-off local check with the updated ca-schemas
  Python bindings parsed the engine output (including the raw unit=0 coding)
  successfully. This is not a committed cross-language test and does not prove
  Python NAS wire handling.
