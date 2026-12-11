# Generic 5GS NAS Codec with authoritative ProtoBuf Schema and binary exchange

**Status:** Design correction / proposed target, 2026-12-11  
**Tracking:** [ca-client-tools#60](https://github.com/odango-chan/ca-client-tools/issues/60)  
**Central goal:** [ca-agent-next#197](https://github.com/odango-chan/ca-agent-next/issues/197)  
**Current first-stage implementation:** [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55), [PR #57](https://github.com/odango-chan/ca-client-tools/pull/57), Provider 3.0.0  
**ProtoBuf Schema technical validation:** [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39)

## 1. Decision

The product target is **one generic 5GS NAS Codec**, not a PDU Session lifecycle-only parser.

The single authoritative NAS message Schema is **ProtoBuf**:

- .proto declarations define typed 5GMM / 5GSM message and IE structures.
- NAS Custom Options attach the protocol wire facts that ProtoBuf alone cannot express: IEI, format, presence, order, length rules, bit coordinates, conditional rules, discriminators and normative references.
- protoc compiles the declarations and options into a FileDescriptorSet. The DescriptorSet is the machine-readable input for generators, validators and schema-driven tooling.
- The shared source of truth belongs in ca-schemas. Do not create a YAML NAS Schema or a second manually maintained NAS IR.

The machine-readable decoded message exchanged between components is a generated typed **ProtoBuf Message serialized as ProtoBuf binary**. JSON/YAML are optional derived inspection/export views only; they are not the NAS Schema and are not the machine exchange contract.

The existing pinned Free5GC NAS Codec remains the parser/encoder implementation baseline. A deterministic adapter maps Free5GC's typed Go parse result into the generated ProtoBuf message types. Free5GC Go structs are implementation types, not a second published Schema.

**Important distinction:** ProtoBuf serialization (proto.Marshal) creates the inter-component ProtoBuf representation. It does not create or encode a 3GPP NAS wire PDU. NAS wire encoding remains the responsibility of the NAS Codec / NAS encoder.

The current Provider 3.0.0 implementation remains a valid first-stage slice. It is not retroactively redefined as generic NAS and must not be modified by this design-only correction.

## 2. Scope and precise support claim

The pinned implementation is github.com/free5gc/nas v1.3.1.

In that exact source version:

- message.ParseGMM has 33 message-type dispatch cases.
- message.ParseGSM has 20 message-type dispatch cases.
- message.Parse selects the 5GMM / 5GSM parser using the NAS protocol discriminator and accepts an optional *SecCtx.

Therefore, the source-level dispatch inventory is **53 5GS NAS message types** (33 5GMM + 20 5GSM).

This number is not a claim that every IE in every message is fully implemented, that every message is independently qualified by CA, or that Free5GC is fully conformant to every clause of TS 24.501. Message dispatch, IE decoding, complete consumption, semantic qualification, and NAS re-encode fidelity are separate evidence dimensions.

The generic boundary is 5GS NAS (5GMM + 5GSM). It does not imply EPS NAS support.

### Current first-stage slice

The merged and published Provider 3.0.0 surface currently contains:

- protocol.nas.5gsm.decode: 12 PDU Session lifecycle messages (C1/C2/C3, C9/CA/CB/CC/CD, D1/D2/D3/D4).
- protocol.ngap.n2-sm-transfer.decode: six N2 SM Transfer roots.

This is tracked by #55 and is a first-stage consumer-focused slice. The future generic NAS target is tracked by #60. N2 remains a separate Codec family; it is not folded into NAS.

## 3. Normative source, Schema ownership and provenance

### 3.1 NAS protocol source

3GPP TS 24.501 is the normative source for 5GS NAS message formats, headers, information elements, values and protocol semantics.

Free5GC NAS v1.3.1 is the pinned executable parser/encoder implementation baseline. It is not the normative authority and its current Go structs do not, by themselves, prove complete TS 24.501 conformance.

### 3.2 SBI OpenAPI is not the NAS message Schema

The 3GPP TS 29.502 OpenAPI YAML defines SBI operations and how an N1 NAS payload is carried (for example binaryDataN1SmMessage with media type application/vnd.3gpp.5gnas). It defines the SBI transport/container contract, not the internal fields and IEs of the NAS message.

The historical ca-schemas TS 29.502 OpenAPI package therefore does not constitute a machine-readable TS 24.501 NAS message model. Do not infer a NAS IE Schema from the SBI multipart property.

### 3.3 Authoritative ProtoBuf Schema

- ca-schemas owns the shared NAS .proto definitions, NAS Custom Options and generated DescriptorSet.
- The ProtoBuf schema must describe the protocol-level message and IE structures. Custom Options carry NAS wire metadata and normative references; they do not implement parsing or encoding behavior by themselves.
- The DescriptorSet is the single machine-readable input for code generation, validation and descriptor-driven tooling. Do not introduce a parallel YAML field catalogue or private handwritten IR in ca-client-tools.
- Generate language bindings (including Go and Python) from the same ProtoBuf source. Do not manually maintain language-specific public message structs as competing schemas.
- Any generated-code packaging / registry support must be handled by the separate ca-schemas registry and rights gates. Do not assume that a PR branch is already a released dependency.

**Current evidence boundary:** [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39) technically validates ProtoBuf + Custom Options + DescriptorSet using PDU Session Modification Request (0xC9) against TS 24.501 V19.6.2. Its technical verification is PASS, but the PR remains OPEN / Draft, the package is unregistered and unpublished, and rights_status=review-required. This does not authorize registration, publication, redistribution or dependency on a released package. Broader 5GMM / 5GSM message coverage is not yet complete.

## 4. ProtoBuf message model and exchange contract

### 4.1 Message Schema

The ProtoBuf package must define:

- reusable shared NAS value-part / IE messages;
- typed message definitions for the supported 5GMM and 5GSM message types;
- the NAS Custom Options needed to express each message's wire layout and normative source;
- explicit representations for unknown / unsupported IE data where framing and preservation are possible;
- a stable top-level NAS envelope (for example, a NasPdu message with a typed oneof message payload) so consumers can deserialize a stream without guessing the concrete message type.

A decode-result wrapper may carry the typed NAS message together with decode status, integrity-verification status, diagnostics and schema/implementation provenance. Keep these as explicit protocol/decode metadata; do not add Skill, Owner or business authorization fields.

The exact envelope layout, ABI and field numbers must be designed against the complete message inventory and independently reviewed before being frozen. Do not guess or prematurely freeze field numbers from the single-message PR #39 sample.

### 4.2 ProtoBuf binary is the machine exchange format

The primary decoded payload is the serialized ProtoBuf message (or decode-result wrapper) produced from the authoritative .proto definitions.

Consumers use generated language bindings or the matching DescriptorSet to deserialize the bytes. The exchange must carry enough trusted metadata to identify the Schema package / version, the exact DescriptorSet (SHA-256 digest), and the concrete message type. Schema identity and version must not be inferred from a display name or from the current Skill.

Do not use YAML or JSON as a second canonical representation. A JSON or YAML view may be generated from the ProtoBuf message for logs, debugging, documentation or operator inspection, but:
- it is derived from the ProtoBuf message;
- it is not independently authored or versioned as a NAS field Schema;
- it is not the input to the generic Codec or the normative consumer contract;
- it must not lose unknown fields, integer precision, enum codes, presence or repeated-element ordering when used as a diagnostic view.

### 4.3 Provider and Host transport

The existing Provider v2 JSON/NDJSON protocol remains the control/framing protocol. Do not embed ProtoBuf bytes as Base64 in a JSON frame.

Use the existing Host Artifact Store binary channel for the serialized ProtoBuf output and return an opaque artifact reference in the Provider response. The response metadata must identify the payload format, Schema identity/version, DescriptorSet SHA-256 digest and decode result status. The exact metadata fields and artifact media-type binding are part of the #60 design and must align with the existing Host artifact contract.

This is a use of the existing binary artifact channel, not a new Provider protocol. It does not change the published Provider 3.0.0 Interface Package or its frozen contracts. Any future public Tool/output contract change requires a separate design and release gate.

### 4.4 ProtoBuf bytes are not NAS wire bytes

There are two different binary artifacts:

1. **Original NAS wire bytes**: the exact N1 bytes received from the NF/UE. These remain preserved by the Host Artifact Store and are used for replay / forwarding.
2. **Decoded ProtoBuf bytes**: the typed semantic representation of the parsed NAS message, serialized according to the CA ProtoBuf Schema. These are for inter-component exchange.

Never send decoded ProtoBuf bytes to an NF as application/vnd.3gpp.5gnas. Never replace the original N1 bytes with a reconstructed NAS PDU merely because ProtoBuf serialization succeeded.

For an Encode path, a ProtoBuf message must first be interpreted by the NAS Codec / NAS encoder to produce actual 3GPP NAS wire bytes. proto.Marshal is not that encoder. Re-encode eligibility and byte-equality evidence remain separate from ProtoBuf round-trip success.

## 5. Free5GC Codec integration

- Retain the pinned Free5GC NAS v1.3.1 parser/encoder as the current implementation baseline; do not write a second handwritten NAS parser.
- Parse the original N1 bytes using the appropriate Free5GC entry point and security-context contract.
- Map the typed Free5GC Go result into the generated ProtoBuf message types using a deterministic adapter.
- The mapping must be checked against the ProtoBuf DescriptorSet and the per-message / per-IE coverage matrix. It must not become a separate hand-maintained protocol catalogue or a Skill-specific projection table.
- Where the Free5GC parser does not expose a field, report it as unsupported / partial / unknown according to evidence. Do not fabricate a ProtoBuf value.
- If a source parser loses or normalizes wire information, retain the original N1 bytes and mark re-encode fidelity accordingly.

The first delivery is a correct, testable mapping for the schema messages that are actually defined and supported. Do not claim all 53 message types are fully decoded merely because Free5GC has a switch case for each.

## 6. No business projection in the Codec

The ProtoBuf NAS message model must not contain:

- Skill-specific fields such as qualifiedForModify;
- consumer-specific bindingView.modify/release/create aliases;
- Owner callable argument names or Owner-specific string conversions;
- business lifecycle decisions or authorization conclusions;
- assumptions that a particular message is relevant to the current PDU Session Skill.

A legal NAS message remains a legal decode result even when the current Skill cannot act on it. QoS Flow operation CREATE (1), DELETE (2) and MODIFY (3) are protocol facts; whether a particular Skill supports one is a Skill/business predicate.

Codec parse availability, IE coverage, protocol qualification, business eligibility and Owner authorization must remain separate.

## 7. Security behavior

Free5GC message.Parse(b, secCtx) supports protected 5GMM processing when a valid security context is supplied. Its nil-context path may still attempt plaintext parsing while returning a MAC failure. Such a result must never be represented as integrity-verified or treated as trusted business input.

The API also documents that Parse is not safe for concurrent use when calls share a receive COUNT. Calls sharing a security context must be serialized or safely isolated.

This target includes reporting parsing and verification state for protected messages when the required context is supplied. It does not add NAS key management, security-context negotiation or a separate NAS Security Service. Do not silently treat missing context as successful security verification.

## 8. Wire preservation and re-encoding

The exact original N1 bytes remain owned by the Host Artifact Store. The decoded ProtoBuf message is a semantic representation, not a replacement for the original wire payload.

A successful parse or ProtoBuf round trip does not imply lossless NAS re-encoding. The Codec must report re-encode eligibility and byte-equality evidence separately. When Free5GC normalizes or loses information (including known ePCO cases), preserve and forward the original bytes; never substitute a reconstructed message.

Unknown or unsupported IE handling must be explicit. If the upstream parser cannot determine an unknown IE's framing or value, the output must say so and retain the original artifact reference; it must not invent decoded fields.

## 9. Acceptance matrix

1. Inventory all 33 GMM and 20 GSM dispatch cases from the exact pinned Free5GC source. Record message code, message identity, Go type, protocol family, and verified TS 24.501 reference.
2. Define ProtoBuf message schemas for the supported 5GMM / 5GSM messages, with complete typed Custom Options and DescriptorSet metadata. Keep the message/IE inventory traceable to TS 24.501.
3. Define the stable top-level ProtoBuf envelope / typed message union and decode-result metadata; independently review the ABI and field-number policy before freezing.
4. For each message, record parser dispatch, mandatory IE coverage, optional IE coverage, IEToDo / partial behavior, unknown IE behavior and independent vector availability.
5. Implement deterministic Free5GC Go result → generated ProtoBuf Message mapping. Validate the mapped message against the DescriptorSet; do not add a parallel YAML model or hand-maintained IR.
6. Generate Go and Python bindings from the same .proto source. Test ProtoBuf serialization/deserialization and cross-language interoperability against the same golden messages.
7. Test Provider delivery of ProtoBuf bytes through the existing Host Artifact Store channel, with explicit format and Schema identity/version metadata; keep JSON/NDJSON as control framing only.
8. Test all available upstream message vectors plus CA-owned vectors for qualified paths. Test plain GMM/GSM, malformed/truncated inputs, unknown EPD/message/IE, partial parse and protected GMM with valid / missing / invalid security context.
9. Test security-context concurrency / receive COUNT serialization.
10. Preserve original N1 bytes through Host ingress, artifact storage, forwarding and replay. Test NAS re-encode fidelity separately from ProtoBuf serialization round trips.
11. Keep per-message and per-IE qualification honest. Unsupported or unqualified content must not be mislabeled as fully decoded.
12. Keep the published Provider 3.0.0, CA-SL 1.6.0, Compiler /2 and Owner 1.6.0 immutable. Any public Tool/output change ships as a new breaking Interface Package version after a separate design and release gate.

## 10. Consumer integration boundary

The consumer path from ProtoBuf messages to Skill predicates / Owner arguments is a separate design problem. Consumers should use generated ProtoBuf types or the matching DescriptorSet; they must not force the Codec to flatten or duplicate protocol fields for one Skill.

Revisit [ca-agent-next#223](https://github.com/odango-chan/ca-agent-next/issues/223) against this ProtoBuf-first contract. Keep #222 product Predicate execution, #225 Modify/Release ingress, and frozen CA-SL / Compiler / Owner contracts independent. Any required projection belongs in a separately owned consumer adapter, not in the NAS Schema or Codec output.

## 11. Explicit non-claims and governance

- The 53 parser dispatch cases do not prove complete TS 24.501 conformance.
- No claim is made that every IE in those messages is currently decoded by Free5GC.
- No claim is made that a protected NAS message is trusted without successful security verification.
- No full NGAP PDU support is implied.
- No Runtime, Host, Compiler, CA-SL, Owner or upstream implementation is authorized by this document.
- PR #39 technical verification PASS is not package registration, publication or rights clearance. Its rights_status=review-required remains in force; no release, redistribution or historical cleanup is authorized by this design.
