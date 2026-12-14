package nasengine

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// testSchema loads the pinned DescriptorSet used by the Phase B tests. The
// descriptor set is provisioned outside the repository (see
// docs/nas-codec-engine-phase-b-20261214.md) because the ca-schemas PR #40
// branch is not published or registered. Tests skip when the provisioned schema
// is absent so the repository's default `go test ./...` stays green; the
// dedicated workflow provisions it and fails closed on a digest mismatch.
func testSchema(t *testing.T) *Schema {
	t.Helper()
	path := os.Getenv("CA_NAS_DESCRIPTOR_SET")
	if path == "" {
		t.Skip("CA_NAS_DESCRIPTOR_SET is not provisioned; the pinned DescriptorSet is external to this repository")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read CA_NAS_DESCRIPTOR_SET: %v", err)
	}
	schema, err := Load(data, LoadOptions{})
	if err != nil {
		t.Fatalf("cannot load pinned descriptor set: %v", err)
	}
	return schema
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	data, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("invalid hex: %v", err)
	}
	return data
}

// messageField returns the value of a field by name through ProtoBuf reflection.
func messageField(m protoreflect.Message, name string) protoreflect.Value {
	fd := m.Descriptor().Fields().ByName(protoreflect.Name(name))
	if fd == nil {
		return protoreflect.Value{}
	}
	return m.Get(fd)
}

func subMessageField(m protoreflect.Message, name string) protoreflect.Message {
	return messageField(m, name).Message()
}

func repeatedField(m protoreflect.Message, name string) protoreflect.List {
	return messageField(m, name).List()
}

func cloneEmpty(m proto.Message) proto.Message {
	return m.ProtoReflect().New().Interface()
}

// openAMSMVector is the independent NAS golden vector from the pinned OpenAMSM
// C-oracle fixture on main (testdata/nas5gsm/openamsm-oracle/modify-request.hex).
// It is not produced by this engine.
const openAMSMVector = "2e0601c979001701604402030100c8030301019004030101f405030103e8"

// simpleVector is a second, independently constructed golden vector covering the
// UE-to-network header plus the 5GSM capability (TLV), 5GSM cause (TV),
// maximum number of supported packet filters (TV, 11-bit field), always-on PDU
// session requested (type 1 half-octet IE), integrity protection maximum data
// rate (TV) and Ethernet header compression configuration (TLV, 2-bit field) IEs.
// Each octet was assembled by hand from TS 24.501 clause 8.3.7 and the
// corresponding clause 9.11.4 figures; it is not produced by the engine.
const simpleVector = "2e0601c92801035924550800b113ffff1f0102"

var simpleVectorContext = map[string]bool{
	"ue_indicates_5gsm_capability":            true,
	"ue_indicates_5gsm_cause":                 true,
	"ue_reports_max_supported_packet_filters": true,
	"ue_requests_always_on_pdu_session":       true,
	"ue_reports_integrity_max_data_rate":      true,
	"ue_requests_ethernet_header_compression": true,
}

// ---------------------------------------------------------------------------
// Positive closed loop.
// ---------------------------------------------------------------------------

func TestSchemaIdentityAndIndex(t *testing.T) {
	schema := testSchema(t)
	if got := schema.DescriptorSHA256(); got != PinnedDescriptorSHA256 {
		t.Fatalf("descriptor digest = %q, want pinned %q", got, PinnedDescriptorSHA256)
	}
	if got := schema.SchemaVersion(); got != PinnedSchemaVersion {
		t.Errorf("schema version = %q, want %q", got, PinnedSchemaVersion)
	}
	if got := schema.RulesRegistryVersion(); got != PinnedRulesRegistryVersion {
		t.Errorf("rules registry version = %d, want %d", got, PinnedRulesRegistryVersion)
	}
	if got := len(schema.Messages()); got != 1 {
		t.Errorf("indexed NAS messages = %d, want 1 (0xC9 sample)", got)
	}
	mt, ok := schema.MessageByFullName("ca.protocol.nas.v1.PduSessionModificationRequest")
	if !ok {
		t.Fatal("PDU SESSION MODIFICATION REQUEST is not indexed")
	}
	if mt.Meta.MessageTypeCode != 0xC9 || mt.Meta.ExtendedProtocolDiscriminator != 0x2E {
		t.Fatalf("message metadata EPD/MT = 0x%X/0x%X", mt.Meta.ExtendedProtocolDiscriminator, mt.Meta.MessageTypeCode)
	}
	if len(mt.Header) != 4 {
		t.Errorf("mandatory header fields = %d, want 4", len(mt.Header))
	}
	if mt.Selector == nil || mt.Selector.Desc.Name() != "message_type" {
		t.Errorf("message-type selector was not derived from metadata")
	}
	if _, ok := schema.Rule("R-NON-3GPP-DELAY-BUDGET-ENTRY-LAYOUT"); !ok {
		t.Error("known INCOMPLETE rule is not in the registry")
	}
}

// TestDecodeOpenAMSMModifyRequest decodes the independent golden vector and
// verifies the ProtoBuf message field values against independently known
// expectations.
func TestDecodeOpenAMSMModifyRequest(t *testing.T) {
	schema := testSchema(t)
	wire := mustHex(t, openAMSMVector)

	decoded, err := schema.Decode(wire, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode golden vector: %v", err)
	}
	if decoded.DescriptorSHA256 != PinnedDescriptorSHA256 {
		t.Fatalf("descriptor digest = %q, want pinned digest", decoded.DescriptorSHA256)
	}
	msg := decoded.Message.ProtoReflect()

	// Header, TS 24.501 clause 9.1/9.2/9.4/9.6/9.7.
	if got := messageField(msg, "extended_protocol_discriminator").Enum(); got != 0x2E {
		t.Errorf("EPD = 0x%X, want 0x2E", got)
	}
	if got := messageField(msg, "pdu_session_identity").Uint(); got != 6 {
		t.Errorf("PSI = %d, want 6", got)
	}
	if got := messageField(msg, "procedure_transaction_identity").Uint(); got != 1 {
		t.Errorf("PTI = %d, want 1", got)
	}
	if got := messageField(msg, "message_type").Enum(); got != 0xC9 {
		t.Errorf("message type = 0x%X, want 0xC9", got)
	}

	descriptions := repeatedField(messageField(msg, "requested_qos_flow_descriptions").Message(), "qos_flow_descriptions")
	if descriptions.Len() != 1 {
		t.Fatalf("QoS flow descriptions = %d, want 1", descriptions.Len())
	}
	flow := descriptions.Get(0).Message()
	if got := messageField(flow, "qos_flow_identifier").Uint(); got != 1 {
		t.Errorf("QFI = %d, want 1", got)
	}
	if got := messageField(flow, "operation_code").Enum(); got != 3 {
		t.Errorf("operation code = %d, want 3", got)
	}
	if got := messageField(flow, "e_bit").Bool(); !got {
		t.Error("E bit = false, want true")
	}
	if got := messageField(flow, "number_of_parameters").Uint(); got != 4 {
		t.Errorf("number of parameters = %d, want 4", got)
	}
	params := repeatedField(flow, "parameters")
	if params.Len() != 4 {
		t.Fatalf("parameters = %d, want 4", params.Len())
	}
	wantIDs := []protoreflect.EnumNumber{2, 3, 4, 5}
	wantMembers := []string{"gfbr_uplink", "gfbr_downlink", "mfbr_uplink", "mfbr_downlink"}
	wantValues := []uint64{200, 400, 500, 1000}
	for i, want := range wantIDs {
		p := params.Get(i).Message()
		if got := messageField(p, "identifier").Enum(); got != want {
			t.Errorf("parameter %d identifier = %d, want %d", i, got, want)
		}
		if got := messageField(p, "length").Uint(); got != 3 {
			t.Errorf("parameter %d length = %d, want 3", i, got)
		}
		oneof := p.Descriptor().Oneofs().ByName("value")
		if got := p.WhichOneof(oneof); got == nil || string(got.Name()) != wantMembers[i] {
			t.Errorf("parameter %d oneof = %v, want %s", i, got, wantMembers[i])
		}
		rates := subMessageField(p, wantMembers[i])
		if got := messageField(rates, "unit").Uint(); got != 1 {
			t.Errorf("parameter %d unit = %d, want 1", i, got)
		}
		if got := messageField(rates, "value").Uint(); got != wantValues[i] {
			t.Errorf("parameter %d value = %d, want %d", i, got, wantValues[i])
		}
	}
}

// TestDecodeSimpleGoldenVector verifies the second independent vector.
func TestDecodeSimpleGoldenVector(t *testing.T) {
	schema := testSchema(t)
	decoded, err := schema.Decode(mustHex(t, simpleVector), DecodeOptions{})
	if err != nil {
		t.Fatalf("decode simple golden vector: %v", err)
	}
	msg := decoded.Message.ProtoReflect()

	capability := subMessageField(msg, "five_gsm_capability")
	if !messageField(capability, "reflective_qos").Bool() {
		t.Error("reflective QoS = false, want true")
	}
	if !messageField(capability, "multi_homed_ipv6_pdu_session").Bool() {
		t.Error("multi-homed IPv6 = false, want true")
	}
	if got := messageField(capability, "atsss_steering").Enum(); got != 0 {
		t.Errorf("ATSSS steering = %d, want 0", got)
	}
	cause := subMessageField(msg, "five_gsm_cause")
	if got := messageField(cause, "cause").Enum(); got != 0x24 {
		t.Errorf("5GSM cause = 0x%X, want 0x24 (regular deactivation)", got)
	}
	filters := subMessageField(msg, "maximum_number_of_supported_packet_filters")
	if got := messageField(filters, "maximum_number_of_supported_packet_filters").Uint(); got != 64 {
		t.Errorf("max packet filters = %d, want 64", got)
	}
	if !messageField(subMessageField(msg, "always_on_pdu_session_requested"), "always_on_pdu_session_requested").Bool() {
		t.Error("always-on PDU session requested = false, want true")
	}
	rates := subMessageField(msg, "integrity_protection_maximum_data_rate")
	if got := messageField(rates, "uplink").Enum(); got != 0xFF {
		t.Errorf("uplink rate = 0x%X, want 0xFF", got)
	}
	if got := messageField(rates, "downlink").Enum(); got != 0xFF {
		t.Errorf("downlink rate = 0x%X, want 0xFF", got)
	}
	eth := subMessageField(msg, "ethernet_header_compression_configuration")
	if got := messageField(eth, "cid_length").Enum(); got != 2 {
		t.Errorf("CID length = %d, want 2 (15 bits)", got)
	}
}

// TestDecodeEncodeRoundTripGoldenVectors proves the NAS wire closed loop against
// both independent vectors: byte-for-byte equality because the encoder emits the
// canonical encoding order declared by the schema.
func TestDecodeEncodeRoundTripGoldenVectors(t *testing.T) {
	schema := testSchema(t)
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

// TestProtoBufExchangeThroughEngine exercises the full documented chain:
// NAS binary -> decode -> ProtoBuf message -> ProtoBuf binary -> parse ->
// encode -> NAS binary. The ProtoBuf serialization step is deliberately kept
// distinct from NAS wire encoding.
func TestProtoBufExchangeThroughEngine(t *testing.T) {
	schema := testSchema(t)
	wire := mustHex(t, openAMSMVector)
	decoded, err := schema.Decode(wire, DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	protoBytes, err := proto.Marshal(decoded.Message)
	if err != nil {
		t.Fatalf("proto marshal: %v", err)
	}
	// ProtoBuf serialization is not NAS wire encoding.
	if bytes.Equal(protoBytes, wire) {
		t.Fatal("ProtoBuf serialization must not equal NAS wire encoding")
	}
	parsed := cloneEmpty(decoded.Message)
	if err := proto.Unmarshal(protoBytes, parsed); err != nil {
		t.Fatalf("proto unmarshal: %v", err)
	}
	if !proto.Equal(decoded.Message, parsed) {
		t.Fatal("ProtoBuf exchange round trip is not semantically equal")
	}
	encoded, err := schema.Encode(parsed, EncodeOptions{
		Context: map[string]bool{"ue_requests_qos_flow_descriptions": true},
	})
	if err != nil {
		t.Fatalf("encode after ProtoBuf exchange: %v", err)
	}
	if !bytes.Equal(encoded, wire) {
		t.Fatalf("NAS wire differs after ProtoBuf exchange:\n got %x\nwant %x", encoded, wire)
	}
	if got := proto.Size(parsed); got != len(protoBytes) {
		t.Errorf("ProtoBuf re-serialization size = %d, want %d", got, len(protoBytes))
	}
}

// ---------------------------------------------------------------------------
// Negative and fail-closed tests.
// ---------------------------------------------------------------------------

func TestDecodeNegative(t *testing.T) {
	schema := testSchema(t)
	cases := []struct {
		name string
		wire string
		want ErrorCode
	}{
		{"unknown EPD", "7e0601c9", ErrUnknownEPD},
		{"unknown message type", "2e0601ca", ErrUnknownMessageType},
		{"truncated header", "2e06", ErrTruncated},
		{"truncated TLV-E value", "2e0601c979001701604402030100c8030301019004030101f405030103", ErrTruncated},
		{"invalid IE length", "2e0601c9790000", ErrInvalidLength},
		{"unknown IEI", "2e0601c93f01", ErrUnknownIEI},
		{"duplicate IE", "2e0601c959245924", ErrDuplicateIE},
		{"spare bits not zero", "2e0601c92803000080", ErrFixedBits},
		{"direction-forbidden EPS bearer identity", "2e0601c9790006016041070100", ErrConditionViolation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := schema.Decode(mustHex(t, tc.wire), DecodeOptions{})
			if err == nil {
				t.Fatalf("decode unexpectedly succeeded")
			}
			if !IsCode(err, tc.want) {
				t.Fatalf("decode error = %v (code %s), want %s", err, CodeOf(err), tc.want)
			}
		})
	}
}

func TestUnsupportedRuleFailsClosed(t *testing.T) {
	schema := testSchema(t)
	cases := []struct {
		name     string
		wire     string
		wantRule string
	}{
		// Mapped EPS bearer contexts needs an alternate-IEI rule.
		{"alternate-iei rule", "2e0601c97f000400000000", "R-MAPPED-EPS-LEGACY-IEI-7F"},
		// ePCO needs length-width and consistency rules.
		{"length-width rule", "2e0601c97b000100", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := schema.Decode(mustHex(t, tc.wire), DecodeOptions{})
			if err == nil {
				t.Fatal("decode unexpectedly succeeded")
			}
			if !IsCode(err, ErrUnsupportedRule) {
				t.Fatalf("decode error = %v (code %s), want %s", err, CodeOf(err), ErrUnsupportedRule)
			}
		})
	}
}

func TestIncompleteRuleFailsClosed(t *testing.T) {
	schema := testSchema(t)
	// Non-3GPP delay budget (0x73) reaches the INCOMPLETE
	// R-NON-3GPP-DELAY-BUDGET-ENTRY-LAYOUT rule; the engine must reject it
	// before interpreting bytes it cannot bound.
	_, err := schema.Decode(mustHex(t, "2e0601c973000401020304"), DecodeOptions{})
	if err == nil {
		t.Fatal("decode unexpectedly succeeded for an INCOMPLETE rule")
	}
	if !IsCode(err, ErrIncompleteRule) {
		t.Fatalf("decode error = %v (code %s), want %s", err, CodeOf(err), ErrIncompleteRule)
	}
	if CodeOf(err) == ErrIncompleteRule && err.(*Error).RuleID == "" {
		t.Errorf("INCOMPLETE rule error does not name the rule id: %v", err)
	}
}

func TestUnknownDelegationBoundaryFailsClosed(t *testing.T) {
	schema := testSchema(t)
	// The engine's delegated-structure support is limited to known boundaries.
	// Exercise the fail-closed branch directly: the pinned schema's only unknown
	// boundary rule is the INCOMPLETE forward-compatibility rule (covered above).
	rule := &Rule{
		ID:        "R-TEST-UNKNOWN-DELEGATION",
		Kind:      ruleKindDelegatedStructure,
		Readiness: readinessDelegated,
		Delegated: &DelegatedRule{BoundaryKnown: false},
	}
	err := schema.checkRuleExecutable(rule)
	if err == nil || !IsCode(err, ErrDelegationRequired) {
		t.Fatalf("checkRuleExecutable = %v, want ErrDelegationRequired", err)
	}
}

func TestEncodeContextFailsClosed(t *testing.T) {
	schema := testSchema(t)
	decoded, err := schema.Decode(mustHex(t, openAMSMVector), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Missing context: the IE inclusion decision is caller-supplied and must
	// never default.
	if _, err := schema.Encode(decoded.Message, EncodeOptions{}); err == nil || !IsCode(err, ErrMissingContext) {
		t.Fatalf("encode without context = %v, want ErrMissingContext", err)
	}
	// Context contradicts the ProtoBuf message presence.
	_, err = schema.Encode(decoded.Message, EncodeOptions{Context: map[string]bool{"ue_requests_qos_flow_descriptions": false}})
	if err == nil || !IsCode(err, ErrConditionViolation) {
		t.Fatalf("encode with false context = %v, want ErrConditionViolation", err)
	}
}

// TestForwardCompatibilityIncompleteFailsClosed proves the forward-compatibility
// INCOMPLETE rule also fails closed (it is not a known 0xC9 requirement, but it
// is reachable from the Requested QoS rules IE).
func TestForwardCompatibilityIncompleteFailsClosed(t *testing.T) {
	schema := testSchema(t)
	_, err := schema.Decode(mustHex(t, "2e0601c97a000100"), DecodeOptions{})
	if err == nil || !IsCode(err, ErrIncompleteRule) {
		t.Fatalf("decode = %v, want ErrIncompleteRule for the INCOMPLETE forward-compatibility rule", err)
	}
}

// TestEncodeMissingMandatoryField proves a missing mandatory nested field fails
// closed on encode. The ProtoBuf message is cleared of its oneof selection: a
// QoS flow parameter must carry exactly one value member.
func TestEncodeMissingMandatoryField(t *testing.T) {
	schema := testSchema(t)
	decoded, err := schema.Decode(mustHex(t, openAMSMVector), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	flow := repeatedField(subMessageField(decoded.Message.ProtoReflect(), "requested_qos_flow_descriptions"), "qos_flow_descriptions").Get(0).Message()
	params := repeatedField(flow, "parameters")
	parameter := params.Get(0).Message()
	oneof := parameter.Descriptor().Oneofs().ByName("value")
	for i := 0; i < oneof.Fields().Len(); i++ {
		parameter.Clear(oneof.Fields().Get(i))
	}
	_, err = schema.Encode(decoded.Message, EncodeOptions{Context: map[string]bool{"ue_requests_qos_flow_descriptions": true}})
	if err == nil || !IsCode(err, ErrMissingMandatory) {
		t.Fatalf("encode with missing oneof member = %v, want ErrMissingMandatory", err)
	}
}

func TestEncodeRejectsNonNASMessage(t *testing.T) {
	schema := testSchema(t)
	decoded, err := schema.Decode(mustHex(t, openAMSMVector), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ie := subMessageField(decoded.Message.ProtoReflect(), "requested_qos_flow_descriptions")
	_, err = schema.Encode(ie.Interface(), EncodeOptions{})
	if err == nil || !IsCode(err, ErrNotNASMessage) {
		t.Fatalf("encode of an IE message = %v, want ErrNotNASMessage", err)
	}
}

func TestLoadIdentityFailsClosed(t *testing.T) {
	path := os.Getenv("CA_NAS_DESCRIPTOR_SET")
	if path == "" {
		t.Skip("CA_NAS_DESCRIPTOR_SET is not provisioned")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(data, LoadOptions{ExpectedSHA256: "0000000000000000000000000000000000000000000000000000000000000000"}); !IsCode(err, ErrDescriptorDigestMismatch) {
		t.Fatalf("wrong digest = %v, want ErrDescriptorDigestMismatch", err)
	}
	if _, err := Load(data, LoadOptions{SupportedSchemaVersions: []string{"9.9.9"}}); !IsCode(err, ErrUnsupportedSchemaVersion) {
		t.Fatalf("unsupported schema version = %v, want ErrUnsupportedSchemaVersion", err)
	}
	if _, err := Load(data, LoadOptions{SupportedRegistryVersions: []uint32{999}}); !IsCode(err, ErrUnsupportedRegistryVersion) {
		t.Fatalf("unsupported registry version = %v, want ErrUnsupportedRegistryVersion", err)
	}
}
