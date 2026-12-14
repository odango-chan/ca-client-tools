package nasengine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// This file holds the independent-review remediation evidence:
//
//  1. P2: a rule-walk error inside a nested element layout must be propagated
//     instead of being dropped.
//  2. P1: the pinned DescriptorSet does not declare the QoS Flow Bit Rate
//     presence/unit metadata required by TS 24.501 9.11.4.12, so the engine
//     cannot reject the shortened GFBR/MFBR parameter from the pinned schema
//     alone. The tests below build a *test-only* copy of the pinned descriptor
//     with exactly the proposed metadata added and prove that the generic engine
//     then rejects the invalid encodings while still accepting legal zero
//     values. The pinned descriptor identity itself is not changed.
//
// See docs/nas-codec-engine-phase-b-20261214.md section 9 for the schema
// follow-up this evidence supports.

// nasFieldOptionExtension is the FieldOptions extension number of the CA NAS
// field metadata (ca.protocol.nas.v1.nas).
const nasFieldOptionExtension = protowire.Number(52213)

// Sub-field numbers of ca.protocol.nas.v1.NasFieldMetadata.
const (
	nasFieldPresence       = protowire.Number(5)
	nasFieldValueMin       = protowire.Number(27)
	presenceMandatoryValue = uint64(1) // NAS_IE_PRESENCE_MANDATORY
)

// TestRuleWalkPropagatesUnresolvedNestedRule is the P2 negative test: an element
// layout rule that references an unregistered nested rule must make the IE rule
// walk fail instead of silently returning a partial rule set.
func TestRuleWalkPropagatesUnresolvedNestedRule(t *testing.T) {
	schema := testSchema(t)
	md, err := schema.resolveMessage("ca.protocol.nas.v1.QosFlowParameter")
	if err != nil {
		t.Fatalf("resolve element message: %v", err)
	}

	const layoutRuleID = "R-TEST-NESTED-UNRESOLVED-CONDITION"
	schema.rules[layoutRuleID] = &Rule{
		ID:        layoutRuleID,
		Kind:      ruleKindElementLayout,
		Readiness: readinessExecutable,
		ElementLayout: &ElementLayoutRule{
			ElementMessage: string(md.FullName()),
			Steps: []LayoutStep{{
				ID:              "conditional",
				Kind:            layoutStepConditionalBlock,
				ConditionRuleID: "R-TEST-RULE-THAT-DOES-NOT-EXIST",
			}},
		},
	}
	previousWire, hadWire := schema.wireMeta[md.FullName()]
	schema.wireMeta[md.FullName()] = &WireMeta{LayoutRuleID: layoutRuleID}
	delete(schema.ieRuleCache, md.FullName())
	t.Cleanup(func() {
		delete(schema.rules, layoutRuleID)
		if hadWire {
			schema.wireMeta[md.FullName()] = previousWire
		} else {
			delete(schema.wireMeta, md.FullName())
		}
		delete(schema.ieRuleCache, md.FullName())
	})

	_, err = schema.ieRules(md)
	if err == nil {
		t.Fatal("ieRules accepted a nested rule reference that does not resolve")
	}
	if !IsCode(err, ErrInvalidDescriptor) {
		t.Fatalf("ieRules error = %v (code %s), want %s", err, CodeOf(err), ErrInvalidDescriptor)
	}
	if !strings.Contains(err.Error(), "R-TEST-RULE-THAT-DOES-NOT-EXIST") {
		t.Fatalf("ieRules error does not name the unresolved rule: %v", err)
	}
}

// proposedGFBRMetadataSchema returns a test-only copy of the pinned descriptor
// set with the minimal metadata change proposed for ca-schemas:
//
//   - QosFlowBitRate.unit: presence MANDATORY, value_min 1 (table 9.11.4.12.1
//     notes that unit coding 0 is not used);
//   - QosFlowBitRate.value: presence MANDATORY (the 16-bit value octets are
//     always present).
//
// The descriptor is reloaded through the real Load path with its own digest, so
// the generic engine behaviour is exercised end-to-end. The pinned identity is
// never replaced by this test.
func proposedGFBRMetadataSchema(t *testing.T) *Schema {
	t.Helper()
	pinned := testSchema(t)

	fds := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(pinned.raw, fds); err != nil {
		t.Fatalf("unmarshal pinned descriptor set: %v", err)
	}
	found := 0
	for _, file := range fds.File {
		for _, message := range file.MessageType {
			if message.GetName() != "QosFlowBitRate" {
				continue
			}
			for _, field := range message.Field {
				switch field.GetName() {
				case "unit":
					field.Options = fieldOptionsWith(t, field.GetOptions(), []nasOptionValue{
						{number: nasFieldPresence, value: presenceMandatoryValue},
						{number: nasFieldValueMin, value: 1},
					})
					found++
				case "value":
					field.Options = fieldOptionsWith(t, field.GetOptions(), []nasOptionValue{
						{number: nasFieldPresence, value: presenceMandatoryValue},
					})
					found++
				}
			}
		}
	}
	if found != 2 {
		t.Fatalf("patched %d QosFlowBitRate fields, want 2", found)
	}

	patched, err := proto.Marshal(fds)
	if err != nil {
		t.Fatalf("marshal patched descriptor set: %v", err)
	}
	sum := sha256.Sum256(patched)
	digest := hex.EncodeToString(sum[:])
	if digest == PinnedDescriptorSHA256 {
		t.Fatal("test-only descriptor patch did not change the descriptor digest")
	}
	schema, err := Load(patched, LoadOptions{ExpectedSHA256: digest})
	if err != nil {
		t.Fatalf("load test-only patched descriptor set: %v", err)
	}
	return schema
}

type nasOptionValue struct {
	number protowire.Number
	value  uint64
}

// fieldOptionsWith replaces the listed varint sub-fields of the CA NAS field
// option carried by opts, preserving every other option field.
func fieldOptionsWith(t *testing.T, opts *descriptorpb.FieldOptions, values []nasOptionValue) *descriptorpb.FieldOptions {
	t.Helper()
	out := &descriptorpb.FieldOptions{}
	if opts != nil {
		proto.Merge(out, opts)
	}
	raw := out.ProtoReflect().GetUnknown()
	var rebuilt []byte
	for len(raw) > 0 {
		num, typ, tagLen := protowire.ConsumeTag(raw)
		if tagLen < 0 {
			t.Fatalf("malformed field option tag: %v", protowire.ParseError(tagLen))
		}
		valueLen := protowire.ConsumeFieldValue(num, typ, raw[tagLen:])
		if valueLen < 0 {
			t.Fatalf("malformed field option value: %v", protowire.ParseError(valueLen))
		}
		field := raw[:tagLen+valueLen]
		if num == nasFieldOptionExtension && typ == protowire.BytesType {
			sub, n := protowire.ConsumeBytes(raw[tagLen:])
			if n < 0 {
				t.Fatalf("malformed nas field option: %v", protowire.ParseError(n))
			}
			rebuilt = protowire.AppendTag(rebuilt, num, typ)
			rebuilt = protowire.AppendBytes(rebuilt, patchedFieldMetadata(t, sub, values))
		} else {
			rebuilt = append(rebuilt, field...)
		}
		raw = raw[tagLen+valueLen:]
	}
	out.ProtoReflect().SetUnknown(rebuilt)
	return out
}

// patchedFieldMetadata overwrites/appends the requested varint sub-fields of one
// ca.protocol.nas.v1.NasFieldMetadata payload.
func patchedFieldMetadata(t *testing.T, raw []byte, values []nasOptionValue) []byte {
	t.Helper()
	seen := map[protowire.Number]bool{}
	var out []byte
	for len(raw) > 0 {
		num, typ, tagLen := protowire.ConsumeTag(raw)
		if tagLen < 0 {
			t.Fatalf("malformed nas field metadata tag: %v", protowire.ParseError(tagLen))
		}
		valueLen := protowire.ConsumeFieldValue(num, typ, raw[tagLen:])
		if valueLen < 0 {
			t.Fatalf("malformed nas field metadata value: %v", protowire.ParseError(valueLen))
		}
		replaced := false
		if typ == protowire.VarintType {
			for _, want := range values {
				if want.number != num {
					continue
				}
				out = protowire.AppendTag(out, num, protowire.VarintType)
				out = protowire.AppendVarint(out, want.value)
				seen[num] = true
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, raw[:tagLen+valueLen]...)
		}
		raw = raw[tagLen+valueLen:]
	}
	for _, want := range values {
		if seen[want.number] {
			continue
		}
		out = protowire.AppendTag(out, want.number, protowire.VarintType)
		out = protowire.AppendVarint(out, want.value)
	}
	return out
}

// TestPinnedDescriptorGFBRMetadataGapIsTracked pins the current blocking
// condition: the pinned DescriptorSet does not declare the presence metadata, and
// the engine therefore follows the descriptor and cannot reject the review's
// shortened GFBR parameter. When the ca-schemas follow-up lands and this
// repository re-pins the descriptor, this test fails on purpose so that the
// shortened-content regression is promoted to the pinned schema instead of the
// gap silently disappearing from the record.
func TestPinnedDescriptorGFBRMetadataGapIsTracked(t *testing.T) {
	schema := testSchema(t)
	md, err := schema.resolveMessage("ca.protocol.nas.v1.QosFlowBitRate")
	if err != nil {
		t.Fatalf("resolve QosFlowBitRate: %v", err)
	}
	plan, err := schema.fieldPlan(md)
	if err != nil {
		t.Fatalf("field plan for QosFlowBitRate: %v", err)
	}
	for _, field := range plan {
		switch field.Desc.Name() {
		case "unit", "value":
			if field.Meta.Presence == presenceMandatory {
				t.Fatalf("pinned DescriptorSet now declares presence MANDATORY on QosFlowBitRate.%s: promote TestProposedGFBRMetadataRejectsShortenedContents to the pinned identity, update the descriptor pin and re-record the remediation", field.Desc.Name())
			}
		}
	}
	// Negative control for the tracked gap (not a supported behaviour): the
	// DescriptorSet-driven engine accepts the review reproducer while the pinned
	// descriptor omits the metadata. See docs/nas-codec-engine-phase-b-20261214.md
	// §11.2 for the recorded reproduction and the proposed Schema fix.
	_, err = schema.Decode(mustHex(t, "2e0601c97900050160410200"), DecodeOptions{})
	if err != nil {
		t.Fatalf("pinned DescriptorSet now rejects the shortened GFBR reproducer (%v): promote the regression to the pinned identity and re-record the remediation", err)
	}
}

// TestProposedGFBRMetadataRejectsShortenedContents proves that the proposed
// Schema metadata is sufficient for the generic engine to reject the independent
// review's shortened GFBR/MFBR parameter encodings, including the exact P1
// reproducer vector.
func TestProposedGFBRMetadataRejectsShortenedContents(t *testing.T) {
	schema := proposedGFBRMetadataSchema(t)
	cases := []struct {
		name string
		wire string
		want ErrorCode
	}{
		// Independent review P1 reproducer: GFBR uplink with zero content octets.
		{"gfbr uplink zero-length contents", "2e0601c97900050160410200", ErrMissingMandatory},
		// GFBR uplink contents carry only the unit octet.
		{"gfbr uplink unit-only contents", "2e0601c9790006016041020105", ErrMissingMandatory},
		// GFBR uplink contents carry a partial 16-bit value.
		{"gfbr uplink truncated value", "2e0601c9790007016041020205a0", ErrTruncated},
		// GFBR uplink contents carry one octet too many.
		{"gfbr uplink oversized contents", "2e0601c979000901604102040100c800", ErrTrailingOctets},
		// MFBR downlink (0x05) zero-length contents: the same parameter class.
		{"mfbr downlink zero-length contents", "2e0601c97900050160410500", ErrMissingMandatory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := schema.Decode(mustHex(t, tc.wire), DecodeOptions{})
			if err == nil {
				t.Fatalf("decode unexpectedly accepted shortened contents")
			}
			if !IsCode(err, tc.want) {
				t.Fatalf("decode error = %v (code %s), want %s", err, CodeOf(err), tc.want)
			}
		})
	}
}

// TestProposedGFBRMetadataAcceptsLegalZeroValue proves the proposed metadata does
// not reject a legal zero bit-rate value: missing/zero unit is invalid (the unit
// coding 0 is not used) but value zero is encoded and decoded normally.
func TestProposedGFBRMetadataAcceptsLegalZeroValue(t *testing.T) {
	schema := proposedGFBRMetadataSchema(t)
	// GFBR uplink, parameter contents: unit=1 (1 Kbps), value=0.
	wire := mustHex(t, "2e0601c97900080160410203010000")
	decoded, err := schema.Decode(wire, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode GFBR with legal zero value: %v", err)
	}
	flow := repeatedField(subMessageField(decoded.Message.ProtoReflect(), "requested_qos_flow_descriptions"), "qos_flow_descriptions").Get(0).Message()
	parameter := repeatedField(flow, "parameters").Get(0).Message()
	// The derived parameter length must be three octets: this proves value=0 was
	// decoded from a present 16-bit field, not omitted as an absent optional.
	if got := messageField(parameter, "length").Uint(); got != 3 {
		t.Errorf("GFBR parameter length = %d, want 3", got)
	}
	oneof := parameter.Descriptor().Oneofs().ByName("value")
	if got := parameter.WhichOneof(oneof); got == nil || got.Name() != "gfbr_uplink" {
		t.Fatalf("GFBR oneof selection = %v, want gfbr_uplink", got)
	}
	rates := subMessageField(parameter, "gfbr_uplink")
	if got := messageField(rates, "unit").Uint(); got != 1 {
		t.Errorf("unit = %d, want 1", got)
	}
	if got := messageField(rates, "value").Uint(); got != 0 {
		t.Errorf("value = %d, want 0", got)
	}
	encoded, err := schema.Encode(decoded.Message, EncodeOptions{
		Context: map[string]bool{"ue_requests_qos_flow_descriptions": true},
	})
	if err != nil {
		t.Fatalf("encode GFBR with legal zero value: %v", err)
	}
	if !bytes.Equal(encoded, wire) {
		t.Fatalf("NAS wire round trip mismatch:\n got %x\nwant %x", encoded, wire)
	}
}

// TestProposedGFBRMetadataEncodeRequiresContent proves the encoder never emits a
// shortened GFBR parameter once the proposed presence metadata is declared: a
// GFBR member whose unit is missing/zero fails explicitly, while the value
// remains three octets on the wire.
func TestProposedGFBRMetadataEncodeRequiresContent(t *testing.T) {
	schema := proposedGFBRMetadataSchema(t)
	decoded, err := schema.Decode(mustHex(t, openAMSMVector), DecodeOptions{})
	if err != nil {
		t.Fatalf("decode golden vector: %v", err)
	}
	flow := repeatedField(subMessageField(decoded.Message.ProtoReflect(), "requested_qos_flow_descriptions"), "qos_flow_descriptions").Get(0).Message()
	parameter := repeatedField(flow, "parameters").Get(0).Message()
	rates := subMessageField(parameter, "gfbr_uplink")
	unitField := rates.Descriptor().Fields().ByName("unit")
	valueField := rates.Descriptor().Fields().ByName("value")

	// Missing/zero unit: not encodable (unit coding 0 is not used).
	rates.Set(unitField, protoreflect.ValueOfUint32(0))
	if _, err := schema.Encode(decoded.Message, EncodeOptions{
		Context: map[string]bool{"ue_requests_qos_flow_descriptions": true},
	}); err == nil || !IsCode(err, ErrValueRange) {
		t.Fatalf("encode with zero unit = %v, want ErrValueRange", err)
	}

	// Present unit, legal zero value: encodes three content octets, not one.
	rates.Set(unitField, protoreflect.ValueOfUint32(1))
	rates.Set(valueField, protoreflect.ValueOfUint32(0))
	encoded, err := schema.Encode(decoded.Message, EncodeOptions{
		Context: map[string]bool{"ue_requests_qos_flow_descriptions": true},
	})
	if err != nil {
		t.Fatalf("encode GFBR with unit=1/value=0: %v", err)
	}
	wantGFBRParameter := mustHex(t, "0203010000")
	if !bytes.Contains(encoded, wantGFBRParameter) {
		t.Fatalf("encoded NAS wire does not carry the three-octet GFBR parameter %x:\n got %x", wantGFBRParameter, encoded)
	}
	redecoded, err := schema.Decode(encoded, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode re-encoded NAS wire: %v", err)
	}
	if !proto.Equal(redecoded.Message, decoded.Message) {
		t.Fatal("re-encode/decode changed the ProtoBuf message")
	}
}

// TestProposedGFBRMetadataKeepsGoldenVectors proves the proposed metadata does
// not change the byte-for-byte round trip of the two existing Phase B golden
// vectors.
func TestProposedGFBRMetadataKeepsGoldenVectors(t *testing.T) {
	schema := proposedGFBRMetadataSchema(t)
	cases := []struct {
		name    string
		wire    string
		context map[string]bool
	}{
		{"openamsm", openAMSMVector, map[string]bool{"ue_requests_qos_flow_descriptions": true}},
		{"simple-ies", simpleVector, simpleVectorContext},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire := mustHex(t, tc.wire)
			decoded, err := schema.Decode(wire, DecodeOptions{})
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			encoded, err := schema.Encode(decoded.Message, EncodeOptions{Context: tc.context})
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if !bytes.Equal(encoded, wire) {
				t.Fatalf("NAS wire round trip mismatch:\n got %x\nwant %x", encoded, wire)
			}
		})
	}
}
