# CA NAS Codec Engine — Phase B first vertical slice (DescriptorSet-driven)

**Status:** implemented candidate, Draft PR only. Not merged, not released, not a
published Schema Package. Provider 3.0.0, CA-SL 1.6.0, Compiler /2 and Owner 1.6.0
are unchanged.

**Independent-review remediation (2026-12-14):** P2 (dropped rule-walk error) is
fixed in the engine. P1 (shortened GFBR/MFBR parameter contents) is reproduced and
**blocked on a ca-schemas metadata follow-up**: the pinned DescriptorSet does not
declare the required presence/value metadata, and this repository is not authorized
to modify ca-schemas. See §11 for the reproduction evidence, the minimal Schema
proposal and the test-only proof. The pinned DescriptorSet identity is unchanged
(§2).

- Tracking: [ca-client-tools#60](https://github.com/odango-chan/ca-client-tools/issues/60)
- Schema source: [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39)
  and [ca-schemas#40](https://github.com/odango-chan/ca-schemas/pull/40)
  (OPEN / Draft, unregistered, unpublished, `rights_status=review-required`)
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
| Repository / branch | `odango-chan/ca-schemas`, `feat/nas-phase-a-executable-rules-20261211` |
| Commit | `ca77838eec86ca7e130afec888aa9285a4ed7be6` (ca-schemas PR #40 head) |
| Descriptor artifact | `packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb` |
| Descriptor SHA-256 | `3de8e1eb0182d4294b7fdf9ada8fd2c2cb21e61b70ad15642f11901975d58658` |
| Descriptor size | 164,051 bytes (`--include_imports`, pinned `libprotoc 37.0`) |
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

The independent-review remediation does **not** change this identity. The P1 proof
test (§11.2) builds a **test-only, in-memory** copy of the pinned descriptor with
the proposed ca-schemas metadata added and loads it under its own digest; it is
never used as, or substituted for, the pinned identity or the CI artifact.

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
pinned DescriptorSet SHA-256 `3de8e1eb…8658` (verified locally with SHA-256 before
use; the artifact is not committed).

Commands and results (2026-12-14 remediation head, Windows PowerShell; the CI
workflow runs the equivalent Linux commands):

```
# descriptor: packages/ca/protocol/nas/v1/evidence/nas_schema.descriptor.pb at
# ca77838e…, copied to %TEMP%\nas_schema.descriptor.pb and SHA-256-verified
$Env:GOWORK = 'off'
$Env:CA_NAS_DESCRIPTOR_SET = "$Env:TEMP\nas_schema.descriptor.pb"
go test ./protocol/nasengine/ -count=1 -v        # PASS (24 tests / 28 subtests)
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
| shortened GFBR/MFBR contents (review P1, proposed metadata proof) | `TestProposedGFBRMetadataRejectsShortenedContents` (exact review reproducer + unit-only, truncated, oversized and MFBR cases, exact error codes) |
| pinned DescriptorSet P1 metadata gap is tracked, not silently accepted | `TestPinnedDescriptorGFBRMetadataGapIsTracked` (fails if the pin changes without promoting the regression) |
| legal zero bit-rate value is not rejected (review P1) | `TestProposedGFBRMetadataAcceptsLegalZeroValue` |
| encoder never emits a shortened GFBR parameter (review P1) | `TestProposedGFBRMetadataEncodeRequiresContent` |
| proposed metadata keeps both golden vectors byte-identical | `TestProposedGFBRMetadataKeepsGoldenVectors` |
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
8. **Shortened GFBR/MFBR parameter contents (independent review P1, open /
   blocking).** With the pinned DescriptorSet, decode still accepts a QoS flow
   parameter whose declared contents are shorter than the parameter structure — for
   example GFBR uplink with contents length 0 — because `QosFlowBitRate.unit` and
   `QosFlowBitRate.value` declare no `presence: MANDATORY` and
   `R-LENGTH-QOS-FLOW-PARAMETER-CONTENTS` only measures the following octets. The
   engine follows the descriptor instead of inventing per-IE presence. The same
   missing metadata makes the encoder emit a one-octet GFBR content
   (`02 01 00`) for an empty `QosFlowBitRate` value. Closing this needs the
   ca-schemas metadata change proposed in §11.2; this repository is not authorized
   to modify ca-schemas in this round. §11.2 proves the generic engine rejects the
   invalid encodings once exactly that metadata is present.

## 9. Schema feedback (for ca-schemas, not modified here)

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
   P1 — blocking, open).** Several IE value fields with a normative mandatory
   meaning carry no `presence: MANDATORY`, and no per-discriminator content length,
   so shorter-than-required parameter contents are structurally accepted. Example:
   `QosFlowBitRate.unit` (8 bits) and `QosFlowBitRate.value` (16 bits) are always
   present in a GFBR/MFBR parameter per TS 24.501 §9.11.4.12, but the pinned
   descriptor does not say so; `R-LENGTH-QOS-FLOW-PARAMETER-CONTENTS` just measures
   "following octets". Minimal proposal (exactly what §11.2 proves sufficient):
   - `QosFlowBitRate.unit`: `presence: NAS_IE_PRESENCE_MANDATORY`, and
     `value_min: 1` because table 9.11.4.12.1 states unit coding 0 is not used.
   - `QosFlowBitRate.value`: `presence: NAS_IE_PRESENCE_MANDATORY` (value 0 itself
     stays legal; no `value_min` is proposed).
   No new rule, rule kind or field is needed; the engine already executes
   `presence` and `value_min` generically. Applying it changes the descriptor bytes,
   so the ca-schemas descriptor artifact, SHA-256 pin, `PinnedSchemaVersion` (if the
   Schema version is bumped) and this document must change together — not done here
   because this repository is not authorized to modify ca-schemas in this round.
3. No missing wire metadata was found for the seven implemented IEs; the
   INCOMPLETE Non-3GPP delay-budget rule was not needed and correctly fails closed.

These are reported for independent review; no ca-schemas PR was modified.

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

## 11. Independent review remediation (2026-12-14)

### 11.1 Baseline and scope

- Reviewed head: `dcb45e585a7a6de31360946abf7f6f4c43c90902` (implementation
  `a239c1e156295deab2cb0d70de61da8bd53cf27f`, branch
  `feat/issue-60-nas-codec-engine-phase-b-20261214`, PR #62 OPEN / Draft).
- Independent review:
  [PR #62 comment 7688068889](https://github.com/odango-chan/ca-client-tools/pull/62#issuecomment-7688068889),
  conclusion `CHANGES_REQUIRED`, with two findings: P1 (shortened GFBR/MFBR
  parameter accepted) and P2 (dropped rule-walk error).
- Remediation scope is limited to P1/P2. No Phase C work, no additional NAS
  message, no additional 0xC9 IE, no 5GMM, no Provider/Interface Package/
  Capability/Callable change, no Free5GC NAS dependency, no Python Codec Engine, no
  ca-schemas modification. The pinned DescriptorSet identity is unchanged.

### 11.2 P1 — shortened GFBR/MFBR parameter contents

**Reproducer.** `2e0601c97900050160410200`:

| Octets | Meaning |
|---|---|
| `2e 06 01 c9` | valid plain 5GSM header (EPD 0x2E, PSI 6, PTI 1, message type 0xC9) |
| `79 00 05` | Requested QoS flow descriptions (TLV-E), value length 5 |
| `01 60 41` | QFI 1, operation 3, E=1, parameter count 1 |
| `02 00` | parameter id 0x02 (GFBR uplink), contents length 0 |

**Observed with the pinned DescriptorSet (before any change).** Decode succeeds and
returns a ProtoBuf message containing `QosFlowBitRate {}` for `gfbr_uplink`; the
field is empty because `QosFlowBitRate.unit`/`value` are absent. Re-encoding that
decoded message produces `2e0601c9790006016041020100` (a one-octet GFBR content
`00`), so the encode path is affected by the same gap. This confirms the review's
P1 is real.

**Root cause (descriptor, not interpreter).** The pinned DescriptorSet declares no
`presence` (NasFieldMetadata field 5) and no `value_min_octets`/`value_min`
metadata for `QosFlowBitRate.unit`/`value`; verified by decoding the artifact with
`libprotoc 37.0`. `decodeValueFields` therefore correctly treats both fields as
non-mandatory and skips them when their start bit lies beyond the present value
octets, and `R-LENGTH-QOS-FLOW-PARAMETER-CONTENTS` only measures the following
octets. There is no generic descriptor fact from which the engine could derive
"unit and value are required"; adding a Go-side GFBR/0xC9 check would be exactly
the message-specific logic this design forbids and would duplicate protocol
knowledge outside the Schema.

**Minimal Schema follow-up proposed to ca-schemas** (no new rule, rule kind or
field; the engine already executes both metadata generically):

```proto
message QosFlowBitRate {
  uint32 unit = 1 [(nas) = {
    // ... existing metadata unchanged ...
    presence: NAS_IE_PRESENCE_MANDATORY
    value_min: 1   // table 9.11.4.12.1: unit coding 0 is not used
  }];
  uint32 value = 2 [(nas) = {
    // ... existing metadata unchanged ...
    presence: NAS_IE_PRESENCE_MANDATORY   // value 0 stays legal
  }];
}
```

Applying it changes the descriptor artifact bytes; the ca-schemas artifact digest,
the ca-client-tools SHA-256 pin, the workflow env, this document and (if the Schema
version is bumped) `PinnedSchemaVersion` must be updated together. That is a
separate ca-schemas follow-up and is **not** done here: this repository is not
authorized to modify ca-schemas in this round, and ca-schemas PR #39/#40 are
untouched.

**Test-only proof that the proposal is sufficient.** `proposedGFBRMetadataSchema`
in `review_remediation_test.go` loads the pinned descriptor bytes, adds exactly the
metadata above **in memory**, and reloads it through the real `Load` path under its
own digest (never the pinned identity). Results against that copy of the schema:

| Input | Result |
|---|---|
| P1 reproducer `2e0601c97900050160410200` | `MISSING_MANDATORY` (`QosFlowBitRate` unit starts beyond the content) |
| unit-only GFBR contents (`...020105`) | `MISSING_MANDATORY` |
| truncated 16-bit value (`...020205a0`) | `TRUNCATED` |
| one octet too many (`...02040100c800`) | `TRAILING_OCTETS` |
| MFBR downlink zero-length (`...410500`) | `MISSING_MANDATORY` |
| legal zero value, unit 1 value 0 (`...0203010000`) | decodes and re-encodes byte-for-byte |
| encode with empty/zero unit | `VALUE_RANGE` (`value 0 is below the declared minimum 1`) |
| encode with unit 1 / value 0 | succeeds, GFBR content `02 03 01 00 00` (3 octets) |
| both existing golden vectors | unchanged byte-for-byte Decode → Encode |

This distinguishes field absence from a legal zero value: `unit` 0 is rejected
because table 9.11.4.12.1 does not use it, while `value` 0 is legal and is encoded,
not omitted. No message- or IE-specific branch is added to the engine.

`TestPinnedDescriptorGFBRMetadataGapIsTracked` pins the current blocked state: it
asserts the pinned DescriptorSet still omits the metadata and that the engine still
accepts the review reproducer, and it fails deliberately once a re-pinned descriptor
declares the metadata, so the shortened-content regression must then be promoted to
the pinned identity and this remediation record updated rather than silently
dropped.

**Status: blocking / open.** P1 cannot be closed against the pinned DescriptorSet
without either a ca-schemas metadata change (not authorized in this round) or
message-specific hardcoding (forbidden). The review's alternative — record a small
separate Schema follow-up — is this section plus the PR #62 comment.

### 11.3 P2 — dropped nested rule-walk error

`Schema.ieRules` builds the reachable rule cache for an IE value structure. Its
`walkLayout` helper executed `_ = walkSteps(rule.ElementLayout.Steps)` and dropped
any error from a nested layout step that references an unregistered or
kind-mismatched rule. `checkIEExecutable` could then accept a partial rule set, so
an unexecutable nested rule could escape the pre-validation fail-closed gate.

Fix: `walkLayout` now returns the error from `walkSteps`, and every call site
(element-layout steps, `(nas_wire).layout_rule_id`, `(nas_ie).value_layout_rule_id`,
field `element_layout_rule_id`) propagates it. No rule interpreter redesign and no
change to valid DescriptorSets; the pinned descriptor still loads and all positive
tests pass.

Evidence: `TestRuleWalkPropagatesUnresolvedNestedRule` injects a synthetic
element-layout rule whose conditional block references
`R-TEST-RULE-THAT-DOES-NOT-EXIST` and asserts `ieRules` returns
`INVALID_DESCRIPTOR` naming that rule. Verified to fail with the pre-fix
`message.go` (`ieRules accepted a nested rule reference that does not resolve`) and
to pass after the fix. The test is synthetic in-memory rule injection only; the
pinned descriptor is not modified.

### 11.4 Changed files

| File | Change |
|---|---|
| `protocol/nasengine/message.go` | `ieRules().walkLayout` returns and propagates nested rule-reference errors |
| `protocol/nasengine/review_remediation_test.go` | P2 negative test; P1 test-only metadata proof, legal-zero, encode and golden-vector regression tests |
| `docs/nas-codec-engine-phase-b-20261214.md` | this remediation record and Schema follow-up proposal |

No wire format, ProtoBuf message definition, public API, Provider contract or
Schema identity changed.

### 11.5 Local verification

Windows 11, Go 1.26.6, pinned DescriptorSet SHA-256
`3de8e1eb0182d4294b7fdf9ada8fd2c2cb21e61b70ad15642f11901975d58658` (unchanged):

```
$Env:GOWORK = 'off'
$Env:CA_NAS_DESCRIPTOR_SET = "$Env:TEMP\nas_schema.descriptor.pb"
go test ./protocol/nasengine/ -count=1 -v        # PASS 24 tests / 28 subtests, 0 skip
go test -race ./protocol/nasengine/ -count=1     # PASS
go vet ./protocol/nasengine/                     # PASS
gofmt -l protocol/nasengine/                     # empty
go test ./... -count=1                           # PASS
```

CI for the final remediation code head
`3dd6d6da6c9c8f94fdad9d9dc08dfdc11a4e4035`: NAS Codec Engine run
[49221122591](https://github.com/odango-chan/ca-client-tools/actions/runs/49221122591)
SUCCESS (52 runs, 0 skips) and Go CI run
[49221122456](https://github.com/odango-chan/ca-client-tools/actions/runs/49221122456)
SUCCESS (Linux + Windows); see §6.2, which also records the earlier remediation
code-head runs. CI run ids for the documentation-only head that records them are in
the PR #62 comment, keeping them distinct from the code-head run.

### 11.6 Round-2 integration check

A second, integration-focused check re-verified the whole delivered slice against
the final head after the remediation commits:

| Item | Result |
|---|---|
| Schema identity | ca-schemas commit `ca77838e…`; descriptor artifact SHA-256 measured `3de8e1eb…8658`; `PinnedDescriptorSHA256`, `PinnedSchemaVersion` (`2.1.0`), `PinnedRulesRegistryVersion` (`4`), the workflow env and the provision-script defaults all agree |
| DescriptorSet | unchanged; the CI and local runs use the same verified artifact |
| Go Codec Engine | diff vs the review head is limited to `message.go` (unexported rule-walk error propagation), the new test file and this document; no exported API, Provider, workflow, script, contract or `cmd`/`internal` change |
| Golden vectors | OpenAMSM C-oracle and the CA hand-assembled vector both decode, encode byte-for-byte, ProtoBuf-serialize/deserialize and round-trip |
| ProtoBuf Binary | the engine's ProtoBuf binary is standard ProtoBuf (see the Python consumption check below), not a private framing |
| Negative tests | P1 shortened-content proof cases and P2 rule-walk propagation case all pass and are proven to distinguish the pre-fix behaviour (P2 fails on the review-head code) |
| CI | final head runs are green (NAS Codec Engine and Go CI Linux + Windows); see §6.2 and the PR #62 comment |
| Documentation | test counts, error codes and file lists in this document were cross-checked against the executed runs; the earlier implementation-head count claim was corrected to 39 test runs (18 tests / 21 subtests) |

**Python ProtoBuf consumption (one-off local check, not committed).** The goal asks
only whether the Go side introduces a private format that would block Python
consumption, and explicitly asks not to add a Python project, wrapper, CLI, service
or cross-language test framework. A throwaway local check therefore did exactly
that: the engine decoded the OpenAMSM vector and wrote its standard Protobuf binary
(73 bytes) to a temporary file; the existing `ca-schemas`
`packages/ca/protocol/nas/v1/generated/python` bindings
(`nas_5gsm_pb2.PduSessionModificationRequest`) parsed it and reported the expected
header (`EPD=0x2E`, PSI=6, PTI=1, message type `0xC9`), one QoS flow description
(QFI 1, operation 3, E bit set, 4 parameters) and all four GFBR/MFBR parameter
values (unit 1, values 200/400/500/1000, derived length 3); Python re-serialized
the message back to the same 73 bytes and re-parsed it successfully. Nothing was
added to the repository for this check and no Python NAS wire codec was used. This
demonstrates the documented ProtoBuf contract is consumable by the existing Python
bindings; it is not a committed cross-language test and does not prove any
Python-side NAS wire handling.

### 11.7 Answers

- **A. Can illegal GFBR/MFBR parameters be reliably rejected?** Not yet against the
  pinned DescriptorSet. The gap is descriptor metadata, not interpreter logic; the
  proposed two-field metadata change is proven sufficient by the test-only copy.
  Closing it requires the ca-schemas follow-up and a new verified pin.
- **B. Does the existing valid 0xC9 two-way loop still pass?** Yes: both golden
  vectors decode, encode byte-for-byte, ProtoBuf-exchange and round-trip, including
  under the proposed metadata copy.
- **C. Is there still only one authoritative NAS Schema?** Yes. No second protocol
  model or message-specific parser was added; the test-only patched descriptor is a
  proposed Schema change expressed with the existing metadata vocabulary and is
  never used as a runtime identity.
- **D. Can Python consume the Go engine's ProtoBuf binary without a Python Codec
  Engine?** Design-wise yes: the engine returns standard `dynamicpb` ProtoBuf
  messages whose serialization relies on the same `ca.protocol.nas.v1` message
  descriptors that ca-schemas generates Python bindings for; the contract is the
  ProtoBuf binary plus the pinned descriptor identity. A one-off local check (§11.6)
  confirmed that the existing ca-schemas Python bindings parse the engine's Protobuf
  binary with the expected field values. That check is not a committed
  cross-language test framework, and it does not prove Python-side NAS wire handling
  or a Python codec; it is direct evidence for ProtoBuf-contract consumption only.
