package providerapp

import (
	"context"
	"errors"

	"github.com/odango-chan/ca-client-tools/internal/artifactchannel"
	"github.com/odango-chan/ca-client-tools/internal/catalog"
	"github.com/odango-chan/ca-client-tools/internal/provider"
	"github.com/odango-chan/ca-client-tools/internal/schemacheck"
	"github.com/odango-chan/ca-client-tools/protocol/codec"
)

// invokeSMFContextRead is the single public SMF context-read dispatcher. The
// closed contextKind selector is mapped to one private MAS family; it is a
// business argument, never a Callable or backend selector visible to Skill/LLM.
func (r *providerRuntime) invokeSMFContextRead(ctx context.Context, arguments map[string]any) (provider.Result, error) {
	kind, _ := arguments["contextKind"].(string)
	masID := selectorMASID(kind)
	if masID == "" {
		return provider.Result{}, &provider.Fault{Code: provider.CodeBackendArgumentsInvalid}
	}
	supi, _ := arguments["supi"].(string)
	psiValue, _ := arguments["pduSessionId"].(int64)
	return r.invokeSMFContextQuery(ctx, masID, supi, int(psiValue))
}

func selectorMASID(kind string) string {
	switch kind {
	case "sc":
		return "SC"
	case "pa":
		return "PA"
	case "upn":
		return "UPN"
	case "ssm":
		return "SSM"
	case "iam":
		return "IAM"
	case "ups":
		return "UPS"
	case "ca":
		return "CA"
	case "saa":
		return "SAA"
	default:
		return ""
	}
}

// invokeMetricsRead is the single public NF metrics-read dispatcher. The closed
// resourceKind selector chooses the reviewed upstream list resource.
func (r *providerRuntime) invokeMetricsRead(ctx context.Context, arguments map[string]any) (provider.Result, error) {
	kind, _ := arguments["resourceKind"].(string)
	page, pageSize := pageArguments(arguments)
	if r.metrics == nil {
		return provider.Result{}, &provider.Fault{
			Code:   provider.CodeBackendOperationUnsupported,
			Detail: map[string]any{"reason": "NOT_CONFIGURED"},
		}
	}
	switch kind {
	case "amf.ue-info":
		if _, ok := r.services.metricsOrigin(ServiceKeyAMFMetrics); !ok {
			return provider.Result{}, &provider.Fault{Code: provider.CodeBackendOperationUnsupported, Detail: map[string]any{"reason": "NOT_CONFIGURED"}}
		}
		result, err := r.metrics.GetUEInfo(ctx, page, pageSize)
		if err != nil {
			return provider.Result{}, mapMetricsError(err)
		}
		return provider.Result{HTTPStatus: 200, Response: result}, nil
	case "amf.gnb-info":
		if _, ok := r.services.metricsOrigin(ServiceKeyAMFMetrics); !ok {
			return provider.Result{}, &provider.Fault{Code: provider.CodeBackendOperationUnsupported, Detail: map[string]any{"reason": "NOT_CONFIGURED"}}
		}
		result, err := r.metrics.GetGNBInfo(ctx, page, pageSize)
		if err != nil {
			return provider.Result{}, mapMetricsError(err)
		}
		return provider.Result{HTTPStatus: 200, Response: result}, nil
	case "smf.pdu-info":
		if _, ok := r.services.metricsOrigin(ServiceKeySMFMetrics); !ok {
			return provider.Result{}, &provider.Fault{Code: provider.CodeBackendOperationUnsupported, Detail: map[string]any{"reason": "NOT_CONFIGURED"}}
		}
		result, err := r.metrics.GetPDUInfo(ctx, page, pageSize)
		if err != nil {
			return provider.Result{}, mapMetricsError(err)
		}
		return provider.Result{HTTPStatus: 200, Response: result}, nil
	default:
		return provider.Result{}, &provider.Fault{Code: provider.CodeBackendArgumentsInvalid}
	}
}

// invokeNASCodecRead reads the invocation-scoped n1Message artifact and decodes
// it in-process through the family-level NAS 5GSM facade. It performs no remote
// SBI call, starts no worker and never mutates the Owner. The returned
// observation is the closed family Output Schema, validated against both the
// Schema and the Producer invariants before it can become a Provider result.
func (r *providerRuntime) invokeNASCodecRead(ctx context.Context, invocationID string, arguments map[string]any) (provider.Result, error) {
	data, err := r.readCodecArtifact(ctx, invocationID, arguments, catalog.CodecInputArgument, catalog.CodecInputSlot, catalog.CodecMediaType)
	if err != nil {
		return provider.Result{}, err
	}
	result := codec.DecodeNAS5GSM(data)
	encoded, err := codec.MarshalNASFamilyOutput(codec.RenderNASFamilyOutput(result))
	if err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	if err := codec.CheckNASFamilyInvariants(encoded); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	response, err := codecProviderResult(encoded, r.nasOutputSchema)
	if err != nil {
		return provider.Result{}, err
	}
	return response, nil
}

// invokeNGAPCodecRead reads the invocation-scoped n2Message artifact and
// decodes exactly the Host-supplied N2 SM Transfer root. The root is a trusted
// private argument, never a public parameter and never guessed from the bytes.
func (r *providerRuntime) invokeNGAPCodecRead(ctx context.Context, invocationID string, arguments map[string]any) (provider.Result, error) {
	root, ok := arguments[catalog.N2RootArgument].(string)
	if !ok || !codec.IsSupportedN2Root(root) {
		return provider.Result{}, &provider.Fault{Code: provider.CodeBackendArgumentsInvalid}
	}
	data, err := r.readCodecArtifact(ctx, invocationID, arguments, catalog.N2CodecInputArgument, catalog.N2CodecInputSlot, catalog.N2CodecMediaType)
	if err != nil {
		return provider.Result{}, err
	}
	result := codec.DecodeN2Transfer(root, data)
	encoded, err := codec.MarshalN2FamilyOutput(codec.RenderN2FamilyOutput(result))
	if err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	if err := codec.CheckN2FamilyInvariants(encoded); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	response, err := codecProviderResult(encoded, r.n2OutputSchema)
	if err != nil {
		return provider.Result{}, err
	}
	return response, nil
}

// readCodecArtifact resolves and reads one invocation-scoped artifact slot and
// enforces the registered media type. It returns Provider faults, never raw
// protocol errors.
func (r *providerRuntime) readCodecArtifact(ctx context.Context, invocationID string, arguments map[string]any, argumentName, slot, mediaType string) ([]byte, error) {
	if r.artifact == nil {
		return nil, &provider.Fault{
			Code:   provider.CodeBackendOperationUnsupported,
			Detail: map[string]any{"reason": "NOT_CONFIGURED"},
		}
	}
	value, ok := arguments[argumentName]
	if !ok {
		return nil, &provider.Fault{Code: provider.CodeBackendArgumentsInvalid}
	}
	token, ok := artifactchannel.ReferenceValue(value)
	if !ok {
		return nil, &provider.Fault{Code: provider.CodeArtifactReferenceInvalid}
	}
	data, actualMediaType, err := r.artifact.ReadAll(ctx, token, invocationID, slot)
	if err != nil {
		if mapped := mapArtifactInvocError(ctx, err); mapped != nil {
			return nil, mapped
		}
		return nil, &provider.Fault{Code: provider.CodeArtifactTransferFailed}
	}
	if !sameMediaType(actualMediaType, mediaType) {
		return nil, &provider.Fault{Code: provider.CodeArtifactReferenceInvalid}
	}
	return data, nil
}

// codecProviderResult turns one canonical Codec family result into the Provider
// Result. The document is parsed exactly once with number preservation, and that
// same value is both Schema validated and returned, so the validated document and
// the returned document cannot diverge.
func codecProviderResult(encoded []byte, schema *schemacheck.Schema) (provider.Result, error) {
	response, err := codecResponse(encoded)
	if err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	if err := schema.Validate(response); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	return provider.Result{HTTPStatus: 200, Response: response}, nil
}

// codecResponse parses one canonical Codec family result exactly once. The same
// parsed value is used for Schema validation and for the Provider Response, so
// the validated document and the returned document cannot diverge.
//
// Numbers stay json.Number: a value above 2^53 is never rounded through
// float64, and a re-serialization of the Result is byte-identical for integers.
// Trailing data, an empty document and a non-object top level are rejected.
func codecResponse(raw []byte) (map[string]any, error) {
	value, err := schemacheck.DecodeJSON(raw)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("codec response must be a JSON object")
	}
	return object, nil
}
