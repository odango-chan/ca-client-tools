# Schema-driven CA 5GS NAS Codec Engine (ProtoBuf)

**Status:** Design correction / proposed target, 2026-12-11  
**Tracking:** [ca-client-tools#60](https://github.com/odango-chan/ca-client-tools/issues/60)  
**Central goal:** [ca-agent-next#197](https://github.com/odango-chan/ca-agent-next/issues/197)  
**Current first-stage implementation:** [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55), [PR #57](https://github.com/odango-chan/ca-client-tools/pull/57), Provider 3.0.0  
**ProtoBuf Schema technical validation:** [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39)

## 1. Decision

Build a CA-owned **Schema-driven 5GS NAS Codec Engine**. Do not make Free5GC NAS the production parser/encoder baseline for the generic target.

The authoritative NAS message Schema is ProtoBuf:

- .proto declarations define typed 5GMM / 5GSM messages and reusable IE value structures.
- NAS Custom Options describe wire facts that ProtoBuf does not natively model: IEI, IE format/category, presence, encoding order, length indicators, bit coordinates, discriminators, placement, conditional rules, delegated structures and normative references.
- The typed rule registry is embedded in the FileDescriptorSet through the NAS file options. The DescriptorSet is the single machine-readable input to the Engine, validators and any later code generator.
- ca-schemas owns the Schema source. Do not create a YAML NAS Schema, a parallel CA Protocol IR, or manually maintained per-message Go structs.

The Engine interprets the DescriptorSet using a small reusable set of NAS wire primitives and a typed rule interpreter. The primary implementation is a descriptor-driven runtime interpreter. Static code generation may be added later as a performance optimization, but generated code must come from the same DescriptorSet and must not introduce a second model.

The Engine returns typed ProtoBuf Messages in-process and uses serialized ProtoBuf binary for cross-process machine exchange. ProtoBuf serialization is not NAS wire encoding; the Engine itself must decode and encode actual 3GPP NAS wire bytes.

**Free5GC decision:** the new generic NAS Engine has no production/runtime dependency on github.com/free5gc/nas. Free5GC may be used as an optional differential-test reference, but it is neither the normative source nor a required build, CI or runtime dependency. The normative source is 3GPP TS 24.501. PR #39's original statement that it does not replace Free5GC was scoped to that PR's Schema-validation work; it did not establish Free5GC as the required implementation for the later generic Engine. This follow-up corrects the future Engine target only and does not change the existing Provider 3.0.0 release.

## 2. Current implementation versus future target

### Published Provider 3.0.0 (unchanged)

The published Provider 3.0.0 remains the first-stage implementation:

- 12 5GSM PDU Session lifecycle message types.
- Six N2 SM Transfer roots in a separate NGAP Codec family.
- The current implementation entry uses the pinned Free5GC NAS v1.3.1 and Free5GC NGAP v1.2.0 libraries.
- Its NAS Codec READ binding accepts the original N1 artifact as input. The current Codec READ bindings declare an input artifact slot and no decoded-ProtoBuf output slot.

This published package is immutable. This design does not remove dependencies from, rewrite or silently replace the existing Provider 3.0.0 implementation.

### Future generic CA NAS Engine

The generic Engine is a separate future implementation target. It replaces the NAS parsing/encoding implementation only after its own conformance and release gates pass. It does not imply replacing the separate N2/NGAP implementation.

The Engine's supported message inventory is derived from the applicable 3GPP normative specification version, not from the dispatch coverage of Free5GC, Open5GS or another implementation. Do not use the 33 + 20 Free5GC dispatch counts as the product scope or acceptance target.

## 3. Normative source and scope

- 3GPP TS 24.501 is the normative source for 5GS NAS message definitions, IEs, values, conditions and protocol semantics.
- 3GPP TS 24.007 supplies applicable common NAS layer / IE encoding rules.
- When TS 24.501 explicitly delegates a structure, use the named normative source (for example TS 24.008, TS 24.301, TS 23.003 or TS 24.526) and record that delegation in the Schema.
- Pin the exact specification versions used by each Schema release. The current PR #39 sample is checked against TS 24.501 V19.6.2; this does not silently freeze every future message to that version.
- The product boundary is 5GMM + 5GSM. EPS NAS and NGAP/N2 are separate scopes.

Build the message and IE inventory from the normative specifications. For every message, record EPD, message type, standardized name, direction, defining clause/table, mandatory/optional/conditional IEs, nested IE definitions, delegated structures and the exact source version. Derive support claims from this inventory and conformance evidence, never from an upstream parser's switch statement.

A message is not "supported" merely because its message type is recognized. Report separate coverage for message dispatch, IE decode, semantic validation, unknown IE preservation, Encode support and byte-level round-trip fidelity.

## 4. Authoritative ProtoBuf Schema and rule registry

### 4.1 One source of truth

ca-schemas owns:

- 5GMM and 5GSM message definitions;
- reusable IE value-part definitions;
- typed NAS Custom Options;
- the typed rule registry embedded in the NAS file options;
- generated FileDescriptorSet and generated language bindings.

The DescriptorSet is the Engine's runtime schema input. Use ProtoBuf reflection / dynamic messages for descriptor-driven execution; generated Go/Python types may be provided for strongly typed consumers. Do not map from a competing Free5GC Go struct model.

The existing TS 29.502 OpenAPI YAML describes SBI operations and carries an opaque N1 NAS payload (application/vnd.3gpp.5gnas). It is not the NAS message/IE Schema.

### 4.2 Executable rules must be structured

PR #39 establishes the direction: the NAS rule registry is embedded in the FileDescriptorSet, and conditional-rules.json is a generated, byte-checked review projection, not an independent source file or runtime input.

The current sample has structured payloads for some rule kinds (for example length-width and alternate-IEI cases). Some conditional, element-layout and placement rules are still represented by stable IDs / references without a complete executable payload. Before generic Engine implementation relies on them, extend the typed Custom Options so every executable rule has a machine-readable structured payload.

The rule vocabulary should be closed and versioned. It must cover, as required by the normative inventory:

- condition expressions over message / sibling / ancestor fields and presence;
- oneof discriminator source and selection;
- element framing/layout for nested and repeated structures;
- variable field placement and canonical order;
- length-width selection, derived lengths and list counts;
- alternate IEI and direction-dependent cases;
- explicit delegation to another normative specification or an opaque handler.

Do not parse free-form rule summaries, notes, Markdown or generated JSON to decide wire behavior. Do not hide message-specific behavior in a large switch keyed by message type. If a protocol rule cannot yet be represented safely, mark that message/IE unsupported or partially supported and add a Schema follow-up.

### 4.3 No second intermediate model

The Engine may build an in-memory execution plan/cache from the DescriptorSet for performance. That cache is derived and disposable; it is not authored, versioned or published as a separate protocol Schema or IR. The canonical source remains .proto + typed Custom Options + FileDescriptorSet.

## 5. CA NAS Codec Engine architecture

The Engine is composed of reusable layers, not a handwritten parser per message.

1. **Descriptor Loader** — loads a pinned FileDescriptorSet, verifies schema identity/version/digest, checks required custom options and rejects unknown unsupported rule versions.
2. **Message Registry** — indexes message descriptors by EPD, message type and direction; resolves the correct ProtoBuf message descriptor without relying on Go type switches.
3. **Wire Reader / Writer** — provides bounded octet and bit access, half-octet support, integer/enum reads, length boundaries and safe cursor movement.
4. **IE Interpreter** — handles the declared NAS formats (V, T, TV, LV, TLV, LV-E, TLV-E), IEI widths, optionality, ordering, repetition, nested values and unknown IE framing.
5. **Rule Interpreter** — executes the typed rule payloads from the DescriptorSet for conditions, discriminators, variable placement, list-element layouts, lengths and counts.
6. **ProtoBuf Message Builder** — populates a generated or dynamic ProtoBuf Message using descriptor field reflection, preserving presence, oneof selection, enum numeric values and repeated ordering.
7. **Validator** — checks mandatory/conditional presence, value and length ranges, count/list consistency, discriminator consistency, spare/reserved bits, trailing bytes and rule constraints.
8. **Security Processor interface** — separates protected NAS integrity verification, deciphering and COUNT/security-context handling from the generic wire interpreter. It is not a Free5GC adapter and does not add key management to this Engine.

The Engine may use a small set of reusable handlers for explicitly delegated or exceptional wire structures. Such handlers must be generic/reusable, named by typed Schema metadata, covered by normative references and tests, and must not become a parallel message-specific parser.

## 6. Decode flow

1. Preserve the exact original N1 NAS bytes in the Host-owned artifact store before decoding.
2. Read the EPD and security header using bounded wire primitives.
3. For plain/unprotected messages, resolve the message descriptor using EPD, message type and direction.
4. For protected 5GMM, call the explicit Security Processor. Without a valid security context and successful integrity/decryption result, do not decode the protected inner message as trusted content; return an explicit security-required / verification-failed state.
5. Use the message descriptor and typed rule interpreter to read mandatory fields and IE occurrences in the declared wire order.
6. Resolve IEI / half-octet type, format, length and discriminator from Custom Options. Populate the corresponding ProtoBuf message fields.
7. Apply conditional rules, length/count consistency, bit constraints and nested element layout validation.
8. Preserve unknown IEs when their framing can be determined, including IEI, format, length, raw value and wire position. If framing cannot be determined safely, fail closed or preserve the undecoded remainder as opaque data; never fabricate fields.
9. Return a typed ProtoBuf decode result with schema identity/version, DescriptorSet digest, message identity, decode completeness, security state and diagnostics. Keep business authorization and Skill-specific projections out of the result.

## 7. Encode flow

1. Accept a typed ProtoBuf NAS message and resolve its descriptor from the same pinned FileDescriptorSet.
2. Validate required/conditional presence, oneof discriminator, field ranges, list counts and all typed rule constraints before writing bytes.
3. Emit the NAS header and IE occurrences using the same generic wire primitives and rule interpreter used by Decode.
4. Compute length indicators, element lengths, counts and variable placements from typed metadata; do not trust caller-supplied derived values when the Schema marks them as derived.
5. Emit canonical IE order using encoding_order and placement rules. If an unknown IE is retained, apply the documented wire-position policy or report that canonical re-encoding is not possible.
6. Return actual 3GPP NAS wire bytes. proto.Marshal is never the NAS encoder.

Decode→Encode byte equality is a separate conformance result. A semantic ProtoBuf round trip does not prove byte-identical NAS re-encoding. Preserve original N1 bytes independently for forwarding/replay.

## 8. Security, unknown IEs and delegated structures

- The generic wire interpreter can recognize security headers and report whether a message is protected.
- Integrity verification, deciphering, algorithm selection and COUNT/security-context lifecycle belong behind an explicit Security Processor interface. They must not be borrowed from Free5GC implicitly.
- Missing security context yields an explicit unverified / security-context-required result. Never report integrity-verified based only on successful structural parsing.
- Key management, security-context negotiation and a full NAS security state machine are separate work.
- Unknown IE handling is governed by the format and skip rules in the normative source. Preserve raw bytes and wire position when safe; otherwise fail closed with an explicit unsupported/partial result.
- For structures delegated to another TS, use an explicitly declared reusable decoder or preserve the value as opaque. Never silently flatten a delegated structure into an invented NAS IE model.

## 9. ProtoBuf exchange and Provider boundary

The Engine's internal result is a typed ProtoBuf Message. Components in the same process can consume the message directly; cross-process consumers exchange serialized ProtoBuf binary with trusted Schema identity/version and DescriptorSet digest metadata.

The existing Provider process protocol remains JSON/NDJSON control framing. Do not Base64-embed ProtoBuf bytes in JSON.

Important current-contract boundary: the published Provider 3.0.0 Codec READs declare one binary input artifact slot and no decoded-ProtoBuf output slot. The Host Artifact Store supports binary transfer generally, but this does not mean the current NAS Provider contract already publishes ProtoBuf output. A future public output artifact slot or changed response shape requires a separate design, compatibility review and new Interface Package version. Do not change Provider 3.0.0 in this design task.

The original N1 NAS artifact and decoded ProtoBuf artifact are different data products. Never send ProtoBuf bytes to an NF as application/vnd.3gpp.5gnas or replace the original N1 artifact with ProtoBuf output.

## 10. Verification and acceptance

1. Build a complete 5GMM / 5GSM message and IE inventory from the pinned TS 24.501 version, with TS 24.007 and delegated references recorded. Do not use Free5GC dispatch counts as the inventory.
2. Audit each ProtoBuf message and IE against the normative tables, including IEI, format, presence, order, length, bit coordinates, discriminator, direction and conditions.
3. Ensure every executable rule used by the Engine has a typed structured payload in the FileDescriptorSet. The generated conditional-rules.json must be reproducible from the DescriptorSet and must never be a runtime source.
4. Implement generic wire primitives and the DescriptorSet interpreter without importing github.com/free5gc/nas.
5. Use PDU Session Modification Request (0xC9) from PR #39 as the first vertical slice only after the schema rule payloads required for that message are executable. Add Establishment / Release and other 5GSM messages incrementally from the normative inventory.
6. Add plain 5GMM messages from the normative inventory. Protected 5GMM is separately gated on the Security Processor contract and valid test contexts.
7. Use independent normative golden vectors and CA-owned vectors with provenance. Existing OpenAMSM C-oracle fixtures may be used as an optional cross-check for the messages they cover. Free5GC may be used for optional differential tests, but no test or build gate may require it.
8. Test Decode and Encode independently: valid vectors, malformed/truncated data, invalid lengths, invalid IEI/format, missing mandatory IE, conditional presence, unknown IE, nested/list layouts, bit boundaries, reserved/spare values and direction-dependent rules.
9. Test semantic ProtoBuf round trips and cross-language serialization separately from NAS wire Decode→Encode round trips.
10. Preserve original N1 bytes through Host ingress, storage, forwarding and replay. Test byte equality / re-encode fidelity separately.
11. Report per-message and per-IE Decode, Validate and Encode coverage. A message dispatch entry alone is not support evidence.
12. Keep the published Provider 3.0.0, CA-SL 1.6.0, Compiler /2 and Owner 1.6.0 immutable. Any public Provider output change requires a separate Interface Package design and release gate.

## 11. Delivery phases

- **Phase A — Schema readiness:** complete the normative inventory for the first vertical slice; close executable Custom Option payload gaps; pin DescriptorSet identity and generated-code drift checks.
- **Phase B — Engine core:** implement Descriptor Loader, Wire Reader/Writer, IE Interpreter, Rule Interpreter, ProtoBuf Message Builder and Validator. Prove Decode + Encode for 0xC9 without a Free5GC runtime dependency.
- **Phase C — 5GSM expansion:** add the remaining 5GSM message / IE definitions and vectors from TS 24.501, maintaining per-message coverage.
- **Phase D — 5GMM and security boundary:** add 5GMM schema and plain-message support; integrate a separately reviewed Security Processor before claiming protected-message verification.
- **Phase E — Consumer integration:** define how internal ProtoBuf results are consumed by Host / Runtime / Skill. If public Provider binary output is required, design a new output slot and Interface Package version separately.

No implementation phase is claimed complete by this documentation correction.

## 12. Consumer boundary

The ProtoBuf NAS message model describes protocol facts only. It must not contain Skill-specific aliases, Owner callable argument names, business eligibility, authorization conclusions or current workflow assumptions.

Consumers may use generated language types or the matching DescriptorSet. Any business projection belongs in a separately owned consumer adapter, not in the NAS Schema or Codec Engine.

Revisit [ca-agent-next#223](https://github.com/odango-chan/ca-agent-next/issues/223) against this contract. Keep #222 product Predicate execution, #225 Modify/Release ingress, and frozen CA-SL / Compiler / Owner contracts independent.

## 13. Evidence boundary and non-claims

- PR [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39) technically verifies the ProtoBuf + Custom Options + DescriptorSet approach for PDU Session Modification Request (0xC9) against TS 24.501 V19.6.2. It does not implement a NAS Encoder/Decoder.
- PR #39 remains OPEN / Draft, unregistered and unpublished, with rights_status=review-required. Technical PASS is not package registration, publication, redistribution or release authorization.
- No claim is made that all 5GMM / 5GSM messages or IEs are already modeled or supported.
- No claim is made that the generic Codec Engine, its rule interpreter, Encode path or Security Processor is implemented.
- No full NGAP PDU support is implied; N2 remains separate.
- No Provider 3.0.0, CA-SL 1.6.0, Compiler /2, Owner 1.6.0 or upstream implementation change is authorized by this design.