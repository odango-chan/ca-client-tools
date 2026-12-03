package catalog

import (
	"encoding/json"
	"os"
	"testing"

	providerbindings "github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
)

func TestParseV3ShippedCatalog(t *testing.T) {
	loaded, err := ParseV3(providerbindings.CatalogV3)
	if err != nil {
		t.Fatalf("parse v3 catalog: %v", err)
	}
	if loaded.APIVersion != APIVersionV3 || loaded.Version != catalogVersionV3 {
		t.Fatalf("identity = %s/%s, want v3/3", loaded.APIVersion, loaded.Version)
	}
	if loaded.Interface == nil || loaded.Interface.PackageID != "urn:wtlab:ca-client-tools:openamsm-sbi-interface" {
		t.Fatalf("interface identity = %+v", loaded.Interface)
	}
	if len(loaded.Bindings) != 4 {
		t.Fatalf("bindings = %d, want 4", len(loaded.Bindings))
	}
	if len(loaded.Tools) != 4 {
		t.Fatalf("tools = %d, want 4", len(loaded.Tools))
	}

	codec, ok := loaded.Find(CodecReadBackendID)
	if !ok {
		t.Fatalf("missing codec binding %q", CodecReadBackendID)
	}
	if !codecSlotsExact(codec.ArtifactSlots) {
		t.Fatalf("codec artifactSlots = %+v", codec.ArtifactSlots)
	}
	if codec.SourceID != "free5gc-nas-v1.3.1-parse-gsm" || codec.SourceOperationID != "ParseGSM" {
		t.Fatalf("codec source = %s/%s", codec.SourceID, codec.SourceOperationID)
	}

	contextBinding, ok := loaded.Find(ContextReadBackendID)
	if !ok || contextBinding.Handler != HandlerSMFContextRead {
		t.Fatalf("context binding = %+v", contextBinding)
	}
	if len(contextBinding.Arguments) != 3 || contextBinding.Arguments[2].Name != "contextKind" ||
		len(contextBinding.Arguments[2].Enum) != 8 {
		t.Fatalf("context selector = %+v", contextBinding.Arguments)
	}
	metricsBinding, ok := loaded.Find(MetricsReadBackendID)
	if !ok || metricsBinding.Handler != HandlerMetricsRead {
		t.Fatalf("metrics binding = %+v", metricsBinding)
	}
	if len(metricsBinding.Arguments) != 3 || metricsBinding.Arguments[0].Name != "resourceKind" ||
		len(metricsBinding.Arguments[0].Enum) != 3 {
		t.Fatalf("metrics selector = %+v", metricsBinding.Arguments)
	}

	public := map[string]string{
		"ca-client-tools.openamsm.smf.mas.context.read":    "openamsm.smf.mas.context.read",
		"ca-client-tools.openamsm.nf.metrics.read":         "openamsm.nf.metrics.read",
		"ca-client-tools.codec.nas.5gsm.decode":            "protocol.nas.5gsm.decode",
		"ca-client-tools.codec.ngap.n2-sm-transfer.decode": "protocol.ngap.n2-sm-transfer.decode",
	}
	for callable, capability := range public {
		tool, ok := loaded.Tool(callable)
		if !ok {
			t.Fatalf("missing public tool %q", callable)
		}
		if len(tool.Capabilities) != 1 || tool.Capabilities[0] != capability {
			t.Fatalf("tool %q capabilities = %v", callable, tool.Capabilities)
		}
	}
}

func TestLoadV3ShippedCatalog(t *testing.T) {
	loaded, err := LoadV3()
	if err != nil {
		t.Fatalf("load v3: %v", err)
	}
	if len(loaded.Bindings) != 4 || len(loaded.Tools) != 4 {
		t.Fatalf("shipped v3 closure = %d bindings/%d tools", len(loaded.Bindings), len(loaded.Tools))
	}
}

// TestArtifactSlotsConformance executes all 15 normative artifactSlots cases.
func TestArtifactSlotsConformance(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/provider-bindings/v3/schemas/catalog/artifact-slots.conformance.json")
	if err != nil {
		t.Fatalf("read conformance fixture: %v", err)
	}
	var fixture struct {
		Cases []struct {
			ID                    string          `json:"id"`
			Codec                 bool            `json:"codec"`
			ExpectSchemaValid     bool            `json:"expectSchemaValid"`
			ExpectInvariantsValid bool            `json:"expectInvariantsValid"`
			Instance              json.RawMessage `json:"instance"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode conformance fixture: %v", err)
	}
	if len(fixture.Cases) != 15 {
		t.Fatalf("artifactSlots cases = %d, want 15", len(fixture.Cases))
	}
	for _, testCase := range fixture.Cases {
		t.Run(testCase.ID, func(t *testing.T) {
			schemaErr, invariantErr := CheckArtifactSlotsInstance(testCase.Instance, testCase.Codec)
			if (schemaErr == nil) != testCase.ExpectSchemaValid {
				t.Fatalf("schema valid = %v, want %v (err=%v)", schemaErr == nil, testCase.ExpectSchemaValid, schemaErr)
			}
			if (invariantErr == nil) != testCase.ExpectInvariantsValid {
				t.Fatalf("invariants valid = %v, want %v (err=%v)", invariantErr == nil, testCase.ExpectInvariantsValid, invariantErr)
			}
		})
	}
}
