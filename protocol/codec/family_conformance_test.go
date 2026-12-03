package codec

import (
	"testing"

	ngapie "github.com/free5gc/ngap/ie"

	providerbindings "github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
	"github.com/odango-chan/ca-client-tools/internal/schemacheck"
)

func compiledFamilySchema(t *testing.T, raw []byte) *schemacheck.Schema {
	t.Helper()
	schema, err := schemacheck.Compile(raw)
	if err != nil {
		t.Fatalf("compile family schema: %v", err)
	}
	return schema
}

// TestNASFamilyOutputConformance validates every rendered NAS result against the
// published Output Schema and the Producer invariants.
func TestNASFamilyOutputConformance(t *testing.T) {
	schema := compiledFamilySchema(t, providerbindings.NAS5GSMDecodeOutputSchema)
	vectors := map[string][]byte{
		"success_d1_header": {0x2e, 0x05, 0x01, 0xd1},
		"success_d1_cause":  {0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01},
		"invalid_truncated": {0x2e, 0x05, 0x01},
		"invalid_epd":       {0x2f, 0x05, 0x01, 0xd1},
		"unknown_message":   {0x2e, 0x05, 0x01, 0x77},
		"unknown_iei":       {0x2e, 0x05, 0x01, 0xd1, 0x12},
		"duplicate_iei":     {0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01, 0x59, 0x02},
		"unqualified_ca":    {0x2e, 0x05, 0x01, 0xca, 0x01},
	}
	for name, raw := range vectors {
		t.Run(name, func(t *testing.T) {
			result := DecodeNAS5GSM(raw)
			encoded, err := MarshalNASFamilyOutput(RenderNASFamilyOutput(result))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if err := schema.Validate(encodedJSON(t, encoded)); err != nil {
				t.Fatalf("schema: %v\n%s", err, encoded)
			}
			if err := CheckNASFamilyInvariants(encoded); err != nil {
				t.Fatalf("invariants: %v\n%s", err, encoded)
			}
		})
	}
}

// TestN2FamilyOutputConformance validates every rendered N2 result against the
// published Output Schema and the Producer invariants.
func TestN2FamilyOutputConformance(t *testing.T) {
	schema := compiledFamilySchema(t, providerbindings.N2SMTransferDecodeOutputSchema)
	setupRequest := mustHex(t, "00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000700010000091d00")
	releaseResponse, err := EncodeN2Transfer(N2RootReleaseResponse, &ngapie.PDUSessionResourceReleaseResponseTransfer{})
	if err != nil {
		t.Fatalf("encode release response: %v", err)
	}
	cases := []struct {
		name string
		root string
		raw  []byte
	}{
		{"setup_request", N2RootSetupRequest, setupRequest},
		{"release_response", N2RootReleaseResponse, releaseResponse},
		{"unknown_root", "PDUSessionResourceBogusTransfer", []byte{0x00}},
		{"truncated", N2RootSetupRequest, []byte{0x00}},
		{"empty", N2RootReleaseCommand, nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeN2Transfer(testCase.root, testCase.raw)
			encoded, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(result))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if err := schema.Validate(encodedJSON(t, encoded)); err != nil {
				t.Fatalf("schema: %v\n%s", err, encoded)
			}
			if err := CheckN2FamilyInvariants(encoded); err != nil {
				t.Fatalf("invariants: %v\n%s", err, encoded)
			}
		})
	}
}

func encodedJSON(t *testing.T, raw []byte) any {
	t.Helper()
	value, err := schemacheck.DecodeJSON(raw)
	if err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return value
}

// TestN2DuplicatesAndExtensions proves that duplicate IEs and NGAP extension
// containers are reported explicitly instead of being silently accepted.
func TestN2DuplicatesAndExtensions(t *testing.T) {
	mbpr := &ngapie.PDUSessionAggregateMaximumBitRate{
		PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: 1000},
		PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 1000},
	}
	duplicate := &ngapie.PDUSessionResourceSetupRequestTransfer{
		ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceSetupRequestTransferIEs{
			List: []ngapie.PDUSessionResourceSetupRequestTransferIEs{
				{PDUSessionAggregateMaximumBitRate: mbpr},
				{PDUSessionAggregateMaximumBitRate: mbpr},
			},
		},
	}
	raw, err := EncodeN2Transfer(N2RootSetupRequest, duplicate)
	if err != nil {
		t.Fatalf("encode duplicate: %v", err)
	}
	result := DecodeN2Transfer(N2RootSetupRequest, raw)
	if result.Status != StatusDuplicateIE {
		t.Fatalf("duplicate status = %s, want DUPLICATE_IE: %+v", result.Status, result)
	}
	if !hasDiagnostic(result.Diagnostics, DiagN2DuplicateIE) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}

	extension := &ngapie.PDUSessionResourceReleaseCommandTransfer{
		Cause: &ngapie.Cause{Choice: &ngapie.CauseNas{Value: ngapie.CauseNasPresentNormalRelease}},
		IEExtensions: &ngapie.ProtocolExtensionContainerPDUSessionResourceReleaseCommandTransferExtIEs{
			List: []ngapie.PDUSessionResourceReleaseCommandTransferExtIEs{{
				Id:          &ngapie.ProtocolExtensionID{Value: 999},
				Criticality: &ngapie.Criticality{Value: 1},
			}},
		},
	}
	raw, err = EncodeN2Transfer(N2RootReleaseCommand, extension)
	if err != nil {
		t.Fatalf("encode extension: %v", err)
	}
	result = DecodeN2Transfer(N2RootReleaseCommand, raw)
	if result.Status != StatusNotQualified || !result.Qualification.ExtensionRisk {
		t.Fatalf("extension status = %s risk=%v: %+v", result.Status, result.Qualification.ExtensionRisk, result)
	}
	if !hasDiagnostic(result.Diagnostics, DiagN2ExtensionPresent) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

// TestN2ModifyRequestCoverage covers the Modify request container root, which
// is constructed through the trusted Encode helper.
func TestN2ModifyRequestCoverage(t *testing.T) {
	request := &ngapie.PDUSessionResourceModifyRequestTransfer{
		ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceModifyRequestTransferIEs{
			List: []ngapie.PDUSessionResourceModifyRequestTransferIEs{
				{PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
					PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: 2000},
					PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 2000},
				}},
			},
		},
	}
	raw, err := EncodeN2Transfer(N2RootModifyRequest, request)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	result := DecodeN2Transfer(N2RootModifyRequest, raw)
	// The evidenced ModifyRequest scope is IE 135 only, so an AMBR-only
	// ModifyRequest round-trips but is not qualified.
	if result.Status != StatusNotQualified || result.Qualification.Qualified {
		t.Fatalf("out-of-scope ModifyRequest must not qualify: %+v", result)
	}
	if result.Lifecycle != LifecycleModify || result.Direction != DirectionRequest {
		t.Fatalf("profile = %s/%s", result.Lifecycle, result.Direction)
	}
}
