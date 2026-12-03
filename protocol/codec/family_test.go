package codec

import (
	"encoding/hex"
	"testing"

	"github.com/free5gc/nas/ie"
	"github.com/free5gc/nas/message"
)

func mustHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatalf("hex: %v", err)
	}
	return decoded
}

func TestDecodeNASReleaseRequestHeaderOnly(t *testing.T) {
	result, err := DecodeNAS5GSMFacade([]byte{0x2e, 0x05, 0x01, 0xd1})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Status != StatusSuccess || !result.Qualification.Qualified {
		t.Fatalf("status = %s qualified=%v, want SUCCESS/true: %+v", result.Status, result.Qualification.Qualified, result)
	}
	if result.MessageType != NASMessageTypeReleaseRequest || result.Lifecycle != LifecycleRelease || result.Direction != DirectionUEToNetwork {
		t.Fatalf("message = %s/%s/%s", result.MessageType, result.Lifecycle, result.Direction)
	}
	if result.Header == nil || result.Header.PDUSessionIdentity != 5 {
		t.Fatalf("header = %+v", result.Header)
	}
}

func TestDecodeNASModificationRequestWithCause(t *testing.T) {
	// 0xC9 with Cause5GSM (TV 2) only. The message decodes, but the independent
	// 0xC9 evidence covers the Requested QoS IEs, so a Cause-only input is
	// outside the evidenced scope and must not be qualified.
	result := DecodeNAS5GSM([]byte{0x2e, 0x05, 0x01, 0xc9, 0x59, 0x01})
	if result.Status != StatusNotQualified {
		t.Fatalf("status = %s, want NOT_QUALIFIED: %+v", result.Status, result)
	}
	if result.Qualification.Qualified {
		t.Fatalf("out-of-scope input must not be qualified: %+v", result.Qualification)
	}
	if result.MessageType != NASMessageTypeModificationRequest || result.Lifecycle != LifecycleModify {
		t.Fatalf("message = %s/%s", result.MessageType, result.Lifecycle)
	}
	if result.Projection["cause5gsm"] != 1 {
		t.Fatalf("projection = %#v", result.Projection)
	}
}

func TestDecodeNASModificationCommandAuthorizedQoS(t *testing.T) {
	original := &message.PDUSessModCmd{
		PDUSessId: 5,
		PTI:       2,
		Cause5GSM: nil,
		SessAMBR: &ie.SessAMBR{
			UnitDownlink:  0x06,
			ValueDownlink: 100,
			UnitUplink:    0x06,
			ValueUplink:   50,
		},
	}
	raw, err := original.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	result := DecodeNAS5GSM(raw)
	if result.Status != StatusNotQualified || result.Qualification.Qualified {
		t.Fatalf("AMBR-only 0xCB is outside the evidenced Authorized QoS scope: %+v (%s)", result, hex.EncodeToString(raw))
	}
	if result.MessageType != NASMessageTypeModificationCommand || result.Lifecycle != LifecycleModify {
		t.Fatalf("message = %s", result.MessageType)
	}
	ambr, ok := result.Projection["sessionAmbr"].(map[string]any)
	if !ok || ambr["downlinkValue"] != uint64(100) {
		t.Fatalf("sessionAmbr = %#v", result.Projection["sessionAmbr"])
	}
}

func TestDecodeNASUnqualifiedMessageType(t *testing.T) {
	// 0xCA Modification Reject with mandatory cause: decodable but no
	// independent CA evidence, so it must never be qualified.
	result := DecodeNAS5GSM([]byte{0x2e, 0x05, 0x01, 0xca, 0x01})
	if result.Status != StatusNotQualified {
		t.Fatalf("status = %s, want NOT_QUALIFIED: %+v", result.Status, result)
	}
	if result.Qualification.Qualified {
		t.Fatal("unqualified message type claimed qualified")
	}
	if !hasDiagnostic(result.Diagnostics, DiagNASMessageOutOfSet) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestDecodeNASNegativeVectors(t *testing.T) {
	cases := []struct {
		name   string
		raw    []byte
		status Status
		diag   string
	}{
		{"truncated", []byte{0x2e, 0x05, 0x01}, StatusInvalid, DiagNASLengthInvalid},
		{"wrong epd", []byte{0x2f, 0x05, 0x01, 0xd1}, StatusInvalid, DiagNASHeaderInvalid},
		{"unknown message", []byte{0x2e, 0x05, 0x01, 0x77}, StatusUnsupportedMessage, DiagMessageTypeUnknown},
		{"unknown iei", []byte{0x2e, 0x05, 0x01, 0xd1, 0x12}, StatusUnsupportedIE, DiagNASUnknownIEI},
		{"duplicate iei", []byte{0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01, 0x59, 0x02}, StatusDuplicateIE, DiagNASDuplicateIE},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeNAS5GSM(testCase.raw)
			if result.Status != testCase.status {
				t.Fatalf("status = %s, want %s: %+v", result.Status, testCase.status, result)
			}
			if !hasDiagnostic(result.Diagnostics, testCase.diag) {
				t.Fatalf("diagnostics = %+v, want %s", result.Diagnostics, testCase.diag)
			}
		})
	}
}

func TestDecodeNASEPCOIsProjectionOnly(t *testing.T) {
	// 0xD4 Release Complete with Cause5GSM and an ePCO. ePCO stays outside the
	// typed projection: it must be reported as unprojected, never silently
	// dropped, and the raw bytes are never replaced by a re-encode.
	original := &message.PDUSessRelComplete{
		PDUSessId:           5,
		PTI:                 1,
		Cause5GSM:           &ie.Cause5GSM{Value: 0x01},
		ExtendedProtCfgOpts: &ie.ExtendedProtCfgOpts{FromMs: &ie.ExtCfgOptFromMs{IPv4LinkMTUReq: true}},
	}
	raw, err := original.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	result := DecodeNAS5GSM(raw)
	if result.Status != StatusNotQualified {
		t.Fatalf("status = %s, want NOT_QUALIFIED: %+v (%s)", result.Status, result, hex.EncodeToString(raw))
	}
	if result.Qualification.Qualified {
		t.Fatal("ePCO projection claimed qualified")
	}
	if !hasDiagnostic(result.Diagnostics, DiagNASUnprojectedIE) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestDecodeN2SetupRequestVector(t *testing.T) {
	raw := mustHex(t, "00000400820008080f4240200f4240008b000a01f0ac101f3d263f25910086000100008800070001000009"+
		"1d00")
	result := DecodeN2Transfer(N2RootSetupRequest, raw)
	if result.Status != StatusSuccess || !result.Qualification.Qualified {
		t.Fatalf("status = %s qualified=%v: %+v", result.Status, result.Qualification.Qualified, result)
	}
	if result.Lifecycle != LifecycleCreate || result.Direction != DirectionRequest {
		t.Fatalf("profile = %s/%s", result.Lifecycle, result.Direction)
	}
	ambr, ok := result.Projection["sessionAmbr"].(map[string]any)
	if !ok || ambr["downlink"] != int64(1000000) {
		t.Fatalf("sessionAmbr = %#v", result.Projection["sessionAmbr"])
	}
	flows, ok := result.Projection["qosFlows"].([]map[string]any)
	if !ok || len(flows) != 1 || flows[0]["qfi"] != int64(1) || flows[0]["fiveQi"] != int64(9) {
		t.Fatalf("qosFlows = %#v", result.Projection["qosFlows"])
	}
}

func TestNASDuplicateIEIFraming(t *testing.T) {
	// Duplicate detection walks the per-message optional IE framing profile.
	// Append a second copy of an already decoded TV IE and require DUPLICATE_IE
	// instead of a silent last-wins decode.
	cases := []struct {
		name string
		raw  []byte
	}{
		{"modification request cause", []byte{0x2e, 0x05, 0x01, 0xc9, 0x59, 0x01, 0x59, 0x02}},
		{"release complete cause", []byte{0x2e, 0x05, 0x01, 0xd4, 0x59, 0x01, 0x59, 0x02}},
		{"establishment request pdu session type", []byte{0x2e, 0x05, 0x01, 0xc1, 0x00, 0x00, 0x90, 0x90, 0x01}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeNAS5GSM(testCase.raw)
			if result.Status != StatusDuplicateIE {
				t.Fatalf("status = %s, want DUPLICATE_IE: %+v", result.Status, result)
			}
			if !hasDiagnostic(result.Diagnostics, DiagNASDuplicateIE) {
				t.Fatalf("diagnostics = %+v", result.Diagnostics)
			}
		})
	}
}

func TestDecodeN2RootUnknown(t *testing.T) {
	result := DecodeN2Transfer("PDUSessionResourceBogusTransfer", []byte{0x00})
	if result.Status != StatusUnsupportedMessage {
		t.Fatalf("status = %s, want UNSUPPORTED_MESSAGE", result.Status)
	}
	if !hasDiagnostic(result.Diagnostics, DiagN2RootUnknown) {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestDecodeN2EmptyInput(t *testing.T) {
	if _, err := DecodeN2TransferFacade(N2RootReleaseResponse, nil); err == nil {
		t.Fatal("expected a caller error for empty input")
	}
}
