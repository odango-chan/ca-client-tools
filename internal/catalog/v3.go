package catalog

import (
	"encoding/json"
	"fmt"
	"regexp"

	providerbindings "github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
)

// Handler and schema identities fixed by the Provider 3.0.0 public closure.
const (
	ContextReadBackendID = "openamsm.smf.mas.context.read"
	MetricsReadBackendID = "openamsm.nf.metrics.read"
	CodecReadBackendID   = "protocol.nas.5gsm.decode"
	N2CodecReadBackendID = "protocol.ngap.n2-sm-transfer.decode"

	ContextReadServiceKey = "openamsm-smf-context"
	MetricsReadServiceKey = "openamsm-nf-metrics"
	CodecReadServiceKey   = "openamsm-nas-codec"
	N2CodecReadServiceKey = "openamsm-ngap-codec"

	CodecInputArgument = "n1_sm"
	CodecInputSlot     = "n1Message"
	CodecMediaType     = "application/vnd.3gpp.5gnas"
	CodecInputPointer  = "/n1_sm"

	N2CodecInputArgument = "n2_sm"
	N2CodecInputSlot     = "n2Message"
	N2CodecMediaType     = "application/vnd.3gpp.ngap"
	N2CodecInputPointer  = "/n2_sm"
	N2RootArgument       = "n2_root"
)

// N2Roots is the frozen root enum of the Host-owned private argument n2_root.
var N2Roots = []string{
	"PDUSessionResourceSetupRequestTransfer",
	"PDUSessionResourceSetupResponseTransfer",
	"PDUSessionResourceModifyRequestTransfer",
	"PDUSessionResourceModifyResponseTransfer",
	"PDUSessionResourceReleaseCommandTransfer",
	"PDUSessionResourceReleaseResponseTransfer",
}

func isCodecHandler(handler string) bool {
	return handler == HandlerNASCodecRead || handler == HandlerNGAPCodecRead
}

// sourceKindGoModule is a v3-only source kind. It pins one file of a Go module
// that supplies the protocol implementation; the exact module version and file
// blob are fixed in the catalog. v2 remains closed to this kind.
const sourceKindGoModule = "go-module"

var slotPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

// v3File is the Provider 2.0.0 private catalog. It reuses the v2 metadata and
// public Tool shape and adds the typed artifactSlots extension per binding.
type v3File struct {
	APIVersion string     `yaml:"apiVersion"`
	Kind       string     `yaml:"kind"`
	Metadata   v2Metadata `yaml:"metadata"`
	Spec       v3Spec     `yaml:"spec"`
}

type v3Spec struct {
	Schemas     map[string]any `yaml:"schemas"`
	SchemaFiles []v2SchemaFile `yaml:"schemaFiles"`
	Bindings    []v3Binding    `yaml:"bindings"`
	Tools       []v2Tool       `yaml:"tools"`
}

type v3Binding struct {
	v2Binding     `yaml:",inline"`
	ArtifactSlots *v3ArtifactSlots `yaml:"artifactSlots"`
}

type v3ArtifactSlots struct {
	Inputs  []v3ArtifactSlot `yaml:"inputs"`
	Outputs []v3ArtifactSlot `yaml:"outputs"`
}

type v3ArtifactSlot struct {
	Slot      string `yaml:"slot"`
	Pointer   string `yaml:"pointer"`
	MediaType string `yaml:"mediaType"`
	Required  *bool  `yaml:"required"`
}

// v3Validated holds the artifact content converted during validation.
type v3Validated struct {
	sources     map[string]v2Source
	schemas     map[string]json.RawMessage
	slots       map[string]*ArtifactSlots
	interfaceID *InterfaceIdentity
	tools       []Tool
	schemaFiles []SchemaSource
}

// LoadV3 loads the Provider 2.0.0 embedded Catalog v3.
func LoadV3() (*Catalog, error) {
	return loadV3Shipped(providerbindings.CatalogV3)
}

// ParseV3 loads and structurally validates one Catalog v3 artifact.
func ParseV3(raw []byte) (*Catalog, error) {
	return load(raw)
}

func loadV3Shipped(raw []byte) (*Catalog, error) {
	catalog, err := load(raw)
	if err != nil {
		return nil, err
	}
	if catalog.APIVersion != APIVersionV3 {
		return nil, fmt.Errorf("catalog: embedded artifact is not %s", APIVersionV3)
	}
	if err := validateShippedV3(catalog); err != nil {
		return nil, err
	}
	return catalog, nil
}

func validateV3Artifact(file *v3File) (*v3Validated, error) {
	if file.Kind != Kind {
		return nil, fmt.Errorf("catalog: kind must be %q", Kind)
	}
	if file.Metadata.ProviderID != catalogProviderID {
		return nil, fmt.Errorf("catalog: metadata.providerId must be %q", catalogProviderID)
	}
	if file.Metadata.CatalogVersion != catalogVersionV3 {
		return nil, fmt.Errorf("catalog: metadata.catalogVersion must be %q", catalogVersionV3)
	}
	if len(file.Metadata.Sources) == 0 {
		return nil, catalogError("metadata.sources must not be empty")
	}
	validated := &v3Validated{
		sources: make(map[string]v2Source, len(file.Metadata.Sources)),
		schemas: make(map[string]json.RawMessage, len(file.Spec.Schemas)),
		slots:   make(map[string]*ArtifactSlots, len(file.Spec.Bindings)),
	}
	for position, source := range file.Metadata.Sources {
		where := fmt.Sprintf("metadata.sources[%d]", position)
		if err := validateV3Source(source, where); err != nil {
			return nil, err
		}
		if _, duplicate := validated.sources[source.SourceID]; duplicate {
			return nil, fmt.Errorf("catalog: %s: duplicate sourceId %q", where, source.SourceID)
		}
		validated.sources[source.SourceID] = source
	}
	if len(file.Spec.Schemas) == 0 {
		return nil, catalogError("spec.schemas must not be empty")
	}
	for name, value := range file.Spec.Schemas {
		if !operationIDPattern.MatchString(name) {
			return nil, fmt.Errorf("catalog: spec.schemas: invalid schema name %q", name)
		}
		encoded, err := validateSchemaValue(value, "spec.schemas."+name)
		if err != nil {
			return nil, err
		}
		validated.schemas[name] = encoded
	}
	if len(file.Spec.Bindings) == 0 {
		return nil, catalogError("spec.bindings must not be empty")
	}
	seen := make(map[string]struct{}, len(file.Spec.Bindings))
	for position := range file.Spec.Bindings {
		binding := &file.Spec.Bindings[position]
		where := fmt.Sprintf("spec.bindings[%d]", position)
		if !operationIDPattern.MatchString(binding.BackendOperationID) {
			return nil, fmt.Errorf("catalog: %s: invalid backendOperationId %q", where, binding.BackendOperationID)
		}
		if _, duplicate := seen[binding.BackendOperationID]; duplicate {
			return nil, fmt.Errorf("catalog: %s: duplicate backendOperationId %q", where, binding.BackendOperationID)
		}
		seen[binding.BackendOperationID] = struct{}{}
		slots, err := validateV3ArtifactSlots(binding.ArtifactSlots, where+".artifactSlots")
		if err != nil {
			return nil, err
		}
		if isCodecHandler(binding.Handler) && slots == nil {
			return nil, fmt.Errorf("catalog: %s: typed artifact binding requires artifactSlots", where)
		}
		if !isCodecHandler(binding.Handler) && slots != nil {
			return nil, fmt.Errorf("catalog: %s: artifactSlots is only permitted on a typed artifact binding", where)
		}
		if err := validateV3Binding(binding, where, validated.sources, validated.schemas, slots); err != nil {
			return nil, err
		}
		validated.slots[binding.BackendOperationID] = slots
	}
	synthetic := &v2File{
		APIVersion: file.APIVersion,
		Kind:       file.Kind,
		Metadata:   file.Metadata,
		Spec: v2Spec{
			Schemas:     file.Spec.Schemas,
			SchemaFiles: file.Spec.SchemaFiles,
			Bindings:    make([]v2Binding, 0, len(file.Spec.Bindings)),
			Tools:       file.Spec.Tools,
		},
	}
	for position := range file.Spec.Bindings {
		synthetic.Spec.Bindings = append(synthetic.Spec.Bindings, file.Spec.Bindings[position].v2Binding)
	}
	interfaceID, tools, schemaFiles, err := validateV2Tools(synthetic)
	if err != nil {
		return nil, err
	}
	validated.interfaceID = interfaceID
	validated.tools = tools
	validated.schemaFiles = schemaFiles
	return validated, nil
}

func validateV3Source(source v2Source, where string) error {
	switch source.Kind {
	case sourceKindOpenAPI, sourceKindOpenAMSMSource, sourceKindGoModule:
	default:
		return fmt.Errorf("catalog: %s: unsupported source kind %q", where, source.Kind)
	}
	if !operationIDPattern.MatchString(source.SourceID) {
		return fmt.Errorf("catalog: %s: invalid sourceId %q", where, source.SourceID)
	}
	if source.Repository == "" {
		return fmt.Errorf("catalog: %s: repository must not be empty", where)
	}
	if !commitPattern.MatchString(source.Commit) {
		return fmt.Errorf("catalog: %s: commit must be 40 lowercase hex characters", where)
	}
	if err := validateRelativePath(source.Path, where+".path"); err != nil {
		return err
	}
	if !commitPattern.MatchString(source.GitBlobSha) {
		return fmt.Errorf("catalog: %s: gitBlobSha must be 40 lowercase hex characters", where)
	}
	return nil
}

func validateV3Binding(binding *v3Binding, where string, sources map[string]v2Source, schemas map[string]json.RawMessage, slots *ArtifactSlots) error {
	if !serviceKeyPattern.MatchString(binding.ServiceKey) {
		return fmt.Errorf("catalog: %s: invalid serviceKey %q", where, binding.ServiceKey)
	}
	effect := Effect(binding.Effect)
	switch effect {
	case EffectRead, EffectMutation:
	default:
		return fmt.Errorf("catalog: %s: unsupported effect %q", where, binding.Effect)
	}
	source, ok := sources[binding.Source.SourceID]
	if !ok {
		return fmt.Errorf("catalog: %s: sourceId %q is not declared in metadata.sources", where, binding.Source.SourceID)
	}
	if !operationIDPattern.MatchString(binding.Source.OperationID) {
		return fmt.Errorf("catalog: %s: source.operationId must be a non-empty operation ID", where)
	}
	switch source.Kind {
	case sourceKindOpenAPI, sourceKindGoModule:
		if binding.Source.SourceSymbol != "" {
			return fmt.Errorf("catalog: %s: %s-source bindings must not set sourceSymbol", where, source.Kind)
		}
		if binding.Source.Method != "" || binding.Source.Path != "" {
			return fmt.Errorf("catalog: %s: %s-source bindings must not set source method/path", where, source.Kind)
		}
	case sourceKindOpenAMSMSource:
		if binding.Source.SourceSymbol == "" {
			return fmt.Errorf("catalog: %s: openamsm-source bindings require sourceSymbol", where)
		}
		if !validMethod(binding.Source.Method) {
			return fmt.Errorf("catalog: %s: openamsm-source bindings require a supported method", where)
		}
		if err := validateAbsolutePath(binding.Source.Path, where+".source.path"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("catalog: %s: unsupported source kind %q", where, source.Kind)
	}
	if binding.Request == nil || binding.Request.MediaType != "application/json" {
		return fmt.Errorf("catalog: %s: request.mediaType must be application/json", where)
	}
	if binding.Response == nil || len(binding.Response.MediaTypes) == 0 {
		return fmt.Errorf("catalog: %s: response.mediaTypes must not be empty", where)
	}
	for position, mediaType := range binding.Response.MediaTypes {
		if !mediaTypePattern.MatchString(mediaType) {
			return fmt.Errorf("catalog: %s: response.mediaTypes[%d] is an invalid media type", where, position)
		}
	}
	if binding.Response.SchemaRef != "" {
		if _, ok := schemas[binding.Response.SchemaRef]; !ok {
			return fmt.Errorf("catalog: %s: response.schemaRef %q is not declared in spec.schemas", where, binding.Response.SchemaRef)
		}
	}
	if binding.ContextType != "" {
		if _, ok := allowedContextTypes[binding.ContextType]; !ok {
			return fmt.Errorf("catalog: %s: unsupported contextType %q", where, binding.ContextType)
		}
	}

	switch binding.Handler {
	case HandlerSMFContextQuery:
		return validateSMFContextBinding(&binding.v2Binding, source, where)
	case HandlerAMFMetricsList:
		return validateMetricsBinding(&binding.v2Binding, source, where, "openamsm-amf-metrics")
	case HandlerSMFMetricsList:
		return validateMetricsBinding(&binding.v2Binding, source, where, "openamsm-smf-metrics")
	case HandlerGenericSBI:
		_, err := validateGenericBinding(&binding.v2Binding, effect, source, where)
		return err
	case HandlerSMFContextRead:
		return validateContextReadBinding(binding, source, where)
	case HandlerMetricsRead:
		return validateMetricsReadBinding(binding, source, where)
	case HandlerNASCodecRead:
		return validateCodecReadBinding(binding, source, where, slots)
	case HandlerNGAPCodecRead:
		return validateN2CodecReadBinding(binding, source, where, slots)
	default:
		return fmt.Errorf("catalog: %s: unsupported handler %q", where, binding.Handler)
	}
}

func validateContextReadBinding(binding *v3Binding, source v2Source, where string) error {
	if binding.Generic != nil || binding.ContextType != "" {
		return fmt.Errorf("catalog: %s: context-read dispatcher must not declare a generic spec or contextType", where)
	}
	if source.Kind != sourceKindOpenAPI {
		return fmt.Errorf("catalog: %s: context-read dispatcher requires an openapi source", where)
	}
	if binding.ServiceKey != ContextReadServiceKey {
		return fmt.Errorf("catalog: %s: context-read dispatcher requires serviceKey %q", where, ContextReadServiceKey)
	}
	if binding.Response.SchemaRef == "" {
		return fmt.Errorf("catalog: %s: context-read dispatcher requires response.schemaRef", where)
	}
	if _, err := validateArgumentList(binding.Arguments, where+".arguments", false); err != nil {
		return err
	}
	if len(binding.Arguments) != 3 {
		return fmt.Errorf("catalog: %s: context-read dispatcher requires supi, pduSessionId and contextKind", where)
	}
	if err := requireArgument(binding.Arguments[0], "supi", "string", true); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if binding.Arguments[0].Pattern != `^imsi-[0-9]{1,15}$` {
		return fmt.Errorf("catalog: %s: supi pattern is invalid", where)
	}
	if err := requireArgument(binding.Arguments[1], "pduSessionId", "integer", true); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if binding.Arguments[1].Minimum == nil || *binding.Arguments[1].Minimum != 0 ||
		binding.Arguments[1].Maximum == nil || *binding.Arguments[1].Maximum != 255 {
		return fmt.Errorf("catalog: %s: pduSessionId must be in [0,255]", where)
	}
	if err := requireArgument(binding.Arguments[2], "contextKind", "string", true); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if !sameStrings(binding.Arguments[2].Enum, []string{"sc", "pa", "upn", "ssm", "iam", "ups", "ca", "saa"}) {
		return fmt.Errorf("catalog: %s: contextKind must be the closed 8-value selector", where)
	}
	if binding.Effect != string(EffectRead) {
		return fmt.Errorf("catalog: %s: context-read dispatcher must be READ", where)
	}
	return nil
}

func validateMetricsReadBinding(binding *v3Binding, source v2Source, where string) error {
	if binding.Generic != nil || binding.ContextType != "" {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher must not declare a generic spec or contextType", where)
	}
	if source.Kind != sourceKindOpenAMSMSource {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher requires an openamsm-source source", where)
	}
	if binding.ServiceKey != MetricsReadServiceKey {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher requires serviceKey %q", where, MetricsReadServiceKey)
	}
	if binding.Response.SchemaRef == "" {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher requires response.schemaRef", where)
	}
	if _, err := validateArgumentList(binding.Arguments, where+".arguments", false); err != nil {
		return err
	}
	if len(binding.Arguments) != 3 {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher requires resourceKind, page and pageSize", where)
	}
	if err := requireArgument(binding.Arguments[0], "resourceKind", "string", true); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if !sameStrings(binding.Arguments[0].Enum, []string{"amf.ue-info", "amf.gnb-info", "smf.pdu-info"}) {
		return fmt.Errorf("catalog: %s: resourceKind must be the closed 3-value selector", where)
	}
	if err := requireArgument(binding.Arguments[1], "page", "integer", false); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if binding.Arguments[1].Minimum == nil || *binding.Arguments[1].Minimum != 0 ||
		!integerDefaultIs(binding.Arguments[1].Default, 0) {
		return fmt.Errorf("catalog: %s: page must default to 0", where)
	}
	if err := requireArgument(binding.Arguments[2], "pageSize", "integer", false); err != nil {
		return fmt.Errorf("catalog: %s: %w", where, err)
	}
	if binding.Arguments[2].Minimum == nil || *binding.Arguments[2].Minimum != 1 ||
		binding.Arguments[2].Maximum == nil || *binding.Arguments[2].Maximum != 100 ||
		!integerDefaultIs(binding.Arguments[2].Default, 100) {
		return fmt.Errorf("catalog: %s: pageSize must default to 100 in [1,100]", where)
	}
	if binding.Effect != string(EffectRead) {
		return fmt.Errorf("catalog: %s: metrics-read dispatcher must be READ", where)
	}
	return nil
}

func validateCodecReadBinding(binding *v3Binding, source v2Source, where string, slots *ArtifactSlots) error {
	if binding.Generic != nil || binding.ContextType != "" {
		return fmt.Errorf("catalog: %s: codec binding must not declare a generic spec or contextType", where)
	}
	if source.Kind != sourceKindGoModule {
		return fmt.Errorf("catalog: %s: codec binding requires a go-module source", where)
	}
	if binding.ServiceKey != CodecReadServiceKey {
		return fmt.Errorf("catalog: %s: codec binding requires serviceKey %q", where, CodecReadServiceKey)
	}
	if binding.Effect != string(EffectRead) {
		return fmt.Errorf("catalog: %s: codec binding must be READ", where)
	}
	if slots == nil {
		return fmt.Errorf("catalog: %s: codec binding requires artifactSlots", where)
	}
	if !codecSlotsExact(slots) {
		return fmt.Errorf("catalog: %s: codec artifactSlots must be inputs=[n1Message//n1_sm/application/vnd.3gpp.5gnas/true] and outputs=[]", where)
	}
	if _, err := validateArgumentList(binding.Arguments, where+".arguments", false); err != nil {
		return err
	}
	if len(binding.Arguments) != 1 || binding.Arguments[0].Name != CodecInputArgument ||
		binding.Arguments[0].Type != "object" || !binding.Arguments[0].Required {
		return fmt.Errorf("catalog: %s: codec binding requires the required object argument n1_sm", where)
	}
	return nil
}

func validateN2CodecReadBinding(binding *v3Binding, source v2Source, where string, slots *ArtifactSlots) error {
	if binding.Generic != nil || binding.ContextType != "" {
		return fmt.Errorf("catalog: %s: N2 codec binding must not declare a generic spec or contextType", where)
	}
	if source.Kind != sourceKindGoModule {
		return fmt.Errorf("catalog: %s: N2 codec binding requires a go-module source", where)
	}
	if binding.ServiceKey != N2CodecReadServiceKey {
		return fmt.Errorf("catalog: %s: N2 codec binding requires serviceKey %q", where, N2CodecReadServiceKey)
	}
	if binding.Effect != string(EffectRead) {
		return fmt.Errorf("catalog: %s: N2 codec binding must be READ", where)
	}
	if slots == nil {
		return fmt.Errorf("catalog: %s: N2 codec binding requires artifactSlots", where)
	}
	if !n2CodecSlotsExact(slots) {
		return fmt.Errorf("catalog: %s: N2 codec artifactSlots must be inputs=[n2Message//n2_sm/application/vnd.3gpp.ngap/true] and outputs=[]", where)
	}
	if _, err := validateArgumentList(binding.Arguments, where+".arguments", false); err != nil {
		return err
	}
	if len(binding.Arguments) != 2 || binding.Arguments[0].Name != N2CodecInputArgument ||
		binding.Arguments[0].Type != "object" || !binding.Arguments[0].Required {
		return fmt.Errorf("catalog: %s: N2 codec binding requires the required object argument n2_sm and n2_root", where)
	}
	root := binding.Arguments[1]
	if root.Name != N2RootArgument || root.Type != "string" || !root.Required || !sameStrings(root.Enum, N2Roots) {
		return fmt.Errorf("catalog: %s: N2 codec binding requires n2_root with the frozen six-root enum", where)
	}
	return nil
}

func n2CodecSlotsExact(slots *ArtifactSlots) bool {
	if slots == nil || len(slots.Outputs) != 0 || len(slots.Inputs) != 1 {
		return false
	}
	slot := slots.Inputs[0]
	return slot.Slot == N2CodecInputSlot && slot.Pointer == N2CodecInputPointer &&
		slot.MediaType == N2CodecMediaType && slot.Required
}

func validateV3ArtifactSlots(raw *v3ArtifactSlots, where string) (*ArtifactSlots, error) {
	if raw == nil {
		return nil, nil
	}
	convert := func(entries []v3ArtifactSlot, allowMissing bool, direction string) ([]ArtifactSlot, error) {
		if entries == nil {
			if allowMissing {
				return nil, fmt.Errorf("catalog: %s.%s must be an array", where, direction)
			}
			return nil, nil
		}
		result := make([]ArtifactSlot, 0, len(entries))
		seen := make(map[string]bool, len(entries))
		for position, entry := range entries {
			entryWhere := fmt.Sprintf("%s.%s[%d]", where, direction, position)
			if !slotPattern.MatchString(entry.Slot) {
				return nil, fmt.Errorf("catalog: %s: invalid slot %q", entryWhere, entry.Slot)
			}
			if seen[entry.Slot] {
				return nil, fmt.Errorf("catalog: %s: duplicate slot %q", entryWhere, entry.Slot)
			}
			seen[entry.Slot] = true
			if !validCatalogJSONPointer(entry.Pointer) || len(entry.Pointer) < 2 {
				return nil, fmt.Errorf("catalog: %s: pointer must be an RFC 6901 JSON Pointer", entryWhere)
			}
			if !mediaTypePattern.MatchString(entry.MediaType) {
				return nil, fmt.Errorf("catalog: %s: invalid mediaType %q", entryWhere, entry.MediaType)
			}
			if entry.Required == nil {
				return nil, fmt.Errorf("catalog: %s: required must be a boolean", entryWhere)
			}
			result = append(result, ArtifactSlot{
				Slot:      entry.Slot,
				Pointer:   entry.Pointer,
				MediaType: entry.MediaType,
				Required:  *entry.Required,
			})
		}
		return result, nil
	}
	inputs, err := convert(raw.Inputs, true, "inputs")
	if err != nil {
		return nil, err
	}
	outputs, err := convert(raw.Outputs, true, "outputs")
	if err != nil {
		return nil, err
	}
	return &ArtifactSlots{Inputs: inputs, Outputs: outputs}, nil
}

func codecSlotsExact(slots *ArtifactSlots) bool {
	if slots == nil || len(slots.Outputs) != 0 || len(slots.Inputs) != 1 {
		return false
	}
	slot := slots.Inputs[0]
	return slot.Slot == CodecInputSlot && slot.Pointer == CodecInputPointer &&
		slot.MediaType == CodecMediaType && slot.Required
}

func buildV3Catalog(raw []byte, file *v3File, validated *v3Validated) (*Catalog, error) {
	catalog := &Catalog{
		APIVersion:  file.APIVersion,
		Version:     file.Metadata.CatalogVersion,
		Digest:      digest(raw),
		Interface:   validated.interfaceID,
		Sources:     make([]Source, 0, len(file.Metadata.Sources)),
		SchemaFiles: append([]SchemaSource(nil), validated.schemaFiles...),
		Tools:       append([]Tool(nil), validated.tools...),
		Schemas:     validated.schemas,
	}
	for _, source := range file.Metadata.Sources {
		catalog.Sources = append(catalog.Sources, Source{
			SourceID:   source.SourceID,
			Kind:       source.Kind,
			Repository: source.Repository,
			Commit:     source.Commit,
			Path:       source.Path,
			GitBlobSha: source.GitBlobSha,
		})
	}
	for _, rawBinding := range file.Spec.Bindings {
		binding := Binding{
			BackendOperationID: rawBinding.BackendOperationID,
			Effect:             Effect(rawBinding.Effect),
			Handler:            rawBinding.Handler,
			ServiceKey:         rawBinding.ServiceKey,
			ContextType:        rawBinding.ContextType,
			SourceID:           rawBinding.Source.SourceID,
			SourceOperationID:  rawBinding.Source.OperationID,
			SourceSymbol:       rawBinding.Source.SourceSymbol,
			Method:             rawBinding.Source.Method,
			Path:               rawBinding.Source.Path,
			RequestMediaType:   rawBinding.Request.MediaType,
			ResponseMediaTypes: append([]string(nil), rawBinding.Response.MediaTypes...),
			ResponseSchemaRef:  rawBinding.Response.SchemaRef,
			Arguments:          convertArguments(rawBinding.Arguments),
			ArtifactSlots:      validated.slots[rawBinding.BackendOperationID],
		}
		catalog.Bindings = append(catalog.Bindings, binding)
	}
	if err := catalog.buildIndex(); err != nil {
		return nil, err
	}
	return catalog, nil
}

func validateShippedV3(catalog *Catalog) error {
	if catalog.APIVersion != APIVersionV3 || catalog.Version != catalogVersionV3 {
		return fmt.Errorf("catalog: shipped v3 identity is invalid")
	}
	if catalog.Interface == nil {
		return catalogError("the shipped v3 artifact must declare its Interface Package identity")
	}
	if len(catalog.Bindings) != 4 {
		return fmt.Errorf("catalog: shipped v3 artifact must declare exactly 4 bindings, got %d", len(catalog.Bindings))
	}
	if len(catalog.Tools) != 4 {
		return fmt.Errorf("catalog: shipped v3 artifact must publish exactly 4 Tools, got %d", len(catalog.Tools))
	}
	expectedBindings := map[string]struct {
		handler string
		read    bool
	}{
		ContextReadBackendID: {handler: HandlerSMFContextRead, read: true},
		MetricsReadBackendID: {handler: HandlerMetricsRead, read: true},
		CodecReadBackendID:   {handler: HandlerNASCodecRead, read: true},
		N2CodecReadBackendID: {handler: HandlerNGAPCodecRead, read: true},
	}
	for id, expected := range expectedBindings {
		binding, ok := catalog.Find(id)
		if !ok {
			return fmt.Errorf("catalog: shipped v3 artifact is missing binding %q", id)
		}
		if binding.Handler != expected.handler || (binding.Effect == EffectRead) != expected.read {
			return fmt.Errorf("catalog: shipped v3 binding %q does not match the frozen handler/effect", id)
		}
	}
	codec, ok := catalog.Find(CodecReadBackendID)
	if !ok || !codecSlotsExact(codec.ArtifactSlots) {
		return fmt.Errorf("catalog: shipped v3 Codec binding artifactSlots do not match the frozen n1Message profile")
	}
	ngap, ok := catalog.Find(N2CodecReadBackendID)
	if !ok || !n2CodecSlotsExact(ngap.ArtifactSlots) {
		return fmt.Errorf("catalog: shipped v3 N2 Codec binding artifactSlots do not match the frozen n2Message profile")
	}
	expectedTools := map[string]string{
		"ca-client-tools.openamsm.smf.mas.context.read":    "openamsm.smf.mas.context.read",
		"ca-client-tools.openamsm.nf.metrics.read":         "openamsm.nf.metrics.read",
		"ca-client-tools.codec.nas.5gsm.decode":            "protocol.nas.5gsm.decode",
		"ca-client-tools.codec.ngap.n2-sm-transfer.decode": "protocol.ngap.n2-sm-transfer.decode",
	}
	for callableID, capabilityID := range expectedTools {
		tool, ok := catalog.Tool(callableID)
		if !ok {
			return fmt.Errorf("catalog: shipped v3 artifact is missing public Tool %q", callableID)
		}
		if len(tool.Capabilities) != 1 || tool.Capabilities[0] != capabilityID {
			return fmt.Errorf("catalog: public Tool %q must map to exactly one Capability %q", callableID, capabilityID)
		}
		if tool.Effect != EffectRead || tool.Kind != toolKindObservation {
			return fmt.Errorf("catalog: public Tool %q must be a READ observation", callableID)
		}
	}
	return nil
}

func requireArgument(argument v2Argument, name, argumentType string, required bool) error {
	if argument.Name != name || argument.Type != argumentType || argument.Required != required {
		return fmt.Errorf("argument %q must be %s required=%v", name, argumentType, required)
	}
	if argument.Pattern != "" && argumentType != "string" {
		return fmt.Errorf("argument %q pattern is invalid", name)
	}
	return nil
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for position := range got {
		if got[position] != want[position] {
			return false
		}
	}
	return true
}

func integerDefaultIs(value any, want int64) bool {
	got, ok := integerValue(value)
	return ok && got == want
}
