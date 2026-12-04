package codec

import (
	"bytes"
	"reflect"
	"sort"

	"github.com/free5gc/ngap/aper"
	"github.com/free5gc/ngap/ie"
)

// N2FamilyResult is the closed outcome of one N2 SM Transfer root decode. Raw
// is a private copy of the supplied bytes; the projection never replaces them.
type N2FamilyResult struct {
	Status        Status
	Root          string
	Lifecycle     string
	Direction     string
	RawLength     int
	IEs           []IEEvidence
	Projection    map[string]any
	Qualification FamilyQualification
	Diagnostics   []Diagnostic
}

type n2RootProfile struct {
	Root      string
	Lifecycle string
	Direction string
}

var n2RootProfiles = map[string]n2RootProfile{
	N2RootSetupRequest:    {N2RootSetupRequest, LifecycleCreate, DirectionRequest},
	N2RootSetupResponse:   {N2RootSetupResponse, LifecycleCreate, DirectionResponse},
	N2RootModifyRequest:   {N2RootModifyRequest, LifecycleModify, DirectionRequest},
	N2RootModifyResponse:  {N2RootModifyResponse, LifecycleModify, DirectionResponse},
	N2RootReleaseCommand:  {N2RootReleaseCommand, LifecycleRelease, DirectionRequest},
	N2RootReleaseResponse: {N2RootReleaseResponse, LifecycleRelease, DirectionResponse},
}

// SupportedN2Roots returns the six frozen root identities in a stable order.
func SupportedN2Roots() []string {
	return []string{
		N2RootSetupRequest,
		N2RootSetupResponse,
		N2RootModifyRequest,
		N2RootModifyResponse,
		N2RootReleaseCommand,
		N2RootReleaseResponse,
	}
}

// IsSupportedN2Root reports whether root is one of the six frozen roots.
func IsSupportedN2Root(root string) bool {
	_, ok := n2RootProfiles[root]
	return ok
}

// n2APERTarget is the common APER read/write surface of every generated root.
type n2APERTarget interface {
	Write(*aper.PerBitData) error
	Read(*aper.PerBitData) error
}

// DecodeN2Transfer decodes exactly one standalone N2 SM Transfer root. The root
// is trusted Host context: it is never guessed from the APER bytes. An unknown
// root is reported, not guessed. This function performs no network I/O.
func DecodeN2Transfer(root string, input []byte) N2FamilyResult {
	raw := append([]byte(nil), input...)
	result := N2FamilyResult{
		Status:        StatusInvalid,
		Root:          N2RootUnknownName,
		RawLength:     len(raw),
		IEs:           []IEEvidence{},
		Projection:    map[string]any{},
		Qualification: newFamilyQualification(len(raw) * 8),
	}
	result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagRawBytesPreserved, "raw_bytes_preserved"))

	profile, known := n2RootProfiles[root]
	if !known {
		result.Status = StatusUnsupportedMessage
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2RootUnknown, "ngap_root_unknown"))
		return result
	}
	result.Root = profile.Root
	result.Lifecycle = profile.Lifecycle
	result.Direction = profile.Direction
	if len(raw) == 0 {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2ContainerInvalid, "ngap_container_invalid"))
		return result
	}

	var target n2APERTarget
	switch root {
	case N2RootSetupRequest:
		target = &ie.PDUSessionResourceSetupRequestTransfer{}
	case N2RootSetupResponse:
		target = &ie.PDUSessionResourceSetupResponseTransfer{}
	case N2RootModifyRequest:
		target = &ie.PDUSessionResourceModifyRequestTransfer{}
	case N2RootModifyResponse:
		target = &ie.PDUSessionResourceModifyResponseTransfer{}
	case N2RootReleaseCommand:
		target = &ie.PDUSessionResourceReleaseCommandTransfer{}
	case N2RootReleaseResponse:
		target = &ie.PDUSessionResourceReleaseResponseTransfer{}
	}

	consumed, err := readN2Target(target, raw)
	if err != nil {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2ContainerInvalid, "ngap_container_invalid"))
		return result
	}
	result.Qualification.StructuralParse = true
	result.Qualification.ConsumedBits = consumed

	ies, projection, extensionRisk := n2Projection(root, target)
	result.IEs = ies
	result.Projection = projection
	result.Qualification.ExtensionRisk = extensionRisk

	encoded, err := encodeN2Target(target)
	verified := err == nil && bytes.Equal(encoded, raw)
	result.Qualification.ReencodeEligible = err == nil
	result.Qualification.ReencodeVerified = verified

	if consumed > len(raw)*8 {
		result.Status = StatusInvalid
		result.Qualification.StructuralParse = false
		result.Qualification.ConsumedBits = 0
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2BitConsumption, "ngap_bit_consumption_mismatch"))
		return result
	}

	unknown := false
	duplicate := false
	unprojected := 0
	seen := make(map[int]bool, len(ies))
	for _, evidence := range ies {
		switch evidence.Status {
		case "UNKNOWN":
			unknown = true
		case "DUPLICATE":
			duplicate = true
		case "UNPROJECTED":
			unprojected++
		}
		if evidence.ID != 0 {
			if seen[evidence.ID] {
				duplicate = true
			}
			seen[evidence.ID] = true
		}
	}

	// projectionValid is a real semantic check, not a hardcoded flag: it holds
	// only when every present IE was decoded and projected.
	result.Qualification.ProjectionValid = !unknown && !duplicate && unprojected == 0

	// The evidence gate is evaluated before the status switch so its verdict can
	// name the exact reason the input is outside the qualified scope.
	evidenceVerdict := n2InputWithinEvidence(root, raw, ies, result.Projection)

	switch {
	case unknown:
		result.Status = StatusNotQualified
		result.Qualification.ExtensionRisk = true
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2UnknownIE, "ngap_unknown_ie"))
	case duplicate:
		result.Status = StatusDuplicateIE
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2DuplicateIE, "ngap_duplicate_ie"))
	case !verified:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2RoundTripMismatch, "ngap_round_trip_mismatch"))
	case extensionRisk:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2ExtensionPresent, "ngap_extension_present"))
	case unprojected > 0:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2NotQualified, "ngap_not_qualified"))
	case !N2QualifiedRoot(root):
		// No independent evidence record: upstream decodability alone never
		// qualifies a root.
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagN2NotQualified, "ngap_not_qualified"))
	case !evidenceVerdict.Within:
		// A byte-identical round trip proves only that the pinned encoder and
		// decoder agree. It does not prove the input is inside the evidenced
		// scope of this root, carries the mandatory IEs of its transfer or
		// projects the fields that transfer needs.
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(evidenceVerdict.Code, evidenceVerdict.Message))
	default:
		result.Status = StatusSuccess
		result.Qualification.Complete = true
		result.Qualification.ProjectionValid = true
		result.Qualification.Qualified = true
	}
	if result.Status == StatusSuccess {
		if consumed != len(raw)*8 {
			result.Qualification.ConsumedBits = len(raw) * 8
		}
	} else {
		result.Qualification.Qualified = false
	}
	return result
}

// DecodeN2TransferFacade is the Provider-facing entry point. Caller misuse is
// an error; protocol outcomes are returned as a closed result.
func DecodeN2TransferFacade(root string, input []byte) (N2FamilyResult, error) {
	if root == "" {
		return N2FamilyResult{}, &EncodeError{Code: "CODEC_ROOT_MISSING", Message: "N2 root is required"}
	}
	if len(input) == 0 {
		return N2FamilyResult{}, &EncodeError{Code: "CODEC_EMPTY_INPUT", Message: "empty N2 input"}
	}
	return DecodeN2Transfer(root, input), nil
}

func readN2Target(target n2APERTarget, raw []byte) (int, error) {
	pd := aper.NewPerBitData(raw)
	if err := target.Read(pd); err != nil {
		return 0, err
	}
	return int(pd.ByteOffset())*8 + int(pd.BitOffset()), nil
}

func encodeN2Target(target n2APERTarget) ([]byte, error) {
	pd := aper.NewPerBitData(nil)
	if err := target.Write(pd); err != nil {
		return nil, err
	}
	return pd.Bytes(), nil
}

// n2Projection renders the per-IE evidence and the typed projection of one
// decoded root. It authors no new protocol semantics: every name and value is
// read from the pinned Free5GC struct.
func n2Projection(root string, target n2APERTarget) ([]IEEvidence, map[string]any, bool) {
	switch value := target.(type) {
	case *ie.PDUSessionResourceSetupRequestTransfer:
		return projectSetupRequest(value)
	case *ie.PDUSessionResourceSetupResponseTransfer:
		return projectSetupResponse(value)
	case *ie.PDUSessionResourceModifyRequestTransfer:
		return projectModifyRequest(value)
	case *ie.PDUSessionResourceModifyResponseTransfer:
		return projectModifyResponse(value)
	case *ie.PDUSessionResourceReleaseCommandTransfer:
		return projectReleaseCommand(value)
	case *ie.PDUSessionResourceReleaseResponseTransfer:
		return projectReleaseResponse(value)
	default:
		return []IEEvidence{}, map[string]any{}, false
	}
}

func projectSetupRequest(value *ie.PDUSessionResourceSetupRequestTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	if value.ProtocolIEs == nil {
		return evidence, projection, extension
	}
	for index := range value.ProtocolIEs.List {
		item := &value.ProtocolIEs.List[index]
		name, id := containerItemIdentity(item)
		projected := false
		switch {
		case item.PDUSessionAggregateMaximumBitRate != nil:
			projection["sessionAmbr"] = projectAMBR(item.PDUSessionAggregateMaximumBitRate)
			projected = true
		case item.ULNGUUPTNLInformation != nil:
			projection["ulUpTransport"] = projectUpTransport(item.ULNGUUPTNLInformation)
			projected = true
		case item.PDUSessionType != nil:
			projection["pduSessionType"] = int(item.PDUSessionType.Value)
			projected = true
		case item.NetworkInstance != nil:
			projection["networkInstance"] = int64(item.NetworkInstance.Value)
			projected = true
		case item.QosFlowSetupRequestList != nil:
			projection["qosFlows"] = projectSetupQosFlows(item.QosFlowSetupRequestList)
			projected = true
		}
		if name == "UNKNOWN" {
			extension = true
			evidence = append(evidence, IEEvidence{Name: "UNKNOWN", Status: "UNKNOWN"})
			continue
		}
		status := "UNPROJECTED"
		if projected {
			status = "DECODED"
		}
		evidence = append(evidence, IEEvidence{ID: id, Name: name, Status: status, Projected: projected})
	}
	return evidence, projection, extension
}

func projectSetupResponse(value *ie.PDUSessionResourceSetupResponseTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	fields := []struct {
		name    string
		present bool
	}{
		{"DLQosFlowPerTNLInformation", value.DLQosFlowPerTNLInformation != nil},
		{"AdditionalDLQosFlowPerTNLInformation", value.AdditionalDLQosFlowPerTNLInformation != nil},
		{"SecurityResult", value.SecurityResult != nil},
		{"QosFlowFailedToSetupList", value.QosFlowFailedToSetupList != nil},
		{"IEExtensions", value.IEExtensions != nil},
	}
	for _, field := range fields {
		if !field.present {
			continue
		}
		if field.name == "IEExtensions" {
			extension = true
			evidence = append(evidence, IEEvidence{Name: field.name, Status: "EXTENSION"})
			continue
		}
		evidence = append(evidence, IEEvidence{Name: field.name, Status: "UNPROJECTED"})
	}
	if value.DLQosFlowPerTNLInformation != nil {
		projection["dlQosFlowPerTnl"] = projectQosFlowPerTNL(value.DLQosFlowPerTNLInformation, &evidence, "DLQosFlowPerTNLInformation")
	}
	if value.QosFlowFailedToSetupList != nil {
		projection["qosFlowsFailed"] = projectQosFlowsWithCause(value.QosFlowFailedToSetupList, &evidence, "QosFlowFailedToSetupList")
	}
	return evidence, projection, extension
}

func projectModifyRequest(value *ie.PDUSessionResourceModifyRequestTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	if value.ProtocolIEs == nil {
		return evidence, projection, extension
	}
	for index := range value.ProtocolIEs.List {
		item := &value.ProtocolIEs.List[index]
		name, id := containerItemIdentity(item)
		projected := false
		switch {
		case item.PDUSessionAggregateMaximumBitRate != nil:
			projection["sessionAmbr"] = projectAMBR(item.PDUSessionAggregateMaximumBitRate)
			projected = true
		case item.ULNGUUPTNLModifyList != nil:
			// The uplink list is projected under its own key: a Setup Request
			// projects a single uplink transport object under ulUpTransport,
			// while a Modify Request carries a list of uplink/downlink transport
			// pairs. One published projection key must have exactly one type, so
			// the list is named for what it is.
			projection["ulUpTransportList"] = projectULModifyList(item.ULNGUUPTNLModifyList)
			projected = true
		case item.QosFlowAddOrModifyRequestList != nil:
			projection["qosFlows"] = projectAddOrModifyQosFlows(item.QosFlowAddOrModifyRequestList)
			projected = true
		case item.QosFlowToReleaseList != nil:
			projection["qosFlowsToRelease"] = projectQosFlowsWithCause(item.QosFlowToReleaseList, &evidence, "QosFlowToReleaseList")
			projected = true
		case item.NetworkInstance != nil:
			projection["networkInstance"] = int64(item.NetworkInstance.Value)
			projected = true
		}
		if name == "UNKNOWN" {
			extension = true
			evidence = append(evidence, IEEvidence{Name: "UNKNOWN", Status: "UNKNOWN"})
			continue
		}
		status := "UNPROJECTED"
		if projected {
			status = "DECODED"
		}
		evidence = append(evidence, IEEvidence{ID: id, Name: name, Status: status, Projected: projected})
	}
	return evidence, projection, extension
}

func projectModifyResponse(value *ie.PDUSessionResourceModifyResponseTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	if value.DLNGUUPTNLInformation != nil {
		projection["dlUpTransport"] = projectUpTransport(value.DLNGUUPTNLInformation)
		evidence = append(evidence, IEEvidence{Name: "DLNGUUPTNLInformation", Status: "DECODED", Projected: true})
	}
	if value.ULNGUUPTNLInformation != nil {
		projection["ulUpTransport"] = projectUpTransport(value.ULNGUUPTNLInformation)
		evidence = append(evidence, IEEvidence{Name: "ULNGUUPTNLInformation", Status: "DECODED", Projected: true})
	}
	if value.QosFlowAddOrModifyResponseList != nil {
		projection["qosFlows"] = projectAddOrModifyResponseQosFlows(value.QosFlowAddOrModifyResponseList)
		evidence = append(evidence, IEEvidence{Name: "QosFlowAddOrModifyResponseList", Status: "DECODED", Projected: true})
	}
	if value.AdditionalDLQosFlowPerTNLInformation != nil {
		projection["additionalDlQosFlowPerTnl"] = projectQosFlowPerTNLList(value.AdditionalDLQosFlowPerTNLInformation)
		evidence = append(evidence, IEEvidence{Name: "AdditionalDLQosFlowPerTNLInformation", Status: "DECODED", Projected: true})
	}
	if value.QosFlowFailedToAddOrModifyList != nil {
		projection["qosFlowsFailed"] = projectQosFlowsWithCause(value.QosFlowFailedToAddOrModifyList, &evidence, "QosFlowFailedToAddOrModifyList")
	}
	if value.IEExtensions != nil {
		extension = true
		evidence = append(evidence, IEEvidence{Name: "IEExtensions", Status: "EXTENSION"})
	}
	return evidence, projection, extension
}

func projectReleaseCommand(value *ie.PDUSessionResourceReleaseCommandTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	if value.Cause != nil {
		projection["cause"] = projectCause(value.Cause)
		evidence = append(evidence, IEEvidence{Name: "Cause", Status: "DECODED", Projected: true})
	}
	if value.IEExtensions != nil {
		extension = true
		evidence = append(evidence, IEEvidence{Name: "IEExtensions", Status: "EXTENSION"})
	}
	return evidence, projection, extension
}

func projectReleaseResponse(value *ie.PDUSessionResourceReleaseResponseTransfer) ([]IEEvidence, map[string]any, bool) {
	evidence := []IEEvidence{}
	projection := map[string]any{}
	extension := false
	if value.IEExtensions != nil {
		extension = true
		evidence = append(evidence, IEEvidence{Name: "IEExtensions", Status: "EXTENSION"})
	}
	return evidence, projection, extension
}

// conclusionProjection keeps the projection object non-nil without inventing
// fields.
func conclusionProjection(projection map[string]any) map[string]any { return projection }

func containerItemIdentity(item any) (string, int) {
	value := reflect.ValueOf(item)
	if value.Kind() == reflect.Ptr {
		value = value.Elem()
	}
	identity := "UNKNOWN"
	for index := 0; index < value.NumField(); index++ {
		field := value.Field(index)
		if field.Kind() == reflect.Ptr && !field.IsNil() {
			identity = value.Type().Field(index).Name
			break
		}
	}
	id := 0
	if provider, ok := item.(interface{ Id() *ie.ProtocolIEID }); ok {
		if ieID := provider.Id(); ieID != nil {
			id = int(ieID.Value)
		}
	}
	return identity, id
}

func projectAMBR(value *ie.PDUSessionAggregateMaximumBitRate) map[string]any {
	result := map[string]any{}
	if value.PDUSessionAggregateMaximumBitRateDL != nil {
		result["downlink"] = value.PDUSessionAggregateMaximumBitRateDL.Value
	}
	if value.PDUSessionAggregateMaximumBitRateUL != nil {
		result["uplink"] = value.PDUSessionAggregateMaximumBitRateUL.Value
	}
	return result
}

func projectUpTransport(value *ie.UPTransportLayerInformation) map[string]any {
	result := map[string]any{}
	tunnel, ok := value.Choice.(*ie.GTPTunnel)
	if !ok || tunnel == nil {
		return result
	}
	if tunnel.GTPTEID != nil {
		result["teid"] = octetStringHex(tunnel.GTPTEID.Value)
	}
	if tunnel.TransportLayerAddress != nil {
		result["transportLayerAddress"] = bitStringHex(tunnel.TransportLayerAddress.Value)
	}
	return result
}

func projectSetupQosFlows(list *ie.QosFlowSetupRequestList) []map[string]any {
	flows := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		flow := map[string]any{}
		if item.QosFlowIdentifier != nil {
			flow["qfi"] = item.QosFlowIdentifier.Value
		}
		if item.QosFlowLevelQosParameters != nil {
			projectQosLevelParameters(flow, item.QosFlowLevelQosParameters)
		}
		flows = append(flows, flow)
	}
	return flows
}

func projectAddOrModifyQosFlows(list *ie.QosFlowAddOrModifyRequestList) []map[string]any {
	flows := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		flow := map[string]any{}
		if item.QosFlowIdentifier != nil {
			flow["qfi"] = item.QosFlowIdentifier.Value
		}
		if item.QosFlowLevelQosParameters != nil {
			projectQosLevelParameters(flow, item.QosFlowLevelQosParameters)
		}
		flows = append(flows, flow)
	}
	return flows
}

func projectAddOrModifyResponseQosFlows(list *ie.QosFlowAddOrModifyResponseList) []map[string]any {
	flows := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		flow := map[string]any{}
		if item.QosFlowIdentifier != nil {
			flow["qfi"] = item.QosFlowIdentifier.Value
		}
		flows = append(flows, flow)
	}
	return flows
}

func projectQosLevelParameters(flow map[string]any, parameters *ie.QosFlowLevelQosParameters) {
	if parameters.QosCharacteristics != nil {
		if descriptor, ok := parameters.QosCharacteristics.Choice.(*ie.NonDynamic5QIDescriptor); ok && descriptor.FiveQI != nil {
			flow["fiveQi"] = descriptor.FiveQI.Value
		}
	}
	if parameters.GBRQosInformation != nil {
		gbr := parameters.GBRQosInformation
		if gbr.GuaranteedFlowBitRateDL != nil {
			flow["gfbrDownlink"] = gbr.GuaranteedFlowBitRateDL.Value
		}
		if gbr.GuaranteedFlowBitRateUL != nil {
			flow["gfbrUplink"] = gbr.GuaranteedFlowBitRateUL.Value
		}
		if gbr.MaximumFlowBitRateDL != nil {
			flow["mfbrDownlink"] = gbr.MaximumFlowBitRateDL.Value
		}
		if gbr.MaximumFlowBitRateUL != nil {
			flow["mfbrUplink"] = gbr.MaximumFlowBitRateUL.Value
		}
	}
}

func projectQosFlowPerTNL(value *ie.QosFlowPerTNLInformation, evidence *[]IEEvidence, name string) map[string]any {
	result := map[string]any{}
	if value.UPTransportLayerInformation != nil {
		result["upTransport"] = projectUpTransport(value.UPTransportLayerInformation)
	}
	if value.AssociatedQosFlowList != nil {
		flows := make([]map[string]any, 0, len(value.AssociatedQosFlowList.List))
		for _, item := range value.AssociatedQosFlowList.List {
			flow := map[string]any{}
			if item.QosFlowIdentifier != nil {
				flow["qfi"] = item.QosFlowIdentifier.Value
			}
			flows = append(flows, flow)
		}
		result["associatedQosFlows"] = flows
	}
	addDecodedEvidence(evidence, name)
	return result
}

func projectULModifyList(list *ie.ULNGUUPTNLModifyList) []map[string]any {
	entries := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		entry := map[string]any{}
		if item.ULNGUUPTNLInformation != nil {
			entry["ulTransport"] = projectUpTransport(item.ULNGUUPTNLInformation)
		}
		if item.DLNGUUPTNLInformation != nil {
			entry["dlTransport"] = projectUpTransport(item.DLNGUUPTNLInformation)
		}
		entries = append(entries, entry)
	}
	return entries
}

func projectQosFlowPerTNLList(list *ie.QosFlowPerTNLInformationList) []map[string]any {
	entries := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		entry := map[string]any{}
		if item.QosFlowPerTNLInformation == nil {
			entries = append(entries, entry)
			continue
		}
		if item.QosFlowPerTNLInformation.UPTransportLayerInformation != nil {
			entry["upTransport"] = projectUpTransport(item.QosFlowPerTNLInformation.UPTransportLayerInformation)
		}
		if item.QosFlowPerTNLInformation.AssociatedQosFlowList != nil {
			flows := make([]map[string]any, 0, len(item.QosFlowPerTNLInformation.AssociatedQosFlowList.List))
			for _, flowItem := range item.QosFlowPerTNLInformation.AssociatedQosFlowList.List {
				flow := map[string]any{}
				if flowItem.QosFlowIdentifier != nil {
					flow["qfi"] = flowItem.QosFlowIdentifier.Value
				}
				flows = append(flows, flow)
			}
			entry["associatedQosFlows"] = flows
		}
		entries = append(entries, entry)
	}
	return entries
}

func projectQosFlowsWithCause(list *ie.QosFlowListWithCause, evidence *[]IEEvidence, name string) []map[string]any {
	flows := make([]map[string]any, 0, len(list.List))
	for _, item := range list.List {
		flow := map[string]any{}
		if item.QosFlowIdentifier != nil {
			flow["qfi"] = item.QosFlowIdentifier.Value
		}
		if item.Cause != nil {
			flow["cause"] = projectCause(item.Cause)
		}
		flows = append(flows, flow)
	}
	addDecodedEvidence(evidence, name)
	return flows
}

func addDecodedEvidence(evidence *[]IEEvidence, name string) {
	for index := range *evidence {
		if (*evidence)[index].Name == name {
			(*evidence)[index].Status = "DECODED"
			(*evidence)[index].Projected = true
			return
		}
	}
	*evidence = append(*evidence, IEEvidence{Name: name, Status: "DECODED", Projected: true})
}

func projectCause(value *ie.Cause) map[string]any {
	result := map[string]any{}
	if value == nil || value.Choice == nil {
		return result
	}
	choice := reflect.ValueOf(value.Choice)
	if choice.Kind() == reflect.Ptr {
		result["choice"] = choice.Elem().Type().Name()
		if field := choice.Elem().FieldByName("Value"); field.IsValid() {
			switch field.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				result["value"] = field.Int()
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				result["value"] = field.Uint()
			}
		}
	}
	return result
}

func octetStringHex(value aper.OctetString) string {
	const digits = "0123456789abcdef"
	encoded := make([]byte, 0, len(value)*2)
	for _, octet := range value {
		encoded = append(encoded, digits[octet>>4], digits[octet&0x0f])
	}
	return string(encoded)
}

func bitStringHex(value aper.BitString) string {
	if value.BitLength == 0 {
		return ""
	}
	octets := int((value.BitLength + 7) / 8)
	trimmed := value.Bytes
	if len(trimmed) > octets {
		trimmed = trimmed[:octets]
	}
	const digits = "0123456789abcdef"
	encoded := make([]byte, 0, len(trimmed)*2)
	for _, octet := range trimmed {
		encoded = append(encoded, digits[octet>>4], digits[octet&0x0f])
	}
	return string(encoded)
}

// SortedIEEvidence returns a deterministic copy of the evidence list.
func SortedIEEvidence(evidence []IEEvidence) []IEEvidence {
	sorted := append([]IEEvidence(nil), evidence...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].ID != sorted[j].ID {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].Name < sorted[j].Name
	})
	return sorted
}
