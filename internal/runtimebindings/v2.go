package runtimebindings

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/odango-chan/ca-client-tools/internal/catalog"
)

// SidecarV2APIVersion is the Provider 2.0.0 Runtime Bindings identity. It is a
// private sidecar: it maps the three public Callables to their private backend
// routes, declares Host-injected private material and exposes the typed
// artifact slot. It grants no Capability and authors no business semantics.
const SidecarV2APIVersion = "ca.tool-provider-runtime-bindings/v2"

// GenerateV2 builds the Provider 2.0.0 sidecar from the Catalog v3 public
// closure. The Schema references point at the Interface Package exports, so no
// second Schema copy or digest is produced.
func GenerateV2(loaded *catalog.Catalog, providerVersion, interfacePackageVersion string) (*Package, error) {
	if loaded == nil {
		return nil, fmt.Errorf("runtimebindings: a loaded v3 catalog is required")
	}
	if loaded.APIVersion != catalog.APIVersionV3 {
		return nil, fmt.Errorf("runtimebindings: sidecar v2 requires a v3 catalog")
	}
	if strings.TrimSpace(providerVersion) == "" {
		return nil, fmt.Errorf("runtimebindings: provider version is required")
	}
	if strings.TrimSpace(interfacePackageVersion) == "" {
		return nil, fmt.Errorf("runtimebindings: interface package version is required")
	}
	schemaPath := make(map[string]string, len(loaded.SchemaFiles))
	for _, source := range loaded.SchemaFiles {
		schemaPath[source.ID] = interfaceSchemaPath(source.Path)
	}

	document := sidecarV2Document{
		APIVersion:      SidecarV2APIVersion,
		ProviderID:      "ca-client-tools.sbi",
		ProviderVersion: providerVersion,
	}
	if loaded.Interface != nil {
		document.InterfacePackage = &interfacePackageDocument{
			PackageID: loaded.Interface.PackageID,
			Version:   interfacePackageVersion,
		}
	}
	bindings := make([]bindingV2Document, 0, len(loaded.Tools))
	for _, tool := range loaded.Tools {
		if len(tool.Capabilities) != 1 {
			return nil, fmt.Errorf("runtimebindings: public Tool %q must declare exactly one Capability", tool.CallableID)
		}
		binding := bindingV2Document{
			RuntimeBindingID:   runtimeBindingID(tool.CallableID),
			RuntimeOperationID: tool.CallableID,
			BackendOperationID: tool.BackendOperationID,
			Effect:             string(tool.Effect),
			CapabilityID:       tool.Capabilities[0],
			QueryContextSchema: schemaReference{Ref: schemaPath[tool.QueryContextSchemaID]},
			OutputSchema:       schemaReference{Ref: schemaPath[tool.OutputSchemaID]},
			PrivateArguments:   []privateArgumentV2{},
		}
		if tool.QueryContextSchemaID == "" || schemaPath[tool.QueryContextSchemaID] == "" {
			return nil, fmt.Errorf("runtimebindings: public Tool %q has no exported query context Schema", tool.CallableID)
		}
		if tool.OutputSchemaID == "" || schemaPath[tool.OutputSchemaID] == "" {
			return nil, fmt.Errorf("runtimebindings: public Tool %q has no exported output Schema", tool.CallableID)
		}
		catalogBinding, ok := loaded.Find(tool.BackendOperationID)
		if !ok {
			return nil, fmt.Errorf("runtimebindings: public Tool %q has no private binding", tool.CallableID)
		}
		if catalogBinding.ArtifactSlots.Configured() {
			slots, err := artifactSlotsDocumentFor(catalogBinding.ArtifactSlots)
			if err != nil {
				return nil, fmt.Errorf("runtimebindings: %s: %w", tool.CallableID, err)
			}
			binding.ArtifactSlots = slots
			for _, input := range catalogBinding.ArtifactSlots.Inputs {
				binding.PrivateArguments = append(binding.PrivateArguments, privateArgumentV2{
					Name:   strings.TrimPrefix(input.Pointer, "/"),
					Source: "PRIVATE_MATERIAL",
					Artifact: &privateArtifactDocument{
						Direction: "INPUT",
						Slot:      input.Slot,
						MediaType: input.MediaType,
						Required:  input.Required,
					},
				})
			}
			// The N2 transfer root is a Host-owned private argument, not an
			// artifact and not a public parameter. It is declared here so the
			// Host knows to inject trusted context, never the model.
			for _, argument := range catalogBinding.Arguments {
				if argument.Name == catalog.N2RootArgument {
					binding.PrivateArguments = append(binding.PrivateArguments, privateArgumentV2{
						Name:   catalog.N2RootArgument,
						Source: "PRIVATE_MATERIAL",
					})
				}
			}
		}
		bindings = append(bindings, binding)
	}
	sort.Slice(bindings, func(i, j int) bool {
		return bindings[i].RuntimeOperationID < bindings[j].RuntimeOperationID
	})
	document.Bindings = bindings
	encoded, err := encodeYAML(document)
	if err != nil {
		return nil, err
	}
	return &Package{
		Bindings: len(bindings),
		Files:    []GeneratedFile{{Path: SidecarName, Bytes: encoded}},
		Sidecar:  encoded,
	}, nil
}

// VerifyV2 regenerates the sidecar and requires a byte-identical staged file.
func VerifyV2(outDir string, loaded *catalog.Catalog, providerVersion, interfacePackageVersion string) error {
	generated, err := GenerateV2(loaded, providerVersion, interfacePackageVersion)
	if err != nil {
		return err
	}
	for _, file := range generated.Files {
		actual, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(file.Path)))
		if err != nil {
			return fmt.Errorf("runtimebindings: read %s: %w", file.Path, err)
		}
		if string(actual) != string(file.Bytes) {
			return fmt.Errorf("runtimebindings: %s differs from the generated release content", file.Path)
		}
	}
	return nil
}

func interfaceSchemaPath(sourcePath string) string {
	trimmed := strings.TrimSuffix(sourcePath, path.Ext(sourcePath)) + ".json"
	return "interface/" + trimmed
}

func artifactSlotsDocumentFor(slots *catalog.ArtifactSlots) (*artifactSlotsDocument, error) {
	if slots == nil {
		return nil, nil
	}
	convert := func(entries []catalog.ArtifactSlot) []artifactSlotDocument {
		result := make([]artifactSlotDocument, 0, len(entries))
		for _, entry := range entries {
			result = append(result, artifactSlotDocument{
				Slot:      entry.Slot,
				Pointer:   entry.Pointer,
				MediaType: entry.MediaType,
				Required:  entry.Required,
			})
		}
		return result
	}
	return &artifactSlotsDocument{Inputs: convert(slots.Inputs), Outputs: convert(slots.Outputs)}, nil
}

type sidecarV2Document struct {
	APIVersion       string                    `yaml:"apiVersion"`
	ProviderID       string                    `yaml:"providerId"`
	ProviderVersion  string                    `yaml:"providerVersion"`
	InterfacePackage *interfacePackageDocument `yaml:"interfacePackage,omitempty"`
	Bindings         []bindingV2Document       `yaml:"bindings"`
}

type interfacePackageDocument struct {
	PackageID string `yaml:"packageId"`
	Version   string `yaml:"version"`
}

type bindingV2Document struct {
	RuntimeBindingID   string                 `yaml:"runtimeBindingId"`
	RuntimeOperationID string                 `yaml:"runtimeOperationId"`
	BackendOperationID string                 `yaml:"backendOperationId"`
	Effect             string                 `yaml:"effect"`
	CapabilityID       string                 `yaml:"capabilityId"`
	QueryContextSchema schemaReference        `yaml:"queryContextSchema"`
	OutputSchema       schemaReference        `yaml:"outputSchema"`
	PrivateArguments   []privateArgumentV2    `yaml:"privateArguments"`
	ArtifactSlots      *artifactSlotsDocument `yaml:"artifactSlots,omitempty"`
}

type privateArgumentV2 struct {
	Name     string                   `yaml:"name"`
	Source   string                   `yaml:"source"`
	Artifact *privateArtifactDocument `yaml:"artifact,omitempty"`
}

type privateArtifactDocument struct {
	Direction string `yaml:"direction"`
	Slot      string `yaml:"slot"`
	MediaType string `yaml:"mediaType"`
	Required  bool   `yaml:"required"`
}

type artifactSlotsDocument struct {
	Inputs  []artifactSlotDocument `yaml:"inputs"`
	Outputs []artifactSlotDocument `yaml:"outputs"`
}

type artifactSlotDocument struct {
	Slot      string `yaml:"slot"`
	Pointer   string `yaml:"pointer"`
	MediaType string `yaml:"mediaType"`
	Required  bool   `yaml:"required"`
}
