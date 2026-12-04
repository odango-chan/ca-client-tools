package codec

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/free5gc/nas/ie"
	"github.com/free5gc/nas/message"
)

// --- R1: the Producer must reject a declared field whose value is null ----

func TestNASInvariantRejectsNullProjectionValue(t *testing.T) {
	object := nasOutputFor(t, NASMessageCodeEstablishmentAccept)

	// Control: the untouched output must pass.
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}

	projection := object["projection"].(map[string]any)
	if _, present := projection["sessionAmbr"]; !present {
		t.Fatalf("control projection has no sessionAmbr: %#v", projection)
	}
	// Keep the key and the DECODED declaration, null the value only.
	projection["sessionAmbr"] = nil

	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("sessionAmbr with a null value was accepted")
	}
}

func TestN2InvariantRejectsNullProjectionValue(t *testing.T) {
	vector := n2Evidence[N2RootSetupRequest].Vectors[1]
	result := DecodeN2Transfer(N2RootSetupRequest, mustHex(t, vector))
	encoded, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(result))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	object, err := familyObject(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// Control: the untouched output must pass.
	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}

	projection := object["projection"].(map[string]any)
	if _, present := projection["sessionAmbr"]; !present {
		t.Fatalf("control projection has no sessionAmbr: %#v", projection)
	}
	projection["sessionAmbr"] = nil

	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("sessionAmbr with a null value was accepted")
	}
}

// --- R1: a Requested QoS entry must not carry an authorized fiveQi -------

func TestNASInvariantRejectsFiveQiOnRequestedQoS(t *testing.T) {
	object := nasOutputFor(t, NASMessageCodeModificationRequest)

	// Control: the untouched 0xC9 output must pass.
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}

	projection := object["projection"].(map[string]any)
	flows, ok := projection["requestedQosFlows"].([]any)
	if !ok || len(flows) == 0 {
		t.Fatalf("control projection has no requestedQosFlows: %#v", projection)
	}
	flow, ok := flows[0].(map[string]any)
	if !ok {
		t.Fatalf("requestedQosFlows[0] = %#v", flows[0])
	}
	if _, present := flow["fiveQi"]; present {
		t.Fatalf("control flow already carries fiveQi: %#v", flow)
	}
	// Inject only the authorized fiveQi on one Requested entry.
	flow["fiveQi"] = json.Number("9")

	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("requestedQosFlows carrying an authorized fiveQi was accepted")
	}
}

func TestNASInvariantKeepsAuthorizedFiveQi(t *testing.T) {
	// Control: an Authorized QoS projection legitimately carries fiveQi and must
	// keep passing, so the new rule cannot be satisfied by removing it.
	object := nasOutputFor(t, NASMessageCodeModificationCommand)
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("authorized output rejected: %v", err)
	}
	projection := object["projection"].(map[string]any)
	flows, ok := projection["authorizedQosFlows"].([]any)
	if !ok || len(flows) == 0 {
		t.Fatalf("authorizedQosFlows = %#v", projection["authorizedQosFlows"])
	}
	flow := flows[0].(map[string]any)
	if _, present := flow["fiveQi"]; !present {
		t.Fatalf("authorized flow lost its fiveQi: %#v", flow)
	}
}

// The existing 0xC9 raw-5QI handling must survive: a Requested QoS that actually
// carries a 5QI parameter stays decodable, preserves the raw value under
// fiveQiWithoutAuthorization, and is reported NOT_QUALIFIED.
func TestRequestedQoSRawFiveQIIsPreservedAndUnqualified(t *testing.T) {
	original := &message.PDUSessModReq{
		PDUSessId: 1,
		PTI:       1,
		ReqQosFlowDescs: &ie.QosFlowDescs{Descs: []ie.QosFlowDesc{
			// A Requested flow that carries the 5QI parameter, which a requested
			// QoS has no authority to define.
			{QFI: 1, OpCode: ie.QFD_Mod, EBit: ie.QfdEbit_HasParamList, FiveQI: 9},
		}},
	}
	raw, err := original.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	result := DecodeNAS5GSM(raw)
	if result.MessageTypeCode != NASMessageCodeModificationRequest {
		t.Fatalf("messageTypeCode = %#x (%x)", result.MessageTypeCode, raw)
	}
	flows, ok := result.Projection["requestedQosFlows"].([]map[string]any)
	if !ok || len(flows) == 0 {
		t.Fatalf("requestedQosFlows = %#v (%x)", result.Projection, raw)
	}
	if _, present := flows[0]["fiveQi"]; present {
		t.Fatalf("requested flow published an authorized fiveQi: %#v", flows[0])
	}
	preserved, present := flows[0]["fiveQiWithoutAuthorization"]
	if !present {
		t.Fatalf("raw 5QI was not preserved: %#v", flows[0])
	}
	if got := fmt.Sprint(preserved); got != "9" {
		t.Fatalf("fiveQiWithoutAuthorization = %s, want 9", got)
	}
	if result.Qualification.Qualified || result.Status == StatusSuccess {
		t.Fatalf("requested QoS with a 5QI must not be qualified: %+v", result)
	}
}

// --- R3: a mis-bound evidence vector must not qualify --------------------

func TestNASEvidenceVectorMessageTypeMustMatchRecord(t *testing.T) {
	code := NASMessageCodeReleaseComplete // 0xD4
	headerOnly := nasEvidence[code].Vectors[0]

	// Control 1: the correctly bound header-only 0xD4 record qualifies a
	// header-only 0xD4 input.
	correct := DecodeNAS5GSM(mustHex(t, headerOnly))
	if correct.Status != StatusSuccess || !correct.Qualification.Qualified {
		t.Fatalf("correctly bound header-only 0xD4 must qualify: %+v", correct)
	}

	// Control 2: the same message type carrying an unevidenced Cause5GSM stays
	// decodable but unqualified.
	withCause := DecodeNAS5GSM([]byte{0x2e, 0x05, 0x01, 0xd4, 0x59, 0x01})
	if !withCause.Qualification.ReencodeVerified {
		t.Fatalf("expected a byte-identical round trip: %+v", withCause.Qualification)
	}
	if withCause.Status == StatusSuccess || withCause.Qualification.Qualified {
		t.Fatalf("0xD4 with an unevidenced IE must not qualify: %+v", withCause)
	}

	// Mis-binding: attach the 0xD1 header-only vector to the 0xD4 record. It is a
	// valid vector of the wrong message type, so it must not count as evidence.
	original := nasEvidence[code]
	defer func() {
		nasEvidence[code] = original
		nasScopeMu.Lock()
		delete(nasScopeCache, code)
		nasScopeMu.Unlock()
	}()
	nasEvidence[code] = CAEvidence{
		ID:             "TEST-MISBOUND-D1-VECTOR",
		Source:         "test fixture",
		SourceRevision: "test fixture",
		Vectors:        []string{nasEvidence[NASMessageCodeReleaseRequest].Vectors[0]},
		Qualified:      true,
	}
	nasScopeMu.Lock()
	delete(nasScopeCache, code)
	nasScopeMu.Unlock()

	misbound := DecodeNAS5GSM(mustHex(t, headerOnly))
	if !misbound.Qualification.StructuralParse || !misbound.Qualification.ReencodeVerified {
		t.Fatalf("real 0xD4 input must still decode and round-trip: %+v", misbound.Qualification)
	}
	if misbound.Status == StatusSuccess || misbound.Qualification.Qualified {
		t.Fatalf("a mis-bound evidence vector must not qualify: %+v", misbound)
	}
	if !hasDiagnostic(misbound.Diagnostics, DiagNASMessageOutOfSet) {
		t.Fatalf("missing %s: %+v", DiagNASMessageOutOfSet, misbound.Diagnostics)
	}
}
