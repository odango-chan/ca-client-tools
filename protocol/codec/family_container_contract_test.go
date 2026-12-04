package codec

import (
	"encoding/hex"
	"testing"

	"github.com/free5gc/ngap/aper"
	ngapie "github.com/free5gc/ngap/ie"
)

// --- P1-1: container roots are qualified per root, not per present IE ----

// setupTransport builds one GTP tunnel: the only UP transport branch the typed
// projection represents.
func setupTransport(teid []byte, address []byte) *ngapie.UPTransportLayerInformation {
	return &ngapie.UPTransportLayerInformation{Choice: &ngapie.GTPTunnel{
		GTPTEID:               &ngapie.GTPTEID{Value: aper.OctetString(teid)},
		TransportLayerAddress: &ngapie.TransportLayerAddress{Value: aper.BitString{Bytes: address, BitLength: uint64(len(address) * 8)}},
	}}
}

// qosFlowParameters wraps one QoS characteristic into the level parameters the
// transfer sequence requires, including the mandatory allocation-and-retention
// priority that is outside the typed projection.
func qosFlowParameters(characteristic ngapie.QosCharacteristicsAlt) *ngapie.QosFlowLevelQosParameters {
	return &ngapie.QosFlowLevelQosParameters{
		QosCharacteristics: &ngapie.QosCharacteristics{Choice: characteristic},
		AllocationAndRetentionPriority: &ngapie.AllocationAndRetentionPriority{
			PriorityLevelARP:        &ngapie.PriorityLevelARP{Value: 1},
			PreEmptionCapability:    &ngapie.PreEmptionCapability{Value: 0},
			PreEmptionVulnerability: &ngapie.PreEmptionVulnerability{Value: 0},
		},
	}
}

// nonDynamicQosFlow builds one QoS flow carrying a non-dynamic 5QI, the branch
// the typed projection represents.
func nonDynamicQosFlow(qfi, fiveQi int64) *ngapie.QosFlowLevelQosParameters {
	return qosFlowParameters(&ngapie.NonDynamic5QIDescriptor{FiveQI: &ngapie.FiveQI{Value: fiveQi}})
}

// dynamicQosFlow builds one QoS flow whose 5QI is described dynamically. The
// pinned decoder handles it, but the typed projection only represents the
// non-dynamic descriptor, so the flow cannot be qualified.
func dynamicQosFlow(qfi int64) *ngapie.QosFlowLevelQosParameters {
	scalar, exponent := int64(9), int64(3)
	return qosFlowParameters(&ngapie.Dynamic5QIDescriptor{
		PriorityLevelQos:  &ngapie.PriorityLevelQos{Value: 10},
		PacketDelayBudget: &ngapie.PacketDelayBudget{Value: 100},
		PacketErrorRate:   &ngapie.PacketErrorRate{PERScalar: &scalar, PERExponent: &exponent},
	})
}

func encodeSetupRequest(t *testing.T, ies []ngapie.PDUSessionResourceSetupRequestTransferIEs) []byte {
	t.Helper()
	raw, err := EncodeN2Transfer(N2RootSetupRequest, &ngapie.PDUSessionResourceSetupRequestTransfer{
		ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceSetupRequestTransferIEs{List: ies},
	})
	if err != nil {
		t.Fatalf("encode SetupRequest: %v", err)
	}
	return raw
}

func setupQosList(parameters ...*ngapie.QosFlowLevelQosParameters) *ngapie.QosFlowSetupRequestList {
	list := &ngapie.QosFlowSetupRequestList{}
	for index, parameter := range parameters {
		list.List = append(list.List, ngapie.QosFlowSetupRequestItem{
			QosFlowIdentifier:         &ngapie.QosFlowIdentifier{Value: int64(index + 1)},
			QosFlowLevelQosParameters: parameter,
		})
	}
	return list
}

// TestN2SetupRequestMandatoryIEs proves that a Setup Request which projects
// every IE it carries and re-encodes byte for byte is still refused
// qualification when it omits a Protocol IE the transfer itself requires.
func TestN2SetupRequestMandatoryIEs(t *testing.T) {
	complete := []ngapie.PDUSessionResourceSetupRequestTransferIEs{
		{PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
			PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: 1000},
			PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 1000},
		}},
		{ULNGUUPTNLInformation: setupTransport([]byte{1, 2, 3, 4}, []byte{0x0a, 0x00, 0x00, 0x01})},
		{PDUSessionType: &ngapie.PDUSessionType{Value: 1}},
		{QosFlowSetupRequestList: setupQosList(nonDynamicQosFlow(1, 9))},
	}

	t.Run("complete", func(t *testing.T) {
		result := DecodeN2Transfer(N2RootSetupRequest, encodeSetupRequest(t, complete))
		if result.Status != StatusSuccess || !result.Qualification.Qualified {
			t.Fatalf("complete SetupRequest must qualify: %s %+v", result.Status, result.Diagnostics)
		}
		if !result.Qualification.ReencodeVerified || !result.Qualification.ProjectionValid {
			t.Fatalf("qualification = %+v", result.Qualification)
		}
	})

	without := func(omit func([]ngapie.PDUSessionResourceSetupRequestTransferIEs) []ngapie.PDUSessionResourceSetupRequestTransferIEs) []ngapie.PDUSessionResourceSetupRequestTransferIEs {
		return omit(append([]ngapie.PDUSessionResourceSetupRequestTransferIEs(nil), complete...))
	}
	cases := []struct {
		name string
		ies  []ngapie.PDUSessionResourceSetupRequestTransferIEs
	}{
		{"missing uplink transport", without(func(ies []ngapie.PDUSessionResourceSetupRequestTransferIEs) []ngapie.PDUSessionResourceSetupRequestTransferIEs {
			return append(ies[:1], ies[2:]...)
		})},
		{"missing qos flow list", without(func(ies []ngapie.PDUSessionResourceSetupRequestTransferIEs) []ngapie.PDUSessionResourceSetupRequestTransferIEs {
			return ies[:3]
		})},
		{"missing pdu session type", without(func(ies []ngapie.PDUSessionResourceSetupRequestTransferIEs) []ngapie.PDUSessionResourceSetupRequestTransferIEs {
			return append(ies[:2], ies[3:]...)
		})},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeN2Transfer(N2RootSetupRequest, encodeSetupRequest(t, testCase.ies))
			if result.Status != StatusNotQualified || result.Qualification.Qualified {
				t.Fatalf("incomplete SetupRequest qualified: %s %+v", result.Status, result.Qualification)
			}
			// The refusal is about completeness, not about the bytes: the input
			// still parses structurally and still round-trips byte for byte.
			if !result.Qualification.StructuralParse || !result.Qualification.ReencodeVerified {
				t.Fatalf("expected a verified structural round trip: %+v", result.Qualification)
			}
			if !result.Qualification.ProjectionValid {
				t.Fatalf("every present IE was projected, so projectionValid must hold: %+v", result.Qualification)
			}
			if !hasDiagnostic(result.Diagnostics, DiagN2RequiredIEMissing) {
				t.Fatalf("expected %s, got %+v", DiagN2RequiredIEMissing, result.Diagnostics)
			}
		})
	}
}

// TestN2SetupRequestRequiresSupportedQosBranch proves the second half of the
// contract: every mandatory IE is present, every IE is projected, the bytes
// round-trip, and the decode is still refused because the QoS flow uses a
// characteristic branch the typed projection cannot represent.
func TestN2SetupRequestRequiresSupportedQosBranch(t *testing.T) {
	raw := encodeSetupRequest(t, []ngapie.PDUSessionResourceSetupRequestTransferIEs{
		{ULNGUUPTNLInformation: setupTransport([]byte{9, 9, 9, 9}, []byte{0x0a, 0x00, 0x00, 0x02})},
		{PDUSessionType: &ngapie.PDUSessionType{Value: 1}},
		{QosFlowSetupRequestList: setupQosList(dynamicQosFlow(1))},
	})
	result := DecodeN2Transfer(N2RootSetupRequest, raw)
	if result.Status != StatusNotQualified || result.Qualification.Qualified {
		t.Fatalf("dynamic 5QI flow was qualified: %s %+v", result.Status, result.Qualification)
	}
	if !result.Qualification.ReencodeVerified || !result.Qualification.ProjectionValid {
		t.Fatalf("expected a verified round trip with projected IEs: %+v", result.Qualification)
	}
	// The flow is still projected; what is missing is the 5QI the projection
	// cannot represent, so the refusal is an incomplete projection.
	flows, ok := result.Projection["qosFlows"].([]map[string]any)
	if !ok || len(flows) != 1 {
		t.Fatalf("qosFlows = %#v", result.Projection["qosFlows"])
	}
	if _, present := flows[0]["fiveQi"]; present {
		t.Fatalf("dynamic 5QI must not be published as an authorized fiveQi: %#v", flows[0])
	}
	if !hasDiagnostic(result.Diagnostics, DiagN2ProjectionIncomplete) {
		t.Fatalf("expected %s, got %+v", DiagN2ProjectionIncomplete, result.Diagnostics)
	}
}

// TestN2ModifyRequestMandatoryIEAndProjection covers the second container root.
func TestN2ModifyRequestMandatoryIEAndProjection(t *testing.T) {
	encode := func(t *testing.T, list *ngapie.QosFlowAddOrModifyRequestList) []byte {
		t.Helper()
		raw, err := EncodeN2Transfer(N2RootModifyRequest, &ngapie.PDUSessionResourceModifyRequestTransfer{
			ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceModifyRequestTransferIEs{
				List: []ngapie.PDUSessionResourceModifyRequestTransferIEs{{QosFlowAddOrModifyRequestList: list}},
			},
		})
		if err != nil {
			t.Fatalf("encode ModifyRequest: %v", err)
		}
		return raw
	}

	t.Run("qos list qualifies", func(t *testing.T) {
		list := &ngapie.QosFlowAddOrModifyRequestList{List: []ngapie.QosFlowAddOrModifyRequestItem{{
			QosFlowIdentifier:         &ngapie.QosFlowIdentifier{Value: 3},
			QosFlowLevelQosParameters: nonDynamicQosFlow(3, 9),
		}}}
		result := DecodeN2Transfer(N2RootModifyRequest, encode(t, list))
		if result.Status != StatusSuccess || !result.Qualification.Qualified {
			t.Fatalf("complete ModifyRequest must qualify: %s %+v", result.Status, result.Diagnostics)
		}
	})

	t.Run("unsupported qos branch", func(t *testing.T) {
		list := &ngapie.QosFlowAddOrModifyRequestList{List: []ngapie.QosFlowAddOrModifyRequestItem{{
			QosFlowIdentifier:         &ngapie.QosFlowIdentifier{Value: 4},
			QosFlowLevelQosParameters: dynamicQosFlow(4),
		}}}
		result := DecodeN2Transfer(N2RootModifyRequest, encode(t, list))
		if result.Status != StatusNotQualified || result.Qualification.Qualified {
			t.Fatalf("dynamic 5QI ModifyRequest qualified: %s %+v", result.Status, result.Qualification)
		}
		if !hasDiagnostic(result.Diagnostics, DiagN2ProjectionIncomplete) {
			t.Fatalf("expected %s, got %+v", DiagN2ProjectionIncomplete, result.Diagnostics)
		}
	})

	t.Run("missing qos list", func(t *testing.T) {
		raw, err := EncodeN2Transfer(N2RootModifyRequest, &ngapie.PDUSessionResourceModifyRequestTransfer{
			ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceModifyRequestTransferIEs{
				List: []ngapie.PDUSessionResourceModifyRequestTransferIEs{{
					PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
						PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: 7},
						PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 7},
					},
				}},
			},
		})
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		result := DecodeN2Transfer(N2RootModifyRequest, raw)
		if result.Status != StatusNotQualified || result.Qualification.Qualified {
			t.Fatalf("AMBR-only ModifyRequest qualified: %s %+v", result.Status, result.Qualification)
		}
		if !hasDiagnostic(result.Diagnostics, DiagN2NotQualified) {
			t.Fatalf("an IE outside the evidenced scope is reported out of scope: %+v", result.Diagnostics)
		}
	})
}

// TestN2ContainerContractsMatchEvidenceScope keeps the contract table and the
// evidence registry from drifting apart: every container root with an evidence
// record must have a contract, and every mandatory IE must be inside the
// evidenced IE scope (a mandatory IE outside the scope could never be proven).
func TestN2ContainerContractsMatchEvidenceScope(t *testing.T) {
	containers := 0
	for root, evidence := range n2Evidence {
		if !n2EvidenceIsContainer(evidence) {
			if _, declared := n2ContainerContracts[root]; declared {
				t.Fatalf("non-container root %s must not have a container contract", root)
			}
			continue
		}
		containers++
		contract, declared := n2ContainerContracts[root]
		if !declared {
			t.Fatalf("container root %s has no qualification contract", root)
		}
		if len(contract.RequiredIEIDs) == 0 || len(contract.Minimal) == 0 {
			t.Fatalf("container root %s contract is empty: %+v", root, contract)
		}
		allowed := map[int64]bool{}
		for _, id := range evidence.ScopeIEIDs {
			allowed[id] = true
		}
		for _, id := range contract.RequiredIEIDs {
			if !allowed[id] {
				t.Fatalf("root %s requires IE %d outside the evidenced scope %v", root, id, evidence.ScopeIEIDs)
			}
		}
	}
	if containers != 2 {
		t.Fatalf("expected exactly the two container roots, got %d", containers)
	}
}

// TestN2NonContainerRootsKeepExactVectorMatch proves the fix did not widen the
// non-container roots: they are still qualified only by an exact evidenced
// vector, never by IE shape or by a byte-identical re-encode.
func TestN2NonContainerRootsKeepExactVectorMatch(t *testing.T) {
	exact := n2Evidence[N2RootReleaseCommand].Vectors[0]
	result := DecodeN2Transfer(N2RootReleaseCommand, mustHex(t, exact))
	if result.Status != StatusSuccess || !result.Qualification.Qualified {
		t.Fatalf("the evidenced ReleaseCommand vector must qualify: %s %+v", result.Status, result.Diagnostics)
	}

	other, err := EncodeN2Transfer(N2RootReleaseCommand, &ngapie.PDUSessionResourceReleaseCommandTransfer{
		Cause: &ngapie.Cause{Choice: &ngapie.CauseNas{Value: ngapie.CauseNasPresentAuthenticationFailure}},
	})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if hex.EncodeToString(other) == exact {
		t.Fatal("the control encoding accidentally equals the evidenced vector")
	}
	different := DecodeN2Transfer(N2RootReleaseCommand, other)
	if different.Status == StatusSuccess || different.Qualification.Qualified {
		t.Fatalf("a non-evidenced ReleaseCommand was qualified: %s %+v", different.Status, different.Qualification)
	}
	if !different.Qualification.ReencodeVerified {
		t.Fatalf("the control input must still round-trip: %+v", different.Qualification)
	}
	if !hasDiagnostic(different.Diagnostics, DiagN2NotQualified) {
		t.Fatalf("expected %s, got %+v", DiagN2NotQualified, different.Diagnostics)
	}
}
