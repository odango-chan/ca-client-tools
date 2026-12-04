package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"testing"
)

// decodeNumbers parses JSON preserving json.Number so integer expectations can be
// compared without any float64 rounding.
func decodeNumbers(t *testing.T, raw []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("trailing data in %s", raw)
	}
	return value
}

func projectionJSON(t *testing.T, projection map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(projection)
	if err != nil {
		t.Fatalf("marshal projection: %v", err)
	}
	return raw
}

// --- R3: registered vectors must match their independent expected projection

func TestRegisteredVectorsMatchExpectedProjection(t *testing.T) {
	for code := range nasEvidence {
		evidence := nasEvidence[code]
		expected := evidence.expectedProjections()
		if len(expected) != len(evidence.Vectors) {
			t.Fatalf("%s: %d expected projections for %d vectors",
				evidence.ID, len(expected), len(evidence.Vectors))
		}
		for index, vector := range evidence.Vectors {
			actual := DecodeNAS5GSM(mustHex(t, vector))
			got := decodeNumbers(t, projectionJSON(t, actual.Projection))
			want := decodeNumbers(t, []byte(expected[index]))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s vector %d projection mismatch\n got: %s\nwant: %s",
					evidence.ID, index, projectionJSON(t, actual.Projection), expected[index])
			}
		}
	}
	for root := range n2Evidence {
		evidence := n2Evidence[root]
		expected := evidence.expectedProjections()
		if len(expected) != len(evidence.Vectors) {
			t.Fatalf("%s: %d expected projections for %d vectors",
				evidence.ID, len(expected), len(evidence.Vectors))
		}
		for index, vector := range evidence.Vectors {
			actual := DecodeN2Transfer(root, mustHex(t, vector))
			got := decodeNumbers(t, projectionJSON(t, actual.Projection))
			want := decodeNumbers(t, []byte(expected[index]))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s vector %d projection mismatch\n got: %s\nwant: %s",
					evidence.ID, index, projectionJSON(t, actual.Projection), expected[index])
			}
		}
	}
}

// --- R3: header-only evidence versus unusable evidence -----------------

func TestNASHeaderOnlyEvidenceScope(t *testing.T) {
	// 0xD1 evidence is a valid header-only vector: its evidenced IE scope is
	// genuinely empty, so an IE-free Release Request qualifies.
	headerOnly := mustHex(t, nasEvidence[NASMessageCodeReleaseRequest].Vectors[0])
	clean := DecodeNAS5GSM(headerOnly)
	if clean.Status != StatusSuccess || !clean.Qualification.Qualified {
		t.Fatalf("header-only input must qualify: %+v", clean)
	}
	if len(clean.IEs) != 0 {
		t.Fatalf("expected no IEs: %+v", clean.IEs)
	}

	// The same message type carrying an IE the evidence never exercises stays
	// decodable but falls outside the evidenced scope.
	withIE := DecodeNAS5GSM([]byte{0x2e, 0x05, 0x01, 0xd1, 0x59, 0x01})
	if !withIE.Qualification.ReencodeVerified {
		t.Fatalf("expected a byte-identical round trip: %+v", withIE.Qualification)
	}
	if withIE.Status == StatusSuccess || withIE.Qualification.Qualified {
		t.Fatalf("IE-bearing input outside a header-only scope must not qualify: %+v", withIE)
	}
	if !hasDiagnostic(withIE.Diagnostics, DiagNASMessageOutOfSet) {
		t.Fatalf("missing %s: %+v", DiagNASMessageOutOfSet, withIE.Diagnostics)
	}
}

func TestNASUnusableEvidenceRefusesQualification(t *testing.T) {
	code := NASMessageCodeReleaseCommand
	original := nasEvidence[code]
	defer func() {
		nasEvidence[code] = original
		nasScopeMu.Lock()
		delete(nasScopeCache, code)
		nasScopeMu.Unlock()
	}()

	// A record whose vectors cannot be parsed proves nothing, so qualification
	// must be refused even though the pinned upstream decoder round-trips the
	// input byte for byte.
	nasEvidence[code] = CAEvidence{
		ID:             "TEST-UNPARSEABLE-EVIDENCE",
		Source:         "test fixture",
		SourceRevision: "test fixture",
		Vectors:        []string{"zz"},
		Qualified:      true,
	}
	nasScopeMu.Lock()
	delete(nasScopeCache, code)
	nasScopeMu.Unlock()

	result := DecodeNAS5GSM(mustHex(t, original.Vectors[0]))
	if !result.Qualification.ReencodeVerified {
		t.Fatalf("expected a byte-identical round trip: %+v", result.Qualification)
	}
	if result.Status == StatusSuccess || result.Qualification.Qualified {
		t.Fatalf("unparseable evidence must refuse qualification: %+v", result)
	}
	if !hasDiagnostic(result.Diagnostics, DiagNASMessageOutOfSet) {
		t.Fatalf("missing %s: %+v", DiagNASMessageOutOfSet, result.Diagnostics)
	}
}

// --- R1: production invariant rejects a dropped declared field ---------

func nasOutputFor(t *testing.T, code int) map[string]any {
	t.Helper()
	evidence := nasEvidence[code]
	result := DecodeNAS5GSM(mustHex(t, evidence.Vectors[0]))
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

func TestNASInvariantRejectsDroppedDeclaredField(t *testing.T) {
	// 0xC2 declares six IEs and projects six fields. Dropping one keeps the
	// projection non-empty, so only the declared-IE rule can catch it.
	object := nasOutputFor(t, NASMessageCodeEstablishmentAccept)
	projection := object["projection"].(map[string]any)
	if len(projection) < 2 {
		t.Fatalf("control projection is too small to test: %#v", projection)
	}
	delete(projection, "sessionAmbr")
	if len(projection) == 0 {
		t.Fatal("control projection must stay non-empty")
	}
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("dropping a declared field from a non-empty projection was accepted")
	}
}

func TestN2InvariantRejectsDroppedDeclaredField(t *testing.T) {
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
	projection := object["projection"].(map[string]any)
	if len(projection) < 2 {
		t.Fatalf("control projection is too small to test: %#v", projection)
	}
	delete(projection, "sessionAmbr")
	if len(projection) == 0 {
		t.Fatal("control projection must stay non-empty")
	}
	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("dropping a declared field from a non-empty projection was accepted")
	}
}

// --- R1: production invariant rejects Requested/Authorized QoS mixing ---

func TestNASInvariantRejectsQoSProfileMixing(t *testing.T) {
	t.Run("0xC9 gains authorized QoS", func(t *testing.T) {
		object := nasOutputFor(t, NASMessageCodeModificationRequest)
		projection := object["projection"].(map[string]any)
		if _, ok := projection["requestedQosFlows"]; !ok {
			t.Fatalf("control projection = %#v", projection)
		}
		projection["authorizedQosFlows"] = []map[string]any{{"qfi": uint64(1), "fiveQi": uint64(9)}}
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("0xC9 publishing authorizedQosFlows was accepted")
		}
	})

	t.Run("0xCB gains requested QoS", func(t *testing.T) {
		object := nasOutputFor(t, NASMessageCodeModificationCommand)
		projection := object["projection"].(map[string]any)
		if _, ok := projection["authorizedQosFlows"]; !ok {
			t.Fatalf("control projection = %#v", projection)
		}
		projection["requestedQosFlows"] = []map[string]any{{"qfi": uint64(1)}}
		if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
			t.Fatal("0xCB publishing requestedQosFlows was accepted")
		}
	})

	t.Run("both profiles on one message type", func(t *testing.T) {
		object := nasOutputFor(t, NASMessageCodeModificationRequest)
		projection := object["projection"].(map[string]any)
		projection["authorizedQosFlows"] = []map[string]any{{"qfi": uint64(1)}}
		if err := checkNASQoSProfileExclusivity(object); err == nil {
			t.Fatal("coexisting requested and authorized QoS was accepted")
		}
	})
}

// --- R1: identity consistency -----------------------------------------

func TestNASInvariantRejectsIdentityMismatch(t *testing.T) {
	object := nasOutputFor(t, NASMessageCodeModificationCommand)
	object["lifecycle"] = LifecycleCreate
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("lifecycle that disagrees with the message type code was accepted")
	}
}

func TestN2InvariantRejectsIdentityMismatch(t *testing.T) {
	object := map[string]any{}
	encoded := func() []byte {
		vector := n2Evidence[N2RootReleaseCommand].Vectors[0]
		result := DecodeN2Transfer(N2RootReleaseCommand, mustHex(t, vector))
		raw, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(result))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		parsed, err := familyObject(raw)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		object = parsed
		return raw
	}()
	if err := CheckN2FamilyInvariants(encoded); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}
	object["direction"] = DirectionResponse
	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("direction that disagrees with the root was accepted")
	}
}

// guard: the expected-projection table must not silently lose a record.
func TestExpectedProjectionTableCoversRegistry(t *testing.T) {
	for code := range nasEvidence {
		evidence := nasEvidence[code]
		if _, ok := expectedProjectionsByEvidenceID[evidence.ID]; !ok {
			t.Fatalf("%s has no expected projection entry", evidence.ID)
		}
	}
	for root := range n2Evidence {
		evidence := n2Evidence[root]
		if _, ok := expectedProjectionsByEvidenceID[evidence.ID]; !ok {
			t.Fatalf("%s has no expected projection entry", evidence.ID)
		}
	}
	if len(expectedProjectionsByEvidenceID) != len(nasEvidence)+len(n2Evidence) {
		t.Fatalf("expected-projection table has %d entries for %d records",
			len(expectedProjectionsByEvidenceID), len(nasEvidence)+len(n2Evidence))
	}
	_ = fmt.Sprint
}

// --- R1: the Producer enforces the per-profile projection field set -------

// TestNASInvariantRejectsFieldFromAnotherProfile proves the producer half of the
// per-profile contract: a Release Complete cannot publish a field that belongs to
// an Establishment Accept, even though the published Schema declares that field
// for the family.
func TestNASInvariantRejectsFieldFromAnotherProfile(t *testing.T) {
	object := nasOutputFor(t, NASMessageCodeReleaseComplete)
	projection := object["projection"].(map[string]any)
	if len(projection) != 0 {
		t.Fatalf("control projection = %#v", projection)
	}
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}
	projection["sessionAmbr"] = map[string]any{
		"downlinkUnit": uint64(2), "downlinkValue": uint64(1),
		"uplinkUnit": uint64(2), "uplinkValue": uint64(1),
	}
	if err := CheckNASFamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("a 0xD4 output publishing a 0xC2 projection field was accepted")
	}
}

// TestN2InvariantRejectsFieldFromAnotherRoot is the N2 counterpart: a Release
// Response has no projected field, so it cannot publish a QoS flow list.
func TestN2InvariantRejectsFieldFromAnotherRoot(t *testing.T) {
	result := DecodeN2Transfer(N2RootReleaseResponse, mustHex(t, n2Evidence[N2RootReleaseResponse].Vectors[0]))
	encoded, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(result))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	object, err := familyObject(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err != nil {
		t.Fatalf("control output rejected: %v", err)
	}
	object["projection"].(map[string]any)["qosFlows"] = []map[string]any{{"qfi": uint64(1)}}
	if err := CheckN2FamilyInvariants(mustMarshal(t, object)); err == nil {
		t.Fatal("a Release Response publishing a Setup Request projection field was accepted")
	}
}
