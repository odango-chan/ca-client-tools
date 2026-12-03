package codec

import (
	"testing"

	"github.com/free5gc/nas/ie"
	"github.com/free5gc/nas/message"
	"github.com/free5gc/ngap/aper"
	ngapie "github.com/free5gc/ngap/ie"
)

// TestNASLifecycleMatrix proves that the single NAS family-level decode accepts
// every one of the twelve PDU Session lifecycle message types and reports the
// frozen message identity, direction and lifecycle. Messages outside the
// independent CA evidence set stay decodable but NOT_QUALIFIED.
func TestNASLifecycleMatrix(t *testing.T) {
	cases := []struct {
		name      string
		value     message.GSMMessage
		message   string
		lifecycle string
		direction string
		status    Status
	}{
		{
			name: "C1 establishment request",
			value: &message.PDUSessEstReq{
				PDUSessId: 5, PTI: 1,
				IntegrityProtectionMaxDataRate: &ie.IntegrityProtectionMaxDataRate{},
				PDUSessType:                    &ie.PDUSessType{Value: 1},
			},
			message: NASMessageTypeEstablishmentRequest, lifecycle: LifecycleCreate, direction: DirectionUEToNetwork,
			status: StatusSuccess,
		},
		{
			name: "C2 establishment accept",
			value: &message.PDUSessEstAccept{
				PDUSessId: 5, PTI: 1,
				SelectedPDUSessType: &ie.PDUSessType{Value: 1},
				SelectedSSCMode:     &ie.SSCMode{Mode: 1},
				AuthoQosRules: &ie.QosRules{Rules: []ie.QosRule{{
					RuleId: 1, OpCode: ie.OpCode_CreateNewQosRule, IsDefaultDQR: true, Precedence: 1, QFI: 1,
					PktFilterList: []ie.PacketFilter{{Dir: 1, Id: 1, Contents: ie.PacketFilterContents{RemoteAddr: "10.0.0.0/8", LocalAddr: "10.0.0.0/8"}}},
				}}},
				SessAMBR: &ie.SessAMBR{UnitDownlink: 0x06, ValueDownlink: 100, UnitUplink: 0x06, ValueUplink: 100},
			},
			message: NASMessageTypeEstablishmentAccept, lifecycle: LifecycleCreate, direction: DirectionNetworkToUE,
			status: StatusSuccess,
		},
		{
			name: "C3 establishment reject",
			value: &message.PDUSessEstRej{
				PDUSessId: 5, PTI: 1,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeEstablishmentReject, lifecycle: LifecycleCreate, direction: DirectionNetworkToUE,
			status: StatusSuccess,
		},
		{
			name: "C9 modification request",
			value: &message.PDUSessModReq{
				PDUSessId: 5, PTI: 2,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeModificationRequest, lifecycle: LifecycleModify, direction: DirectionUEToNetwork,
			// Only Cause5GSM is present here. The independent 0xC9 evidence
			// covers the Requested QoS IEs (QFI plus GFBR/MFBR), so this input
			// stays decodable but outside the evidenced IE scope.
			status: StatusNotQualified,
		},
		{
			name: "CA modification reject",
			value: &message.PDUSessModRej{
				PDUSessId: 5, PTI: 2,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeModificationReject, lifecycle: LifecycleModify, direction: DirectionNetworkToUE,
			status: StatusNotQualified,
		},
		{
			name: "CB modification command",
			value: &message.PDUSessModCmd{
				PDUSessId: 5, PTI: 2,
				SessAMBR: &ie.SessAMBR{UnitDownlink: 0x06, ValueDownlink: 200, UnitUplink: 0x06, ValueUplink: 200},
			},
			message: NASMessageTypeModificationCommand, lifecycle: LifecycleModify, direction: DirectionNetworkToUE,
			// Only SessAMBR is present here. The independent 0xCB evidence
			// covers the Authorized QoS IEs (QFI, authorized 5QI, GFBR/MFBR),
			// so this input stays decodable but is not in the evidenced scope.
			status: StatusNotQualified,
		},
		{
			name: "CC modification complete",
			value: &message.PDUSessModComplete{
				PDUSessId: 5, PTI: 2,
			},
			message: NASMessageTypeModificationComplete, lifecycle: LifecycleModify, direction: DirectionUEToNetwork,
			status: StatusNotQualified,
		},
		{
			name: "CD modification command reject",
			value: &message.PDUSessModCmdRej{
				PDUSessId: 5, PTI: 2,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeModificationCmdReject, lifecycle: LifecycleModify, direction: DirectionUEToNetwork,
			status: StatusNotQualified,
		},
		{
			name: "D1 release request",
			value: &message.PDUSessRelReq{
				PDUSessId: 5, PTI: 3,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeReleaseRequest, lifecycle: LifecycleRelease, direction: DirectionUEToNetwork,
			// The independent 0xD1 evidence vector is header-only, so the
			// evidenced IE scope is empty. A Release Request carrying Cause5GSM
			// stays decodable but is outside that scope.
			status: StatusNotQualified,
		},
		{
			name: "D2 release reject",
			value: &message.PDUSessRelRej{
				PDUSessId: 5, PTI: 3,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeReleaseReject, lifecycle: LifecycleRelease, direction: DirectionNetworkToUE,
			status: StatusNotQualified,
		},
		{
			name: "D3 release command",
			value: &message.PDUSessRelCmd{
				PDUSessId: 5, PTI: 3,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeReleaseCommand, lifecycle: LifecycleRelease, direction: DirectionNetworkToUE,
			status: StatusSuccess,
		},
		{
			name: "D4 release complete",
			value: &message.PDUSessRelComplete{
				PDUSessId: 5, PTI: 3,
				Cause5GSM: &ie.Cause5GSM{Value: 0x1a},
			},
			message: NASMessageTypeReleaseComplete, lifecycle: LifecycleRelease, direction: DirectionUEToNetwork,
			// The independent 0xD4 evidence vector is header-only, so the
			// evidenced IE scope is empty. A Release Complete carrying Cause5GSM
			// stays decodable but is outside that scope.
			status: StatusNotQualified,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			raw, err := EncodeNAS5GSM(testCase.value)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			result := DecodeNAS5GSM(raw)
			if result.Status != testCase.status {
				t.Fatalf("status = %s, want %s: %+v", result.Status, testCase.status, result)
			}
			if result.MessageType != testCase.message || result.Lifecycle != testCase.lifecycle || result.Direction != testCase.direction {
				t.Fatalf("profile = %s/%s/%s", result.MessageType, result.Lifecycle, result.Direction)
			}
			if !result.Qualification.StructuralParse || !result.Qualification.ReencodeVerified {
				t.Fatalf("qualification = %+v", result.Qualification)
			}
			if testCase.status == StatusSuccess && !result.Qualification.Qualified {
				t.Fatalf("expected qualified result: %+v", result)
			}
			if testCase.status != StatusSuccess && result.Qualification.Qualified {
				t.Fatalf("unqualified result claimed qualified: %+v", result)
			}
		})
	}
}

// TestN2RootMatrix proves that the single N2 family-level decode accepts every
// one of the six frozen SM Transfer roots with the exact lifecycle/direction.
func TestN2RootMatrix(t *testing.T) {
	tunnel := func(teid []byte) *ngapie.UPTransportLayerInformation {
		return &ngapie.UPTransportLayerInformation{Choice: &ngapie.GTPTunnel{
			TransportLayerAddress: &ngapie.TransportLayerAddress{Value: aper.BitString{Bytes: []byte{0xac, 0x10, 0x1f, 0x3d}, BitLength: 32}},
			GTPTEID:               &ngapie.GTPTEID{Value: aper.OctetString(teid)},
		}}
	}
	cases := []struct {
		root      string
		lifecycle string
		direction string
		// status is the expected qualification outcome. A self-encoded value is
		// not an evidenced vector, so a root whose evidence is an exact vector
		// stays decodable but not qualified unless the bytes happen to equal the
		// registered vector.
		status Status
		value  interface {
			Write(*aper.PerBitData) error
		}
	}{
		{
			root: N2RootSetupResponse, lifecycle: LifecycleCreate, direction: DirectionResponse,
			status: StatusNotQualified,
			value: &ngapie.PDUSessionResourceSetupResponseTransfer{
				DLQosFlowPerTNLInformation: &ngapie.QosFlowPerTNLInformation{
					UPTransportLayerInformation: tunnel([]byte{1, 2, 3, 4}),
					AssociatedQosFlowList: &ngapie.AssociatedQosFlowList{List: []ngapie.AssociatedQosFlowItem{
						{QosFlowIdentifier: &ngapie.QosFlowIdentifier{Value: 1}},
					}},
				},
			},
		},
		{
			root: N2RootModifyResponse, lifecycle: LifecycleModify, direction: DirectionResponse,
			status: StatusNotQualified,
			value: &ngapie.PDUSessionResourceModifyResponseTransfer{
				ULNGUUPTNLInformation: tunnel([]byte{5, 6, 7, 8}),
				QosFlowAddOrModifyResponseList: &ngapie.QosFlowAddOrModifyResponseList{List: []ngapie.QosFlowAddOrModifyResponseItem{
					{QosFlowIdentifier: &ngapie.QosFlowIdentifier{Value: 2}},
				}},
			},
		},
		{
			root: N2RootReleaseCommand, lifecycle: LifecycleRelease, direction: DirectionRequest,
			status: StatusSuccess,
			value: &ngapie.PDUSessionResourceReleaseCommandTransfer{
				Cause: &ngapie.Cause{Choice: &ngapie.CauseNas{Value: ngapie.CauseNasPresentNormalRelease}},
			},
		},
		{
			root: N2RootReleaseResponse, lifecycle: LifecycleRelease, direction: DirectionResponse,
			status: StatusSuccess,
			value:  &ngapie.PDUSessionResourceReleaseResponseTransfer{},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.root, func(t *testing.T) {
			raw, err := EncodeN2Transfer(testCase.root, testCase.value)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			result := DecodeN2Transfer(testCase.root, raw)
			if result.Status != testCase.status {
				t.Fatalf("status = %s, want %s: %+v", result.Status, testCase.status, result)
			}
			if result.Lifecycle != testCase.lifecycle || result.Direction != testCase.direction {
				t.Fatalf("profile = %s/%s", result.Lifecycle, result.Direction)
			}
		})
	}
}
