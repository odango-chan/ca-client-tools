# CA NAS Codec Engine — Phase B first vertical slice (DescriptorSet-driven)

**Status:** implemented candidate, Draft PR only. Not merged, not released, not a
published Schema Package. Provider 3.0.0, CA-SL 1.6.0, Compiler /2 and Owner 1.6.0
are unchanged.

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
pinned DescriptorSet SHA-256 `3de8e1eb…8658`.

Commands and results:

```
$ CA_NAS_DESCRIPTOR_SET=... go test ./protocol/nasengine/ -count=1 -v
PASS  (25 tests / 39 subtests; 0 failures)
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
| wire primitives | `wire_test.go` (bit coordinates, framing, bounds) |
| no Free5GC NAS runtime | CI step `go list -deps ./protocol/nasengine` |

### 6.1 CI evidence for the implementation head

Code head `a239c1e156295deab2cb0d70de61da8bd53cf27f` (branch
`feat/issue-60-nas-codec-engine-phase-b-20261214`, Draft PR ca-client-tools#62):

| Workflow | Run | Result |
|---|---|---|
| NAS Codec Engine (DescriptorSet-driven) | [49209349532](https://github.com/odango-chan/ca-client-tools/actions/runs/49209349532) | **SUCCESS**: pinned descriptor fetched + SHA-256 verified, 25 tests / 39 subtests PASS, no Free5GC package in the engine dependency graph, vet + gofmt, race PASS |
| Go CI (repository default) | [49209349413](https://github.com/odango-chan/ca-client-tools/actions/runs/49209349413) | **SUCCESS**: `linux` and `windows` jobs both green |

The CI run and the local run are reported as distinct facts. The evidence commit
that records these run ids is documentation-only; its own CI run is recorded in the
PR and the author self-review comment, not silently conflated with the
implementation-head run above.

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
2. **Presence of mandatory value fields (P3).** Several IE value fields with a
   normative mandatory meaning (for example `QosFlowBitRate.unit`/`value`) carry no
   `presence: MANDATORY`, so a zero-length parameter contents is structurally
   accepted. The engine follows the descriptor rather than inventing presence; a
   schema-side presence classification would make the check executable.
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
