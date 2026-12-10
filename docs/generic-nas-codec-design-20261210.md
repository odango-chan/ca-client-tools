# Generic 5GS NAS Codec and portable YAML output

**Status:** Design correction / proposed target, 2026-12-10  
**Tracking:** [ca-client-tools#60](https://github.com/odango-chan/ca-client-tools/issues/60)  
**Central goal:** [ca-agent-next#197](https://github.com/odango-chan/ca-agent-next/issues/197)  
**Current first-stage implementation:** [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55), [PR #57](https://github.com/odango-chan/ca-client-tools/pull/57), Provider 3.0.0

## 1. Decision

The product target is **one generic 5GS NAS Codec**, not a PDU Session lifecycle parser.

It must decode every 5GMM and 5GSM message type that the pinned Free5GC NAS implementation actually dispatches. It must expose the decoded protocol message as a portable, versioned **NAS YAML document**. The Codec must not reshape the protocol into a business-specific projection to suit the current Skill, Owner, or Compiler.

The current Provider 3.0.0 implementation remains a valid first-stage slice. It is not retroactively redefined as generic NAS.

## 2. Scope and precise support claim

The pinned implementation is `github.com/free5gc/nas v1.3.1`.

In that exact source version:

- `message.ParseGMM` has 33 message-type dispatch cases.
- `message.ParseGSM` has 20 message-type dispatch cases.
- `message.Parse` selects the 5GMM / 5GSM parser using the NAS protocol discriminator and accepts an optional `*SecCtx`.

Therefore, the source-level dispatch inventory is **53 5GS NAS message types** (33 5GMM + 20 5GSM).

This number is not a claim that every IE in every message is fully implemented, that every message is independently qualified by CA, or that Free5GC is fully conformant to every clause of TS 24.501. Message dispatch, IE decoding, complete consumption, semantic qualification, and re-encode fidelity are separate evidence dimensions.

The generic boundary is 5GS NAS (5GMM + 5GSM). It does not imply EPS NAS support.

### Current first-stage slice

The merged and published Provider 3.0.0 surface currently contains:

- `protocol.nas.5gsm.decode`: 12 PDU Session lifecycle messages (C1/C2/C3, C9/CA/CB/CC/CD, D1/D2/D3/D4).
- `protocol.ngap.n2-sm-transfer.decode`: six N2 SM Transfer roots.

This is tracked by #55 and is a first-stage consumer-focused slice. The future generic NAS target is tracked by #60. N2 remains a separate Codec family; it is not folded into NAS.

## 3. Normative source and Schema provenance

### 3.1 NAS protocol source

3GPP TS 24.501 is the normative source for 5GS NAS message formats, headers, information elements, values, and protocol semantics.

Free5GC NAS v1.3.1 is the pinned executable parser/encoder implementation baseline. It is not the normative authority and its current Go structs do not, by themselves, prove complete TS 24.501 conformance.

### 3.2 SBI Schema is not the NAS message model

The archived 3GPP OpenAPI YAML such as TS 29.502 defines SBI operations and how an N1 NAS payload is carried (for example `binaryDataN1SmMessage` with media type `application/vnd.3gpp.5gnas`). It defines the transport/container contract, not the internal fields and IEs of the NAS message.

The historical `ca-schemas` TS 29.502 package therefore does not constitute a machine-readable TS 24.501 NAS message model. Do not infer a NAS IE schema from the SBI multipart property.

Do not claim that 3GPP published an official NAS YAML unless an exact official artifact is identified and verified. The normative 3GPP source remains TS 24.501.

### 3.3 Reusable machine-readable model

The portable YAML document must use protocol-level names and structures traceable to TS 24.501, with implementation coverage traceable to Free5GC v1.3.1.

Preferred ownership is a shared, versioned CA-maintained NAS model in `ca-schemas`, with explicit provenance to TS 24.501 and the relevant Free5GC baseline. It must be marked CA-maintained / derived, not 3GPP-published. The exact package layout, release mapping, and generation/validation workflow are design deliverables of #60; do not create a second manually maintained field catalogue inside `ca-client-tools`.

## 4. Portable YAML output

The primary decoded protocol payload is a YAML document. It is not the current business-oriented `projection` and must not acquire a consumer-specific `bindingView`.

Illustrative shape only (not a frozen field schema):

```yaml
nas:
  protocolDiscriminator: 5GSM
  messageType:
    code: 0xC9
    name: PDU_SESSION_MODIFICATION_REQUEST
  header:
    pduSessionIdentity: 5
    procedureTransactionIdentity: 2
  ies:
    # Protocol-defined information elements, using TS 24.501 names
    # and typed values. Repeated IEs remain ordered collections.
    requestedQosFlowDescriptions: []

decode:
  status: SUCCESS
  integrity: NOT_APPLICABLE
  diagnostics: []

provenance:
  specification: 3GPP TS 24.501
  implementation:
    module: github.com/free5gc/nas
    version: v1.3.1
```

The example is schematic. Exact field names, message identities, IE representation, optionality, list ordering, integer precision, enum codes, and model version must be derived and verified against TS 24.501 and the pinned implementation before freezing.

The document must:

- represent message identity, protocol header, and every IE that the upstream decoder actually exposes;
- preserve numeric values and enum codes without business conversion;
- represent optional fields and repeated/list IEs without flattening or truncation;
- distinguish fully decoded, partial, unsupported, unknown, and malformed content;
- report security verification separately from syntactic parsing;
- report whether re-encoding is eligible and whether byte equality was verified;
- include model and implementation provenance.

The Provider's existing framed transport may carry a YAML document as a typed payload (or a YAML artifact reference). A thin transport envelope may carry format/model identity, decode status, diagnostics, and artifact metadata. It must not redefine NAS fields in a second business-oriented JSON structure.

The exact envelope and Host artifact-channel binding remain to be designed. Do not change the published Provider wire protocol v2 or Provider 3.0.0 package as part of this design-only correction.

## 5. No business projection in the Codec

The generic NAS document must not contain:

- Skill-specific fields such as `qualifiedForModify`;
- consumer-specific `bindingView.modify/release/create` aliases;
- Owner callable argument names or Owner-specific string conversions;
- business lifecycle decisions or authorization conclusions;
- assumptions that a particular message is relevant to the current PDU Session Skill.

A legal NAS message remains a legal decode result even when the current Skill cannot act on it. For example, QoS Flow operation CREATE (1), DELETE (2), and MODIFY (3) are protocol facts; whether a particular Skill supports one is a Skill/business predicate.

Codec parse availability, IE coverage, protocol qualification, business eligibility, and Owner authorization must remain separate.

## 6. Security behavior

Free5GC `message.Parse(b, secCtx)` supports protected 5GMM processing when a valid security context is supplied. Its nil-context path may still attempt plaintext parsing while returning a MAC failure. Such a result must never be represented as integrity-verified or treated as trusted business input.

The API also documents that Parse is not safe for concurrent use when calls share a receive COUNT. Calls sharing a security context must be serialized or safely isolated.

This target includes reporting the parsing and verification state for protected messages when the required context is supplied. It does not add NAS key management, security-context negotiation, or a separate NAS Security Service. Do not silently treat missing context as successful security verification.

## 7. Wire preservation and re-encoding

The exact original N1 bytes remain owned by the Host Artifact Store. The YAML document is a semantic decoded representation, not a replacement for the original wire payload.

A successful parse does not imply lossless re-encoding. The Codec must report re-encode eligibility and byte-equality evidence separately. When Free5GC normalizes or loses information (including known ePCO cases), preserve and forward the original bytes; never substitute a reconstructed message.

Unknown or unsupported IE handling must be explicit. If the upstream parser cannot determine an unknown IE's framing or value, the output must say so and retain the original artifact reference; it must not invent decoded fields.

## 8. Implementation direction

- Use the Free5GC generic `message.Parse` entry point where its security-context contract is satisfied; otherwise use the appropriate explicit parser path with an explicit reason.
- Remove the current 12-message lifecycle allowlist as the generic Decode admission gate.
- Do not build a second handwritten parser or per-message business projection table.
- Define one deterministic serializer from the Free5GC typed message/IE values to the portable NAS YAML model. Any field mapping must be generated or maintained from the shared model and verified by conformance tests, not separately handwritten for each Skill.
- Keep trusted Encode helpers internal to Go callers unless a separately authorized public contract is designed.
- Keep N2 SM Transfer and complete NGAP PDU work separate.

## 9. Acceptance matrix

1. Inventory all 33 GMM and 20 GSM dispatch cases from the exact pinned Free5GC source. Record message code, message identity, Go type, protocol family, and verified TS 24.501 reference.
2. For each message, record parser dispatch, mandatory IE coverage, optional IE coverage, IEToDo / partial behavior, unknown IE behavior, and independent vector availability.
3. Test all available upstream message vectors, plus CA-owned vectors for the current lifecycle path. Do not equate a parser switch case with full IE coverage.
4. Test plain GMM/GSM, malformed and truncated inputs, unknown EPD/message/IE, partial parse, and protected GMM with valid / missing / invalid security context.
5. Test security-context concurrency / receive COUNT serialization.
6. Test deterministic YAML output, schema/model validation, stable ordering, exact integer and enum representation, and round-trip / re-encode fidelity where applicable.
7. Test that every dispatched message is accepted by the generic Decode route even if it is outside the current Skill's business scope.
8. Keep per-message and per-IE qualification honest. Unsupported or unqualified content must not be mislabeled as fully decoded.
9. Keep the original N1 bytes intact through Host ingress, artifact storage, forwarding and replay.
10. Keep the published Provider 3.0.0, CA-SL 1.6.0, Compiler /2, and Owner 1.6.0 immutable. Any public Tool/output change ships as a new breaking Interface Package version after a separate design and release gate.

## 10. Consumer integration boundary

The current CA-SL 1.6.0 / Compiler /2 path cannot address arbitrary array elements through SourcePath and does not provide general YAML parsing. That limitation must not cause the Codec to flatten or duplicate protocol fields for one Skill.

The consumer path from portable NAS YAML to Skill predicates / Owner arguments is a separate design problem. Revisit [ca-agent-next#223](https://github.com/odango-chan/ca-agent-next/issues/223) against this contract. Keep #222 product Predicate execution, #225 Modify/Release ingress, and frozen CA-SL / Compiler / Owner contracts independent.

## 11. Explicit non-claims

- The 53 parser dispatch cases do not prove complete TS 24.501 conformance.
- No claim is made that every IE in those messages is currently decoded by Free5GC.
- No claim is made that a protected NAS message is trusted without successful security verification.
- No full NGAP PDU support is implied.
- No Runtime, Host, Compiler, CA-SL, Owner, or upstream implementation is authorized by this document.
