package providerapp

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	aper "github.com/free5gc/ngap/aper"
	ngapie "github.com/free5gc/ngap/ie"

	"github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
	"github.com/odango-chan/ca-client-tools/internal/schemacheck"
	"github.com/odango-chan/ca-client-tools/protocol/codec"
)

// TestCodecResponsePreservesExactIntegers is the R2 boundary proof. The Provider
// parse entry point must never round a JSON integer through float64: every value
// below, including 2^53+1, must survive a re-serialization byte for byte.
func TestCodecResponsePreservesExactIntegers(t *testing.T) {
	numbers := []string{
		"0",
		"1",
		"9007199254740991", // 2^53-1, largest exact float64 integer
		"9007199254740992", // 2^53
		"9007199254740993", // 2^53+1, NOT representable as float64
		"9223372036854775807",
		"-9223372036854775808",
	}
	for _, number := range numbers {
		raw := []byte(`{"value":` + number + `}`)
		object, err := codecResponse(raw)
		if err != nil {
			t.Fatalf("codecResponse(%s): %v", number, err)
		}
		if _, ok := object["value"].(json.Number); !ok {
			t.Fatalf("value %s is %T, want json.Number", number, object["value"])
		}
		encoded, err := json.Marshal(object)
		if err != nil {
			t.Fatalf("marshal %s: %v", number, err)
		}
		if string(encoded) != string(raw) {
			t.Fatalf("precision lost: %s -> %s", raw, encoded)
		}
	}
}

func TestCodecResponseRejectsInvalidDocuments(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty document", ""},
		{"whitespace only", "   \n\t "},
		{"non-object top level array", `[{"value":1}]`},
		{"non-object top level string", `"plain"`},
		{"non-object top level number", `123`},
		{"non-object top level null", `null`},
		{"trailing second JSON value", `{"value":1}{"value":2}`},
		{"trailing garbage", `{"value":1} trailing`},
		{"malformed", `{"value":`},
		{"duplicate key", `{"value":1,"value":2}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := codecResponse([]byte(testCase.raw)); err == nil {
				t.Fatalf("codecResponse accepted %q", testCase.raw)
			}
		})
	}
}

// TestN2MaxLegalBitRateOnRealChain drives the declared ASN.1 upper bound of an
// NGAP BitRate (valueUB 4,000,000,000,000, taken from the pinned ie.BitRate
// constraint) through the real Artifact Store -> Codec -> Provider Runtime ->
// Result chain and asserts the exact decimal value plus a re-serialization that
// keeps the decimal form.
//
// The declared bound is below 2^53, so this test proves the chain carries the
// wire value exactly; it cannot by itself prove the float64 fix, which the
// controlled response test below does. Note the pinned APER implementation does
// not reject values slightly above the declared bound, so "max legal" here means
// the declared constraint, not an enforced encoder limit.
func TestN2MaxLegalBitRateOnRealChain(t *testing.T) {
	const maxLegal = int64(4000000000000)
	request := &ngapie.PDUSessionResourceSetupRequestTransfer{
		ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceSetupRequestTransferIEs{
			List: []ngapie.PDUSessionResourceSetupRequestTransferIEs{
				{PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
					PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: maxLegal},
					PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 1},
				}},
				// The mandatory transfer IEs are present too, so the chain is
				// exercised on a qualified result rather than on an incomplete
				// container.
				{ULNGUUPTNLInformation: &ngapie.UPTransportLayerInformation{Choice: &ngapie.GTPTunnel{
					GTPTEID:               &ngapie.GTPTEID{Value: aper.OctetString([]byte{1, 2, 3, 4})},
					TransportLayerAddress: &ngapie.TransportLayerAddress{Value: aper.BitString{Bytes: []byte{0x0a, 0x00, 0x00, 0x01}, BitLength: 32}},
				}}},
				{PDUSessionType: &ngapie.PDUSessionType{Value: 1}},
				{QosFlowSetupRequestList: &ngapie.QosFlowSetupRequestList{List: []ngapie.QosFlowSetupRequestItem{{
					QosFlowIdentifier: &ngapie.QosFlowIdentifier{Value: 1},
					QosFlowLevelQosParameters: &ngapie.QosFlowLevelQosParameters{
						QosCharacteristics: &ngapie.QosCharacteristics{
							Choice: &ngapie.NonDynamic5QIDescriptor{FiveQI: &ngapie.FiveQI{Value: 9}},
						},
						AllocationAndRetentionPriority: &ngapie.AllocationAndRetentionPriority{
							PriorityLevelARP:        &ngapie.PriorityLevelARP{Value: 1},
							PreEmptionCapability:    &ngapie.PreEmptionCapability{Value: 0},
							PreEmptionVulnerability: &ngapie.PreEmptionVulnerability{Value: 0},
						},
					},
				}}}},
			},
		},
	}
	raw, err := codec.EncodeN2Transfer(codec.N2RootSetupRequest, request)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	server := hostArtifactServer(t, "application/vnd.3gpp.ngap", "n2Message", raw)
	runtime := codecRuntime(t, server, true)
	result, err := runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2-max-legal", map[string]any{
		"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
		"n2_root": codec.N2RootSetupRequest,
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	response, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("response = %#v", result.Response)
	}
	projection, _ := response["projection"].(map[string]any)
	ambr, _ := projection["sessionAmbr"].(map[string]any)
	if _, isNumber := ambr["downlink"].(json.Number); !isNumber {
		t.Fatalf("downlink is %T, want json.Number", ambr["downlink"])
	}
	if got := fmt.Sprint(ambr["downlink"]); got != "4000000000000" {
		t.Fatalf("downlink = %s, want 4000000000000", got)
	}
	if got := fmt.Sprint(ambr["uplink"]); got != "1" {
		t.Fatalf("uplink = %s, want 1 (directions must not be merged)", got)
	}

	// Re-serializing the Result must keep the decimal form, not an exponent.
	encoded, err := json.Marshal(result.Response)
	if err != nil {
		t.Fatalf("re-marshal: %v", err)
	}
	if !strings.Contains(string(encoded), `"downlink":4000000000000`) {
		t.Fatalf("re-serialized result lost the decimal form: %s", encoded)
	}
	if strings.Contains(string(encoded), "e+") {
		t.Fatalf("re-serialized result used an exponent form: %s", encoded)
	}
}

// TestProviderControlledResponseKeepsIntegerAboveFloat64Precision pushes
// 9007199254740993 through the actual Provider validation, return and
// serialization path. A legal NGAP BitRate cannot carry it (valueUB is
// 4,000,000,000,000), so the document is a controlled Codec response shaped
// exactly like a real family output and validated against the real N2 Output
// Schema by the same function the handler uses.
func TestProviderControlledResponseKeepsIntegerAboveFloat64Precision(t *testing.T) {
	const big = "9007199254740993"

	setupRequest, err := hex.DecodeString("00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000700010000091d00")
	if err != nil {
		t.Fatalf("vector: %v", err)
	}
	// The production runtime compiles exactly these embedded bytes; compiling
	// them here exercises the same real N2 Output Schema the handler validates
	// against.
	schema, err := schemacheck.Compile(providerbindings.N2SMTransferDecodeOutputSchema)
	if err != nil {
		t.Fatalf("compile N2 output schema: %v", err)
	}

	// Start from a real Codec output so the controlled document keeps the shape
	// the Provider actually produces, then substitute the out-of-wire-range
	// integer in the projection.
	decoded := codec.DecodeN2Transfer(codec.N2RootSetupRequest, setupRequest)
	realOutput, err := codec.MarshalN2FamilyOutput(codec.RenderN2FamilyOutput(decoded))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	document, err := codecResponse(realOutput)
	if err != nil {
		t.Fatalf("codecResponse: %v", err)
	}
	projection, _ := document["projection"].(map[string]any)
	ambr, ok := projection["sessionAmbr"].(map[string]any)
	if !ok {
		t.Fatalf("controlled document has no sessionAmbr: %#v", projection)
	}
	ambr["downlink"] = json.Number(big)

	controlled, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal controlled: %v", err)
	}

	result, err := codecProviderResult(controlled, schema)
	if err != nil {
		t.Fatalf("controlled response rejected by the real Provider path: %v", err)
	}
	returned, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("returned response = %#v", result.Response)
	}
	returnedProjection, _ := returned["projection"].(map[string]any)
	returnedAMBR, _ := returnedProjection["sessionAmbr"].(map[string]any)
	if _, isNumber := returnedAMBR["downlink"].(json.Number); !isNumber {
		t.Fatalf("downlink is %T, want json.Number", returnedAMBR["downlink"])
	}
	if got := fmt.Sprint(returnedAMBR["downlink"]); got != big {
		t.Fatalf("downlink = %s, want %s (float64 would yield 9007199254740992)", got, big)
	}

	// The Provider must be able to serialize the Result without changing it.
	encoded, err := json.Marshal(result.Response)
	if err != nil {
		t.Fatalf("re-marshal: %v", err)
	}
	if !strings.Contains(string(encoded), `"downlink":9007199254740993`) {
		t.Fatalf("serialized result lost precision: %s", encoded)
	}
}

// the same number-preserving document that was validated: the Response fields are
// json.Number, never float64.
func TestCodecProviderResponseCarriesExactNumbers(t *testing.T) {
	nasVector := []byte{0x2e, 0x05, 0x01, 0xd1}
	nasServer := hostArtifactServer(t, "application/vnd.3gpp.5gnas", "n1Message", nasVector)
	nasRuntime := codecRuntime(t, nasServer, true)
	nasResult, err := nasRuntime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-nas-precision", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	})
	if err != nil {
		t.Fatalf("NAS invoke: %v", err)
	}
	nasResponse, ok := nasResult.Response.(map[string]any)
	if !ok {
		t.Fatalf("NAS response = %#v", nasResult.Response)
	}
	if _, isNumber := nasResponse["messageTypeCode"].(json.Number); !isNumber {
		t.Fatalf("NAS messageTypeCode is %T, want json.Number", nasResponse["messageTypeCode"])
	}
	if _, isNumber := nasResponse["rawLength"].(json.Number); !isNumber {
		t.Fatalf("NAS rawLength is %T, want json.Number", nasResponse["rawLength"])
	}

	// One evidenced SetupRequest vector: small integers only, but the same parse
	// path must be in force.
	setupRequest, err := hex.DecodeString("00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000700010000091d00")
	if err != nil {
		t.Fatalf("vector: %v", err)
	}
	n2Server := hostArtifactServer(t, "application/vnd.3gpp.ngap", "n2Message", setupRequest)
	n2Runtime := codecRuntime(t, n2Server, true)
	n2Result, err := n2Runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2-precision", map[string]any{
		"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
		"n2_root": "PDUSessionResourceSetupRequestTransfer",
	})
	if err != nil {
		t.Fatalf("N2 invoke: %v", err)
	}
	n2Response, ok := n2Result.Response.(map[string]any)
	if !ok {
		t.Fatalf("N2 response = %#v", n2Result.Response)
	}
	projection, _ := n2Response["projection"].(map[string]any)
	ambr, _ := projection["sessionAmbr"].(map[string]any)
	if _, isNumber := ambr["downlink"].(json.Number); !isNumber {
		t.Fatalf("N2 downlink is %T, want json.Number", ambr["downlink"])
	}
	// The exact decimal form must survive: a float64 would print as 1e+06.
	if got := fmt.Sprint(ambr["downlink"]); got != "1000000" {
		t.Fatalf("N2 downlink = %s, want 1000000", got)
	}
}
