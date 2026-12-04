package codec

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"

	ngapie "github.com/free5gc/ngap/ie"
)

// encodeModifyRequestAMBR builds one ModifyRequest carrying only an asymmetric
// session AMBR. It is used to prove the projection keeps the two directions
// apart and that a non-evidenced input stays decodable but unqualified.
func encodeModifyRequestAMBR(t *testing.T, downlink, uplink int64) []byte {
	t.Helper()
	request := &ngapie.PDUSessionResourceModifyRequestTransfer{
		ProtocolIEs: &ngapie.ProtocolIEContainerPDUSessionResourceModifyRequestTransferIEs{
			List: []ngapie.PDUSessionResourceModifyRequestTransferIEs{
				{PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
					PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: downlink},
					PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: uplink},
				}},
			},
		},
	}
	raw, err := EncodeN2Transfer(N2RootModifyRequest, request)
	if err != nil {
		t.Fatalf("encode ModifyRequest: %v", err)
	}
	return raw
}

// --- R3-05 / R3-01: the evidence registry itself -------------------------

func TestEvidenceRegistryIntegrity(t *testing.T) {
	seenIDs := map[string]bool{}
	for code, profile := range nasMessageProfiles {
		if profile.Code != code {
			t.Fatalf("profile %d carries code %d", code, profile.Code)
		}
		evidence, ok := NASEvidenceFor(code)
		if !ok {
			continue
		}
		if evidence.ID == "" || evidence.Source == "" || evidence.SourceRevision == "" {
			t.Fatalf("NAS %#x evidence is missing id/source/sourceRevision: %+v", code, evidence)
		}
		if shown, duplicate := seenIDs[evidence.ID]; duplicate || shown {
			t.Fatalf("duplicate evidence id %q", evidence.ID)
		}
		seenIDs[evidence.ID] = true
		if len(evidence.Vectors) == 0 {
			t.Fatalf("NAS %#x evidence has no vectors", code)
		}
		for _, vector := range evidence.Vectors {
			if _, err := hex.DecodeString(vector); err != nil || vector == "" {
				t.Fatalf("NAS %#x vector %q is not lowercase hex: %v", code, vector, err)
			}
		}
	}

	// Exactly the eight evidenced message types are qualified; the four
	// reject/complete types carry no record at all.
	unqualified := []int{NASMessageCodeModificationReject, NASMessageCodeModificationComplete,
		NASMessageCodeModificationCmdReject, NASMessageCodeReleaseReject}
	for _, code := range unqualified {
		if _, ok := NASEvidenceFor(code); ok {
			t.Fatalf("NAS %#x must have no evidence record", code)
		}
		if NASQualifiedMessageType(code) {
			t.Fatalf("NAS %#x must not be qualified", code)
		}
	}
	qualified := []int{NASMessageCodeEstablishmentRequest, NASMessageCodeEstablishmentAccept,
		NASMessageCodeEstablishmentReject, NASMessageCodeModificationRequest,
		NASMessageCodeModificationCommand, NASMessageCodeReleaseRequest,
		NASMessageCodeReleaseCommand, NASMessageCodeReleaseComplete}
	for _, code := range qualified {
		if !NASQualifiedMessageType(code) {
			t.Fatalf("NAS %#x must be qualified", code)
		}
	}

	// Exactly the six frozen SR-026 roots, and no seventh root.
	for _, root := range SupportedN2Roots() {
		evidence, ok := N2EvidenceFor(root)
		if !ok {
			t.Fatalf("root %s has no evidence record", root)
		}
		if !evidence.Qualified || len(evidence.Vectors) == 0 {
			t.Fatalf("root %s evidence is not usable: %+v", root, evidence)
		}
		for _, vector := range evidence.Vectors {
			if _, err := hex.DecodeString(vector); err != nil {
				t.Fatalf("root %s vector %q is not hex: %v", root, vector, err)
			}
		}
	}
	if len(n2Evidence) != len(SupportedN2Roots()) {
		t.Fatalf("N2 evidence has %d roots, want exactly %d", len(n2Evidence), len(SupportedN2Roots()))
	}
	if _, ok := N2EvidenceFor("PDUSessionResourceSetupUnsuccessfulTransfer"); ok {
		t.Fatal("the Setup Unsuccessful root must not enter the SR-026 six-root family")
	}
}

// TestEvidenceVectorsQualify proves every registered vector reaches a qualified
// decode. This is the runtime gate and the registry agreeing on real bytes.
func TestEvidenceVectorsQualify(t *testing.T) {
	for code := range nasEvidence {
		evidence := nasEvidence[code]
		for _, vector := range evidence.Vectors {
			raw, _ := hex.DecodeString(vector)
			result := DecodeNAS5GSM(raw)
			if result.Status != StatusSuccess || !result.Qualification.Qualified {
				t.Fatalf("NAS %#x vector %s: status=%s qualified=%v diags=%v",
					code, evidence.ID, result.Status, result.Qualification.Qualified, result.Diagnostics)
			}
			if !result.Qualification.ReencodeVerified || !result.Qualification.ProjectionValid {
				t.Fatalf("NAS %#x vector %s: qualification = %+v", code, evidence.ID, result.Qualification)
			}
			if len(result.IEs) > 0 && len(result.Projection) == 0 {
				t.Fatalf("NAS %#x vector %s: SUCCESS without projection", code, evidence.ID)
			}
		}
	}
	for root := range n2Evidence {
		evidence := n2Evidence[root]
		for _, vector := range evidence.Vectors {
			raw, _ := hex.DecodeString(vector)
			result := DecodeN2Transfer(root, raw)
			if result.Status != StatusSuccess || !result.Qualification.Qualified {
				t.Fatalf("N2 %s vector %s: status=%s qualified=%v diags=%v",
					root, evidence.ID, result.Status, result.Qualification.Qualified, result.Diagnostics)
			}
			if !result.Qualification.ReencodeVerified {
				t.Fatalf("N2 %s vector %s is not byte-identical on re-encode", root, evidence.ID)
			}
		}
	}
}

// --- R1-01: Requested QoS and Authorized QoS are distinct ---------------

func qosFlowsOf(t *testing.T, projection map[string]any, key string) []map[string]any {
	t.Helper()
	flows, ok := projection[key].([]map[string]any)
	if !ok {
		t.Fatalf("projection[%q] = %#v", key, projection[key])
	}
	return flows
}

func TestNASRequestedAndAuthorizedQoSAreDistinct(t *testing.T) {
	requested := DecodeNAS5GSM(mustHex(t, nasEvidence[NASMessageCodeModificationRequest].Vectors[0]))
	if requested.Status != StatusSuccess {
		t.Fatalf("0xC9 oracle: %+v", requested)
	}
	flows := qosFlowsOf(t, requested.Projection, "requestedQosFlows")
	if len(flows) != 1 {
		t.Fatalf("requestedQosFlows = %#v", flows)
	}
	flow := flows[0]
	if fmt.Sprint(flow["qfi"]) != "1" || fmt.Sprint(flow["operation"]) != "3" {
		t.Fatalf("requested flow identity = %#v", flow)
	}
	// A Requested QoS must never publish an authorized 5QI.
	if _, present := flow["fiveQi"]; present {
		t.Fatalf("0xC9 published an authorized fiveQi: %#v", flow)
	}
	for key, want := range map[string]string{
		"gfbrUplinkBps": "200000", "gfbrDownlinkBps": "400000",
		"mfbrUplinkBps": "500000", "mfbrDownlinkBps": "1000000",
	} {
		if got := fmt.Sprint(flow[key]); got != want {
			t.Fatalf("0xC9 %s = %s, want %s (flow %#v)", key, got, want, flow)
		}
	}
	if _, present := requested.Projection["authorizedQosFlows"]; present {
		t.Fatalf("0xC9 must not carry authorizedQosFlows: %#v", requested.Projection)
	}

	authorized := DecodeNAS5GSM(mustHex(t, nasEvidence[NASMessageCodeModificationCommand].Vectors[0]))
	if authorized.Status != StatusSuccess {
		t.Fatalf("0xCB oracle: %+v", authorized)
	}
	authorizedFlows := qosFlowsOf(t, authorized.Projection, "authorizedQosFlows")
	if len(authorizedFlows) != 1 {
		t.Fatalf("authorizedQosFlows = %#v", authorizedFlows)
	}
	authorizedFlow := authorizedFlows[0]
	if fmt.Sprint(authorizedFlow["qfi"]) != "1" || fmt.Sprint(authorizedFlow["fiveQi"]) != "9" {
		t.Fatalf("authorized flow identity = %#v", authorizedFlow)
	}
	for key, want := range map[string]string{
		"gfbrUplinkBps": "200000", "gfbrDownlinkBps": "400000",
		"mfbrUplinkBps": "500000", "mfbrDownlinkBps": "1000000",
	} {
		if got := fmt.Sprint(authorizedFlow[key]); got != want {
			t.Fatalf("0xCB %s = %s, want %s (flow %#v)", key, got, want, authorizedFlow)
		}
	}
	if _, present := authorized.Projection["requestedQosFlows"]; present {
		t.Fatalf("0xCB must not carry requestedQosFlows: %#v", authorized.Projection)
	}
}

// --- R3-04: unqualified messages stay decodable -------------------------

func TestUnqualifiedNASMessagesStayDecodable(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		code int
	}{
		{"0xCA modification reject", []byte{0x2e, 0x01, 0x01, 0xca, 0x24}, NASMessageCodeModificationReject},
		{"0xCC modification complete", []byte{0x2e, 0x06, 0x01, 0xcc}, NASMessageCodeModificationComplete},
		{"0xCD command reject", []byte{0x2e, 0x05, 0x01, 0xcd, 0x24}, NASMessageCodeModificationCmdReject},
		{"0xD2 release reject", []byte{0x2e, 0x05, 0x01, 0xd2, 0x24}, NASMessageCodeReleaseReject},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeNAS5GSM(testCase.raw)
			if result.MessageTypeCode != testCase.code {
				t.Fatalf("messageTypeCode = %#x", result.MessageTypeCode)
			}
			if result.Status == StatusInvalid || result.Status == StatusUnsupportedMessage {
				t.Fatalf("message must stay decodable: %+v", result)
			}
			if result.Qualification.Qualified {
				t.Fatalf("NOT_QUALIFIED message claimed qualification: %+v", result.Qualification)
			}
			if found := hasDiagnostic(result.Diagnostics, DiagNASMessageOutOfSet); !found {
				t.Fatalf("missing %s: %+v", DiagNASMessageOutOfSet, result.Diagnostics)
			}
		})
	}
}

// TestRoundTripSuccessOutsideEvidenceScopeIsNotQualified is the required
// negative: the pinned encoder and decoder agree byte for byte, yet the input is
// not inside any evidenced vector, so it must not be qualified.
func TestRoundTripSuccessOutsideEvidenceScopeIsNotQualified(t *testing.T) {
	// A ModifyRequest carrying only AMBR is outside the evidenced IE 135 scope.
	raw := encodeModifyRequestAMBR(t, 2000, 2000)
	result := DecodeN2Transfer(N2RootModifyRequest, raw)
	if !result.Qualification.ReencodeVerified || !result.Qualification.StructuralParse {
		t.Fatalf("expected a verified round trip: %+v", result.Qualification)
	}
	if result.Status != StatusNotQualified || result.Qualification.Qualified {
		t.Fatalf("out-of-scope round trip must not qualify: %+v", result)
	}
	if found := hasDiagnostic(result.Diagnostics, DiagN2NotQualified); !found {
		t.Fatalf("missing %s: %+v", DiagN2NotQualified, result.Diagnostics)
	}
}

// --- R1-02: independent N2 projection assertions ------------------------

func TestN2SetupRequestEvidenceProjection(t *testing.T) {
	// Second evidenced SetupRequest vector: AMBR, two QoS flows and a tunnel.
	vector := n2Evidence[N2RootSetupRequest].Vectors[1]
	result := DecodeN2Transfer(N2RootSetupRequest, mustHex(t, vector))
	if result.Status != StatusSuccess {
		t.Fatalf("status = %s: %+v", result.Status, result.Diagnostics)
	}
	ambr, ok := result.Projection["sessionAmbr"].(map[string]any)
	if !ok {
		t.Fatalf("sessionAmbr = %#v", result.Projection["sessionAmbr"])
	}
	if fmt.Sprint(ambr["downlink"]) != "1000000" || fmt.Sprint(ambr["uplink"]) != "1000000" {
		t.Fatalf("sessionAmbr = %#v", ambr)
	}
	flows, ok := result.Projection["qosFlows"].([]map[string]any)
	if !ok || len(flows) != 2 {
		t.Fatalf("qosFlows = %#v", result.Projection["qosFlows"])
	}
	for index, wantQFI := range []string{"1", "2"} {
		if got := fmt.Sprint(flows[index]["qfi"]); got != wantQFI {
			t.Fatalf("qosFlows[%d].qfi = %s, want %s", index, got, wantQFI)
		}
		if got := fmt.Sprint(flows[index]["fiveQi"]); got != "9" {
			t.Fatalf("qosFlows[%d].fiveQi = %s, want 9", index, got)
		}
	}
	transport, ok := result.Projection["ulUpTransport"].(map[string]any)
	if !ok {
		t.Fatalf("ulUpTransport = %#v", result.Projection["ulUpTransport"])
	}
	if got := fmt.Sprint(transport["teid"]); got != "263f2591" {
		t.Fatalf("teid = %s, want 263f2591", got)
	}
	if got := fmt.Sprint(transport["transportLayerAddress"]); got != "ac101f3d" {
		t.Fatalf("transportLayerAddress = %s, want ac101f3d", got)
	}
}

// TestN2AsymmetricAMBRPreserved proves the projection keeps the two directions
// apart, which a symmetric vector cannot show.
func TestN2AsymmetricAMBRPreserved(t *testing.T) {
	raw := encodeModifyRequestAMBR(t, 111, 9090)
	result := DecodeN2Transfer(N2RootModifyRequest, raw)
	ambr, ok := result.Projection["sessionAmbr"].(map[string]any)
	if !ok {
		t.Fatalf("sessionAmbr = %#v", result.Projection["sessionAmbr"])
	}
	if fmt.Sprint(ambr["downlink"]) != "111" {
		t.Fatalf("downlink = %v, want 111", ambr["downlink"])
	}
	if fmt.Sprint(ambr["uplink"]) != "9090" {
		t.Fatalf("uplink = %v, want 9090", ambr["uplink"])
	}
}

// --- R1-04: the projection assertions must reject corrupted results -----

func checkSetupRequestProjection(projection map[string]any) error {
	ambr, ok := projection["sessionAmbr"].(map[string]any)
	if !ok {
		return fmt.Errorf("sessionAmbr missing")
	}
	if fmt.Sprint(ambr["downlink"]) != "1000000" {
		return fmt.Errorf("downlink = %v", ambr["downlink"])
	}
	if fmt.Sprint(ambr["uplink"]) != "1000000" {
		return fmt.Errorf("uplink = %v", ambr["uplink"])
	}
	flows, ok := projection["qosFlows"].([]map[string]any)
	if !ok || len(flows) != 2 {
		return fmt.Errorf("qosFlows = %v", projection["qosFlows"])
	}
	if fmt.Sprint(flows[0]["qfi"]) != "1" || fmt.Sprint(flows[1]["qfi"]) != "2" {
		return fmt.Errorf("qfi = %v", flows)
	}
	transport, ok := projection["ulUpTransport"].(map[string]any)
	if !ok {
		return fmt.Errorf("ulUpTransport missing")
	}
	if fmt.Sprint(transport["teid"]) != "263f2591" {
		return fmt.Errorf("teid = %v", transport["teid"])
	}
	if fmt.Sprint(transport["transportLayerAddress"]) != "ac101f3d" {
		return fmt.Errorf("transportLayerAddress = %v", transport["transportLayerAddress"])
	}
	return nil
}

func TestN2ProjectionAssertionsCatchCorruption(t *testing.T) {
	vector := n2Evidence[N2RootSetupRequest].Vectors[1]
	fresh := func() map[string]any {
		return DecodeN2Transfer(N2RootSetupRequest, mustHex(t, vector)).Projection
	}
	if err := checkSetupRequestProjection(fresh()); err != nil {
		t.Fatalf("control projection rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"wrong QFI", func(p map[string]any) {
			flows := p["qosFlows"].([]map[string]any)
			flows[0]["qfi"] = uint64(9)
		}},
		{"wrong TEID", func(p map[string]any) {
			p["ulUpTransport"].(map[string]any)["teid"] = "01020304"
		}},
		{"wrong transport layer address", func(p map[string]any) {
			p["ulUpTransport"].(map[string]any)["transportLayerAddress"] = "0a0a0008"
		}},
		{"missing projection key", func(p map[string]any) {
			delete(p, "qosFlows")
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			projection := fresh()
			testCase.mutate(projection)
			if err := checkSetupRequestProjection(projection); err == nil {
				t.Fatalf("corruption %q was not caught: %#v", testCase.name, projection)
			}
		})
	}
}

// TestN2AsymmetricDirectionSwapIsCaught proves a swapped AMBR direction is
// detectable. It must use an asymmetric input: the evidenced SetupRequest vector
// carries downlink == uplink, so a swap there is invisible by construction.
func TestN2AsymmetricDirectionSwapIsCaught(t *testing.T) {
	check := func(projection map[string]any) error {
		ambr, ok := projection["sessionAmbr"].(map[string]any)
		if !ok {
			return fmt.Errorf("sessionAmbr missing")
		}
		if fmt.Sprint(ambr["downlink"]) != "111" {
			return fmt.Errorf("downlink = %v, want 111", ambr["downlink"])
		}
		if fmt.Sprint(ambr["uplink"]) != "9090" {
			return fmt.Errorf("uplink = %v, want 9090", ambr["uplink"])
		}
		return nil
	}
	fresh := func() map[string]any {
		return DecodeN2Transfer(N2RootModifyRequest, encodeModifyRequestAMBR(t, 111, 9090)).Projection
	}
	if err := check(fresh()); err != nil {
		t.Fatalf("control projection rejected: %v", err)
	}
	swapped := fresh()
	ambr := swapped["sessionAmbr"].(map[string]any)
	ambr["downlink"], ambr["uplink"] = ambr["uplink"], ambr["downlink"]
	if err := check(swapped); err == nil {
		t.Fatalf("swapped AMBR directions were not caught: %#v", ambr)
	}
}

// --- R1-03: the Producer invariants reject corrupted output ------------

func nasOutputJSON(t *testing.T) map[string]any {
	t.Helper()
	result := DecodeNAS5GSM(mustHex(t, nasEvidence[NASMessageCodeModificationCommand].Vectors[0]))
	encoded, err := MarshalNASFamilyOutput(RenderNASFamilyOutput(result))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	object, err := familyObject(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return object
}

func mustMarshal(t *testing.T, object map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(object)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func TestNASInvariantsRejectCorruptedOutput(t *testing.T) {
	if err := CheckNASFamilyInvariants(mustMarshal(t, nasOutputJSON(t))); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}

	t.Run("IE status and projected disagree", func(t *testing.T) {
		object := nasOutputJSON(t)
		ies := object["ies"].([]any)
		ies[0].(map[string]any)["projected"] = false
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("inconsistent IE evidence was accepted")
		}
	})

	t.Run("SUCCESS with a non-decoded IE status", func(t *testing.T) {
		object := nasOutputJSON(t)
		ies := object["ies"].([]any)
		ies[0].(map[string]any)["status"] = "UNKNOWN"
		ies[0].(map[string]any)["projected"] = false
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("SUCCESS with an UNKNOWN IE was accepted")
		}
	})

	t.Run("SUCCESS without projection", func(t *testing.T) {
		object := nasOutputJSON(t)
		object["projection"] = map[string]any{}
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("SUCCESS without projection was accepted")
		}
	})

	t.Run("qualified message type without evidence", func(t *testing.T) {
		object := nasOutputJSON(t)
		object["messageTypeCode"] = json.Number("204") // 0xCC has no evidence record
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("qualified 0xCC without evidence was accepted")
		}
	})
}

func TestN2InvariantsRejectCorruptedOutput(t *testing.T) {
	vector := n2Evidence[N2RootSetupRequest].Vectors[1]
	result := DecodeN2Transfer(N2RootSetupRequest, mustHex(t, vector))
	encoded, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(result))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := CheckN2FamilyInvariants(encoded); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}

	object, err := familyObject(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	t.Run("extension risk under SUCCESS", func(t *testing.T) {
		qualification := object["qualification"].(map[string]any)
		qualification["extensionRisk"] = true
		if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("SUCCESS with extension risk was accepted")
		}
	})

	t.Run("qualified root without evidence", func(t *testing.T) {
		other, _ := familyObject(encoded)
		other["root"] = "PDUSessionResourceSetupUnsuccessfulTransfer"
		if err := CheckN2FamilyInvariants(mustMarshal(t, other)); err == nil {
			t.Fatal("qualified root without evidence was accepted")
		}
	})
}
