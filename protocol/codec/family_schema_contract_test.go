package codec

import (
	"encoding/json"
	"testing"

	ngapie "github.com/free5gc/ngap/ie"

	providerbindings "github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
	"github.com/odango-chan/ca-client-tools/internal/schemacheck"
)

// This file is the consumer side of the projection contract. Every case compiles
// the Schema the candidate package actually exports (the embedded bytes the
// Provider runtime validates against) and validates a rendered result, so it
// proves that the published document, not a private Go check, rejects a
// mismatch.

func nasOutputSchema(t *testing.T) *schemacheck.Schema {
	t.Helper()
	return compiledFamilySchema(t, providerbindings.NAS5GSMDecodeOutputSchema)
}

func n2OutputSchema(t *testing.T) *schemacheck.Schema {
	t.Helper()
	return compiledFamilySchema(t, providerbindings.N2SMTransferDecodeOutputSchema)
}

// renderedNAS returns one decoded result as the parsed published document.
func renderedNAS(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	encoded, err := MarshalNASFamilyOutput(RenderNASFamilyOutput(DecodeNAS5GSM(raw)))
	if err != nil {
		t.Fatalf("marshal NAS output: %v", err)
	}
	return publishedDocument(t, encoded)
}

func renderedN2(t *testing.T, root string, raw []byte) map[string]any {
	t.Helper()
	encoded, err := MarshalN2FamilyOutput(RenderN2FamilyOutput(DecodeN2Transfer(root, raw)))
	if err != nil {
		t.Fatalf("marshal N2 output: %v", err)
	}
	return publishedDocument(t, encoded)
}

// publishedDocument re-parses a rendered result the way a consumer would: as a
// generic JSON document, not as the Go struct that produced it.
func publishedDocument(t *testing.T, encoded []byte) map[string]any {
	t.Helper()
	value, err := schemacheck.DecodeJSON(encoded)
	if err != nil {
		t.Fatalf("decode rendered output: %v", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("rendered output is %T, want an object", value)
	}
	return object
}

func projectionOf(t *testing.T, document map[string]any) map[string]any {
	t.Helper()
	projection, ok := document["projection"].(map[string]any)
	if !ok {
		t.Fatalf("projection = %#v", document["projection"])
	}
	return projection
}

func validatePublished(t *testing.T, schema *schemacheck.Schema, document map[string]any) error {
	t.Helper()
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal document: %v", err)
	}
	return schema.Validate(encodedJSON(t, encoded))
}

// ensureRejected asserts that the published Schema rejects a document and that
// the unmodified control is accepted: the mutation is the only difference from a
// real result.
func ensureRejected(t *testing.T, schema *schemacheck.Schema, control, mutated map[string]any, what string) {
	t.Helper()
	if err := validatePublished(t, schema, control); err != nil {
		t.Fatalf("control result rejected by the published Schema: %v", err)
	}
	if err := validatePublished(t, schema, mutated); err == nil {
		t.Fatalf("the published Schema accepted %s", what)
	}
}

// TestPublishedSchemaAcceptsIncompleteContainers proves the published N2 Schema
// also accepts the results the new completeness gate produces. A diagnostic code
// that the closed enum did not declare would turn a clean NOT_QUALIFIED result
// into a Provider fault.
func TestPublishedSchemaAcceptsIncompleteContainers(t *testing.T) {
	schema := n2OutputSchema(t)
	cases := []struct {
		name string
		root string
		raw  []byte
		code string
	}{
		{
			name: "setup request without the uplink transport",
			root: N2RootSetupRequest,
			// AMBR, PDU Session Type and a QoS flow list only.
			raw: encodeSetupRequest(t, []ngapie.PDUSessionResourceSetupRequestTransferIEs{
				{PDUSessionAggregateMaximumBitRate: &ngapie.PDUSessionAggregateMaximumBitRate{
					PDUSessionAggregateMaximumBitRateDL: &ngapie.BitRate{Value: 1000},
					PDUSessionAggregateMaximumBitRateUL: &ngapie.BitRate{Value: 1000},
				}},
				{PDUSessionType: &ngapie.PDUSessionType{Value: 1}},
				{QosFlowSetupRequestList: setupQosList(nonDynamicQosFlow(1, 9))},
			}),
			code: DiagN2RequiredIEMissing,
		},
		{
			name: "setup request with an unsupported qos branch",
			root: N2RootSetupRequest,
			raw: encodeSetupRequest(t, []ngapie.PDUSessionResourceSetupRequestTransferIEs{
				{ULNGUUPTNLInformation: setupTransport([]byte{9, 9, 9, 9}, []byte{0x0a, 0x00, 0x00, 0x02})},
				{PDUSessionType: &ngapie.PDUSessionType{Value: 1}},
				{QosFlowSetupRequestList: setupQosList(dynamicQosFlow(1))},
			}),
			code: DiagN2ProjectionIncomplete,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := DecodeN2Transfer(testCase.root, testCase.raw)
			if result.Status != StatusNotQualified || result.Qualification.Qualified {
				t.Fatalf("expected NOT_QUALIFIED, got %s %+v", result.Status, result.Qualification)
			}
			if !hasDiagnostic(result.Diagnostics, testCase.code) {
				t.Fatalf("expected %s, got %+v", testCase.code, result.Diagnostics)
			}
			if err := validatePublished(t, schema, renderedN2(t, testCase.root, testCase.raw)); err != nil {
				t.Fatalf("the published Schema rejected a %s result: %v", testCase.code, err)
			}
		})
	}
}

// TestPublishedSchemasAcceptEveryEvidencedResult proves the published Schemas
// accept every registered evidence vector in both families.
func TestPublishedSchemasAcceptEveryEvidencedResult(t *testing.T) {
	nas := nasOutputSchema(t)
	for code, evidence := range nasEvidence {
		for index, vector := range evidence.Vectors {
			document := renderedNAS(t, mustHex(t, vector))
			if err := validatePublished(t, nas, document); err != nil {
				t.Fatalf("NAS %#x vector %d rejected by the published Schema: %v", code, index, err)
			}
		}
	}
	n2 := n2OutputSchema(t)
	for root, evidence := range n2Evidence {
		for index, vector := range evidence.Vectors {
			document := renderedN2(t, root, mustHex(t, vector))
			if err := validatePublished(t, n2, document); err != nil {
				t.Fatalf("N2 %s vector %d rejected by the published Schema: %v", root, index, err)
			}
		}
	}
}

// TestPublishedSchemaRejectsWrongProjectionType proves a consumer can reject a
// wrongly typed projection field without knowing the decoder.
func TestPublishedSchemaRejectsWrongProjectionType(t *testing.T) {
	schema := nasOutputSchema(t)
	control := renderedNAS(t, mustHex(t, nasEvidence[NASMessageCodeEstablishmentAccept].Vectors[0]))
	if _, present := projectionOf(t, control)["sessionAmbr"]; !present {
		t.Fatalf("control projection = %#v", projectionOf(t, control))
	}

	t.Run("top-level field", func(t *testing.T) {
		mutated := deepCopy(t, control)
		projectionOf(t, mutated)["pduSessionType"] = "ipv4"
		ensureRejected(t, schema, control, mutated, "a string pduSessionType")
	})
	t.Run("nested field", func(t *testing.T) {
		mutated := deepCopy(t, control)
		ambr := projectionOf(t, mutated)["sessionAmbr"].(map[string]any)
		ambr["downlinkValue"] = "25000"
		ensureRejected(t, schema, control, mutated, "a string session AMBR value")
	})
	t.Run("list item field", func(t *testing.T) {
		mutated := deepCopy(t, control)
		rules := projectionOf(t, mutated)["qosRules"].([]any)
		rules[0].(map[string]any)["isDefault"] = "yes"
		ensureRejected(t, schema, control, mutated, "a string qosRules.isDefault")
	})
}

// TestPublishedSchemaRejectsUndeclaredProjectionField proves the projection is
// closed at every level.
func TestPublishedSchemaRejectsUndeclaredProjectionField(t *testing.T) {
	schema := nasOutputSchema(t)
	control := renderedNAS(t, mustHex(t, nasEvidence[NASMessageCodeEstablishmentAccept].Vectors[0]))

	t.Run("top-level", func(t *testing.T) {
		mutated := deepCopy(t, control)
		projectionOf(t, mutated)["rawN1"] = "2e0101c2"
		ensureRejected(t, schema, control, mutated, "an undeclared projection field")
	})
	t.Run("nested", func(t *testing.T) {
		mutated := deepCopy(t, control)
		ambr := projectionOf(t, mutated)["sessionAmbr"].(map[string]any)
		ambr["downlinkRaw"] = "25000"
		ensureRejected(t, schema, control, mutated, "an undeclared nested projection field")
	})
}

// TestPublishedSchemaRejectsAuthorizedFieldOnRequestedQoS is the field-boundary
// case the review named: a Requested QoS result that carries an authorization
// field must be rejected by the published Schema alone.
func TestPublishedSchemaRejectsAuthorizedFieldOnRequestedQoS(t *testing.T) {
	schema := nasOutputSchema(t)
	control := renderedNAS(t, mustHex(t, nasEvidence[NASMessageCodeModificationRequest].Vectors[0]))
	flows, ok := projectionOf(t, control)["requestedQosFlows"].([]any)
	if !ok || len(flows) == 0 {
		t.Fatalf("control projection = %#v", projectionOf(t, control))
	}
	if _, present := flows[0].(map[string]any)["fiveQi"]; present {
		t.Fatal("control Requested QoS already carries an authorized fiveQi")
	}

	mutated := deepCopy(t, control)
	flow := projectionOf(t, mutated)["requestedQosFlows"].([]any)[0].(map[string]any)
	flow["fiveQi"] = json.Number("9")
	ensureRejected(t, schema, control, mutated, "a Requested QoS carrying an authorized fiveQi")

	// The authorized side of the boundary stays valid: 0xCB publishes fiveQi.
	authorized := renderedNAS(t, mustHex(t, nasEvidence[NASMessageCodeModificationCommand].Vectors[0]))
	if err := validatePublished(t, schema, authorized); err != nil {
		t.Fatalf("the authorized QoS control was rejected: %v", err)
	}
	authorizedFlows, ok := projectionOf(t, authorized)["authorizedQosFlows"].([]any)
	if !ok || len(authorizedFlows) == 0 {
		t.Fatalf("authorized projection = %#v", projectionOf(t, authorized))
	}
	if _, present := authorizedFlows[0].(map[string]any)["fiveQi"]; !present {
		t.Fatalf("authorized QoS control lost its fiveQi: %#v", authorizedFlows[0])
	}

	mutatedAuthorized := deepCopy(t, authorized)
	badFlow := projectionOf(t, mutatedAuthorized)["authorizedQosFlows"].([]any)[0].(map[string]any)
	badFlow["fiveQiWithoutAuthorization"] = json.Number("9")
	ensureRejected(t, schema, authorized, mutatedAuthorized, "an Authorized QoS carrying a requested-only field")
}

// TestPublishedN2SchemaCoversTheUnionOfRootFields proves the N2 Schema accepts
// every registered root and rejects a wrongly typed or undeclared projection
// field there too.
func TestPublishedN2SchemaCoversTheUnionOfRootFields(t *testing.T) {
	schema := n2OutputSchema(t)
	control := renderedN2(t, N2RootSetupRequest, mustHex(t, n2Evidence[N2RootSetupRequest].Vectors[1]))
	if err := validatePublished(t, schema, control); err != nil {
		t.Fatalf("control SetupRequest rejected: %v", err)
	}

	t.Run("wrong nested type", func(t *testing.T) {
		mutated := deepCopy(t, control)
		transport := projectionOf(t, mutated)["ulUpTransport"].(map[string]any)
		transport["teid"] = json.Number("641149841")
		ensureRejected(t, schema, control, mutated, "a numeric teid")
	})
	t.Run("undeclared field", func(t *testing.T) {
		mutated := deepCopy(t, control)
		projectionOf(t, mutated)["rawN2"] = "0000"
		ensureRejected(t, schema, control, mutated, "an undeclared N2 projection field")
	})
	t.Run("wrong flow item type", func(t *testing.T) {
		mutated := deepCopy(t, control)
		flows := projectionOf(t, mutated)["qosFlows"].([]any)
		flows[0].(map[string]any)["fiveQi"] = "9"
		ensureRejected(t, schema, control, mutated, "a string fiveQi")
	})
}

// TestPublishedSchemasBindProjectionFieldsToProfiles is the cross-check between
// the two halves of the contract: every field the Go profile tables allow must
// be declared by the published Schema, and every field the published Schema
// declares must belong to at least one profile.
func TestPublishedSchemasBindProjectionFieldsToProfiles(t *testing.T) {
	nasDeclared := declaredProjectionFields(t, providerbindings.NAS5GSMDecodeOutputSchema)
	nasOwned := map[string]bool{}
	for _, fields := range nasProjectionProfiles {
		for _, field := range fields {
			nasOwned[field] = true
			if !nasDeclared[field] {
				t.Fatalf("NAS profile field %q is not declared by the published Schema", field)
			}
		}
	}
	for field := range nasDeclared {
		if !nasOwned[field] {
			t.Fatalf("published NAS Schema declares projection field %q that no profile owns", field)
		}
	}

	n2Declared := declaredProjectionFields(t, providerbindings.N2SMTransferDecodeOutputSchema)
	n2Owned := map[string]bool{}
	for _, fields := range n2ProjectionProfiles {
		for _, field := range fields {
			n2Owned[field] = true
			if !n2Declared[field] {
				t.Fatalf("N2 profile field %q is not declared by the published Schema", field)
			}
		}
	}
	for field := range n2Declared {
		if !n2Owned[field] {
			t.Fatalf("published N2 Schema declares projection field %q that no root owns", field)
		}
	}
}

func declaredProjectionFields(t *testing.T, schema []byte) map[string]bool {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(schema, &document); err != nil {
		t.Fatalf("decode published Schema: %v", err)
	}
	properties, ok := document["properties"].(map[string]any)
	if !ok {
		t.Fatalf("published Schema has no properties")
	}
	projection, ok := properties["projection"].(map[string]any)
	if !ok {
		t.Fatalf("published Schema has no projection property")
	}
	if open, ok := projection["additionalProperties"].(bool); !ok || open {
		t.Fatalf("projection must be closed (additionalProperties:false)")
	}
	fields, ok := projection["properties"].(map[string]any)
	if !ok || len(fields) == 0 {
		t.Fatalf("published Schema declares no projection field")
	}
	declared := make(map[string]bool, len(fields))
	for field := range fields {
		declared[field] = true
	}
	return declared
}

func deepCopy(t *testing.T, document map[string]any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal for copy: %v", err)
	}
	value, err := schemacheck.DecodeJSON(encoded)
	if err != nil {
		t.Fatalf("decode for copy: %v", err)
	}
	copied, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("copied document is %T", value)
	}
	return copied
}
