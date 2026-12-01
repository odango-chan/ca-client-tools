package codec

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestDecodeReleaseRequestHeaderOnlyVector(t *testing.T) {
	result, err := DecodeReleaseRequestFacade([]byte{0x2e, 0x05, 0x01, 0xd1})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Status != StatusSuccess {
		t.Fatalf("status = %s, want SUCCESS: %+v", result.Status, result)
	}
	if result.MessageType != MessageTypeReleaseRequest || result.MessageTypeCode != 209 {
		t.Fatalf("message type = %s/%d, want PDU_SESSION_RELEASE_REQUEST/209", result.MessageType, result.MessageTypeCode)
	}
	if result.Header == nil || result.Header.PDUSessionIdentity != 5 || result.Header.ProcedureTransactionIdentity != 1 {
		t.Fatalf("header = %+v, want PSI=5 PTI=1", result.Header)
	}
	if result.ConsumedBits != 32 || result.TotalBits != 32 {
		t.Fatalf("cursor = %d/%d, want 32/32", result.ConsumedBits, result.TotalBits)
	}
	if !result.Complete || !result.Qualified || !result.ReencodeEligible || !result.ReencodeVerified {
		t.Fatalf("qualification flags are not all true: %+v", result)
	}
	if len(result.IEToDo) != 0 {
		t.Fatalf("ieToDo = %v, want empty", result.IEToDo)
	}
	output := RenderOutput(result)
	if output.Message == nil || len(output.Diagnostics) != 1 || output.Diagnostics[0].Code != DiagRawBytesPreserved {
		t.Fatalf("unexpected output: %+v", output)
	}
	encoded, err := MarshalOutput(output)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := CheckSchema(encoded); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := CheckInvariants(encoded); err != nil {
		t.Fatalf("invariants: %v", err)
	}
}

func TestDecodeReleaseRequestNegativeVectors(t *testing.T) {
	cases := []struct {
		name       string
		input      []byte
		status     Status
		code       int
		msgType    string
		diag       string
		consumed   int
		hasHeader  bool
		hasMessage bool
	}{
		{
			name: "truncated header", input: []byte{0x2e, 0x05, 0x01},
			status: StatusInvalid, code: 0, msgType: MessageTypeUnknown, diag: DiagNASLengthInvalid,
			consumed: 0,
		},
		{
			name: "wrong epd", input: []byte{0x2f, 0x05, 0x01, 0xd1},
			status: StatusInvalid, code: 0, msgType: MessageTypeUnknown, diag: DiagNASHeaderInvalid,
			consumed: 0,
		},
		{
			name: "psi zero", input: []byte{0x2e, 0x00, 0x01, 0xd1},
			status: StatusInvalid, code: 0, msgType: MessageTypeUnknown, diag: DiagNASHeaderInvalid,
			consumed: 0,
		},
		{
			name: "pti overflow", input: []byte{0x2e, 0x05, 0xff, 0xd1},
			status: StatusInvalid, code: 0, msgType: MessageTypeUnknown, diag: DiagNASHeaderInvalid,
			consumed: 0,
		},
		{
			name: "release complete is out of scope", input: []byte{0x2e, 0x05, 0x07, 0xd4},
			status: StatusUnsupportedMessage, code: 212, msgType: MessageTypeReleaseComplete,
			diag: DiagMessageTypeOutOfScope, consumed: 32, hasHeader: true,
		},
		{
			name: "unknown message type", input: []byte{0x2e, 0x05, 0x01, 0xc1},
			status: StatusUnsupportedMessage, code: 0xc1, msgType: MessageTypeUnknown,
			diag: DiagMessageTypeUnknown, consumed: 32, hasHeader: true,
		},
		{
			name: "unknown iei", input: []byte{0x2e, 0x05, 0x01, 0xd1, 0x12},
			status: StatusUnsupportedIE, code: 209, msgType: MessageTypeReleaseRequest,
			diag: DiagNASUnknownIEI, consumed: 32, hasHeader: true,
		},
		{
			name: "duplicate iei", input: []byte{0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01, 0x59, 0x01},
			status: StatusDuplicateIE, code: 209, msgType: MessageTypeReleaseRequest,
			diag: DiagNASDuplicateIEI, consumed: 48, hasHeader: true,
		},
		{
			name: "truncated cause value", input: []byte{0x2e, 0x05, 0x01, 0xd1, 0x59},
			status: StatusInvalid, code: 0, msgType: MessageTypeUnknown, diag: DiagNASLengthInvalid,
			consumed: 0,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeReleaseRequest(testCase.input)
			if result.Status != testCase.status {
				t.Fatalf("status = %s, want %s: %+v", result.Status, testCase.status, result)
			}
			if result.MessageType != testCase.msgType || result.MessageTypeCode != testCase.code {
				t.Fatalf("message type = %s/%d, want %s/%d", result.MessageType, result.MessageTypeCode, testCase.msgType, testCase.code)
			}
			if result.ConsumedBits != testCase.consumed {
				t.Fatalf("consumedBits = %d, want %d", result.ConsumedBits, testCase.consumed)
			}
			if (result.Header != nil) != testCase.hasHeader {
				t.Fatalf("header presence = %v, want %v", result.Header != nil, testCase.hasHeader)
			}
			if !hasDiagnostic(result.Diagnostics, testCase.diag) {
				t.Fatalf("diagnostics = %+v, want %s", result.Diagnostics, testCase.diag)
			}
			output := RenderOutput(result)
			if (output.Message != nil) != testCase.hasMessage {
				t.Fatalf("message presence = %v, want %v", output.Message != nil, testCase.hasMessage)
			}
			encoded, err := MarshalOutput(output)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if err := CheckSchema(encoded); err != nil {
				t.Fatalf("schema: %v", err)
			}
			if err := CheckInvariants(encoded); err != nil {
				t.Fatalf("invariants: %v", err)
			}
		})
	}
}

func TestDecodeReleaseRequestSupportedOptionalIEIsNotQualified(t *testing.T) {
	// Cause5GSM is structurally understood by the pinned upstream decoder but
	// is not a first-batch projection field. It must not be silently dropped and
	// promoted to SUCCESS.
	result := DecodeReleaseRequest([]byte{0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01})
	if result.Status != StatusNotQualified {
		t.Fatalf("status = %s, want NOT_QUALIFIED: %+v", result.Status, result)
	}
	if !result.Complete || !result.ProjectionValid {
		t.Fatalf("structurally complete result expected: %+v", result)
	}
	if result.ConsumedBits != result.TotalBits {
		t.Fatalf("consumedBits = %d, want totalBits %d", result.ConsumedBits, result.TotalBits)
	}
	if !hasDiagnostic(result.Diagnostics, DiagNASNotQualified) {
		t.Fatalf("diagnostics = %+v, want NAS_NOT_QUALIFIED", result.Diagnostics)
	}
	output := RenderOutput(result)
	if output.Message == nil || *output.Message != (OutputMessage{}) {
		t.Fatalf("message projection = %+v, want empty object", output.Message)
	}
	encoded, err := MarshalOutput(output)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := CheckInvariants(encoded); err != nil {
		t.Fatalf("invariants: %v", err)
	}
}

// TestOutputSchemaConformance executes all 32 normative fixture cases. The
// fixture set separates standard JSON Schema violations from cross-field
// Producer invariant violations, and the runner must agree with both.
func TestOutputSchemaConformance(t *testing.T) {
	path := "../../contracts/provider-bindings/v3/schemas/codec/nas-pdu-session-release-request-output.conformance.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read conformance fixture: %v", err)
	}
	var fixture struct {
		Cases []struct {
			ID                    string          `json:"id"`
			ExpectSchemaValid     bool            `json:"expectSchemaValid"`
			ExpectInvariantsValid bool            `json:"expectInvariantsValid"`
			Instance              json.RawMessage `json:"instance"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode conformance fixture: %v", err)
	}
	if len(fixture.Cases) != 32 {
		t.Fatalf("conformance cases = %d, want 32", len(fixture.Cases))
	}
	for _, testCase := range fixture.Cases {
		t.Run(testCase.ID, func(t *testing.T) {
			schemaErr := CheckSchema(testCase.Instance)
			if (schemaErr == nil) != testCase.ExpectSchemaValid {
				t.Fatalf("schema valid = %v, want %v (err=%v)", schemaErr == nil, testCase.ExpectSchemaValid, schemaErr)
			}
			invariantErr := CheckInvariants(testCase.Instance)
			if (invariantErr == nil) != testCase.ExpectInvariantsValid {
				t.Fatalf("invariants valid = %v, want %v (err=%v)", invariantErr == nil, testCase.ExpectInvariantsValid, invariantErr)
			}
		})
	}
}

// TestOutputMatchesNormativeVectors proves the three fixed raw vectors produce
// exactly the expected normative instances, not merely a Schema-valid shape.
func TestOutputMatchesNormativeVectors(t *testing.T) {
	fixtures := map[string][]byte{
		"success_header_only_d1":     {0x2e, 0x05, 0x01, 0xd1},
		"invalid_truncated_3_octets": {0x2e, 0x05, 0x01},
		"unsupported_message_d4":     {0x2e, 0x05, 0x07, 0xd4},
	}
	expected := normativeInstances(t)
	for _, id := range []string{"success_header_only_d1", "invalid_truncated_3_octets", "unsupported_message_d4"} {
		t.Run(id, func(t *testing.T) {
			result := DecodeReleaseRequest(fixtures[id])
			encoded, err := MarshalOutput(RenderOutput(result))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var actual any
			if err := json.Unmarshal(encoded, &actual); err != nil {
				t.Fatalf("unmarshal actual: %v", err)
			}
			var want any
			if err := json.Unmarshal(expected[id], &want); err != nil {
				t.Fatalf("unmarshal expected: %v", err)
			}
			if !reflect.DeepEqual(actual, want) {
				actualPretty, _ := json.MarshalIndent(actual, "", "  ")
				wantPretty, _ := json.MarshalIndent(want, "", "  ")
				t.Fatalf("output mismatch\nactual: %s\nwant:   %s", actualPretty, wantPretty)
			}
		})
	}
}

func normativeInstances(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	path := "../../contracts/provider-bindings/v3/schemas/codec/nas-pdu-session-release-request-output.conformance.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read conformance fixture: %v", err)
	}
	var fixture struct {
		Cases []struct {
			ID       string          `json:"id"`
			Instance json.RawMessage `json:"instance"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode conformance fixture: %v", err)
	}
	result := make(map[string]json.RawMessage, len(fixture.Cases))
	for _, testCase := range fixture.Cases {
		result[testCase.ID] = testCase.Instance
	}
	return result
}

func hasDiagnostic(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}

func TestDecodeReleaseRequestRejectsMalformedNestedEPCO(t *testing.T) {
	// The outer TLV-E framing is valid (length=5), but the nested EPCO option
	// declares five value octets while only one remains. The pinned Free5GC
	// decoder must reject this instead of the facade calling it NOT_QUALIFIED.
	input := []byte{0x2e, 0x05, 0x01, 0xd1, 0x7b, 0x00, 0x05, 0x80, 0x00, 0x01, 0x05, 0x00}
	result := DecodeReleaseRequest(input)
	if result.Status != StatusInvalid {
		t.Fatalf("status = %s, want INVALID: %+v", result.Status, result)
	}
	if result.Complete || result.ProjectionValid || result.StructuralParse {
		t.Fatalf("malformed EPCO was marked complete/valid: %+v", result)
	}
	if result.Header != nil || result.MessageType != MessageTypeUnknown || result.MessageTypeCode != 0 {
		t.Fatalf("malformed EPCO retained a parsed message header: %+v", result)
	}
	if result.ConsumedBits != 0 || result.TotalBits != len(input)*8 {
		t.Fatalf("cursor = %d/%d, want 0/%d", result.ConsumedBits, result.TotalBits, len(input)*8)
	}
	if !hasDiagnostic(result.Diagnostics, DiagNASLengthInvalid) {
		t.Fatalf("diagnostics = %+v, want NAS_LENGTH_INVALID", result.Diagnostics)
	}
	encoded, err := MarshalOutput(RenderOutput(result))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := CheckSchema(encoded); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := CheckInvariants(encoded); err != nil {
		t.Fatalf("invariants: %v", err)
	}
}
