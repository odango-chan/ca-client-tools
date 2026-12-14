package nasengine

import (
	"bytes"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// This file holds the independent-review remediation evidence.
//
// P1 (GFBR/MFBR shortened parameter contents) is closed by the ca-schemas P1
// follow-up PR #41: QosFlowBitRate.unit/value now declare metadata-mandatory
// presence (unit also value_min 1). The tests below run against the new pinned
// DescriptorSet directly and assert the exact engine error codes; there is no
// in-memory descriptor patch and therefore only one test baseline.
//
// P2 (dropped nested rule-walk error) is closed in message.go with the negative
// test below.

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

// TestPinnedSchemaDeclaresGFBRMandatoryMetadata verifies that the pinned
// DescriptorSet (ca-schemas PR #41) carries the mandatory QosFlowBitRate
// metadata the fix depends on. This guards the schema pin itself: if the pin is
// updated to a descriptor without the metadata, this test fails before the
// regression tests silently turn into documentation.
func TestPinnedSchemaDeclaresGFBRMandatoryMetadata(t *testing.T) {
	schema := testSchema(t)
	md, err := schema.resolveMessage("ca.protocol.nas.v1.QosFlowBitRate")
	if err != nil {
		t.Fatalf("resolve QosFlowBitRate: %v", err)
	}
	plan, err := schema.fieldPlan(md)
	if err != nil {
		t.Fatalf("field plan for QosFlowBitRate: %v", err)
	}
	fields := map[string]*Field{}
	for _, f := range plan {
		fields[string(f.Desc.Name())] = f
	}
	unit, ok := fields["unit"]
	if !ok {
		t.Fatal("QosFlowBitRate.unit is not in the field plan")
	}
	if unit.Meta.Presence != presenceMandatory {
		t.Fatalf("QosFlowBitRate.unit presence = %d, want MANDATORY", unit.Meta.Presence)
	}
	if unit.Meta.ValueMin == nil || *unit.Meta.ValueMin != 1 {
		t.Fatalf("QosFlowBitRate.unit value_min = %v, want 1 (unit coding 0 is not used)", unit.Meta.ValueMin)
	}
	value, ok := fields["value"]
	if !ok {
		t.Fatal("QosFlowBitRate.value is not in the field plan")
	}
	if value.Meta.Presence != presenceMandatory {
		t.Fatalf("QosFlowBitRate.value presence = %d, want MANDATORY", value.Meta.Presence)
	}
	if value.Meta.ValueMin != nil {
		t.Fatalf("QosFlowBitRate.value value_min = %d, want none (value 0 is legal)", *value.Meta.ValueMin)
	}
}

// TestShortenedGFBRContentsFailsClosed is the P1 regression against the pinned
// DescriptorSet: TS 24.501 9.11.4.12 makes the GFBR/MFBR contents exactly one
// unit octet plus a two-octet value, so shortened contents must be rejected with
// an explicit error instead of producing a ProtoBuf message.
func TestShortenedGFBRContentsFailsClosed(t *testing.T) {
	schema := testSchema(t)
	cases := []struct {
		name string
		wire string
		want ErrorCode
	}{
		// Independent-review reproducer: GFBR uplink with zero content octets.
		{"gfbr uplink zero-length contents", "2e0601c97900050160410200", ErrMissingMandatory},
		// GFBR uplink contents carry only the unit octet.
		{"gfbr uplink unit-only contents", "2e0601c9790006016041020105", ErrMissingMandatory},
		// GFBR uplink contents carry a partial 16-bit value.
		{"gfbr uplink truncated value", "2e0601c9790007016041020205a0", ErrTruncated},
		// GFBR uplink contents carry one octet too many.
		{"gfbr uplink oversized contents", "2e0601c979000901604102040100c800", ErrTrailingOctets},
		// MFBR downlink zero-length contents: the same parameter class.
		{"mfbr downlink zero-length contents", "2e0601c97900050160410500", ErrMissingMandatory},
		// Unit coding 0 is not a used coding (table 9.11.4.12.1).
		{"gfbr uplink unit coding zero", "2e0601c97900080160410203000000", ErrValueRange},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := schema.Decode(mustHex(t, tc.wire), DecodeOptions{})
			if err == nil {
				t.Fatalf("decode unexpectedly accepted the shortened/invalid contents")
			}
			if !IsCode(err, tc.want) {
				t.Fatalf("decode error = %v (code %s), want %s", err, CodeOf(err), tc.want)
			}
		})
	}
}

// TestGFBRZeroValueAccepted proves the new metadata does not reject a legal zero
// bit-rate value: the unit remains present and the 16-bit value is encoded, not
// omitted.
func TestGFBRZeroValueAccepted(t *testing.T) {
	schema := testSchema(t)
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

// TestEncodeGFBRRequiresContent proves the encoder never emits a GFBR parameter
// without its unit/value: a zero/missing unit fails explicitly, while a present
// unit with value 0 is encoded as three octets.
func TestEncodeGFBRRequiresContent(t *testing.T) {
	schema := testSchema(t)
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
