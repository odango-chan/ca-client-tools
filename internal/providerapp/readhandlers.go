package providerapp

import (
	"context"
	"encoding/json"

	"github.com/odango-chan/ca-client-tools/internal/artifactchannel"
	"github.com/odango-chan/ca-client-tools/internal/catalog"
	"github.com/odango-chan/ca-client-tools/internal/provider"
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
// it in-process. It performs no remote SBI call, starts no worker and never
// mutates the Owner. The returned observation is the closed 3GPP-named Codec
// Output Schema, validated against both the Schema and the frozen Producer
// invariants before it can become a Provider result.
func (r *providerRuntime) invokeNASCodecRead(ctx context.Context, invocationID string, arguments map[string]any) (provider.Result, error) {
	if r.artifact == nil {
		return provider.Result{}, &provider.Fault{
			Code:   provider.CodeBackendOperationUnsupported,
			Detail: map[string]any{"reason": "NOT_CONFIGURED"},
		}
	}
	value, ok := arguments[catalog.CodecInputArgument]
	if !ok {
		return provider.Result{}, &provider.Fault{Code: provider.CodeBackendArgumentsInvalid}
	}
	token, ok := artifactchannel.ReferenceValue(value)
	if !ok {
		return provider.Result{}, &provider.Fault{Code: provider.CodeArtifactReferenceInvalid}
	}
	data, mediaType, err := r.artifact.ReadAll(ctx, token, invocationID, catalog.CodecInputSlot)
	if err != nil {
		if mapped := mapArtifactInvocError(ctx, err); mapped != nil {
			return provider.Result{}, mapped
		}
		return provider.Result{}, &provider.Fault{Code: provider.CodeArtifactTransferFailed}
	}
	if !sameMediaType(mediaType, catalog.CodecMediaType) {
		return provider.Result{}, &provider.Fault{Code: provider.CodeArtifactReferenceInvalid}
	}
	result := codec.DecodeReleaseRequest(data)
	encoded, marshalErr := codec.MarshalOutput(codec.RenderOutput(result))
	if marshalErr != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	if err := codec.CheckSchema(encoded); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	if err := codec.CheckInvariants(encoded); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	var response map[string]any
	if err := json.Unmarshal(encoded, &response); err != nil {
		return provider.Result{}, &provider.Fault{Code: provider.CodeProviderInternal}
	}
	return provider.Result{HTTPStatus: 200, Response: response}, nil
}
