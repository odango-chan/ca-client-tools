package codec

import (
	"bytes"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/free5gc/nas/ie"
	"github.com/free5gc/nas/message"
)

// NASFamilyResult is the closed outcome of one NAS 5GSM family decode. Raw is
// never retained: the Host keeps the original N1 bytes and the result only
// carries length and qualification evidence.
type NASFamilyResult struct {
	Status          Status
	MessageType     string
	MessageTypeCode int
	Lifecycle       string
	Direction       string
	RawLength       int
	Header          *NASHeader
	Projection      map[string]any
	IEs             []IEEvidence
	Qualification   FamilyQualification
	Diagnostics     []Diagnostic
}

// SupportedNASMessageTypes returns the twelve lifecycle message type names.
func SupportedNASMessageTypes() []string {
	return []string{
		NASMessageTypeEstablishmentRequest, NASMessageTypeEstablishmentAccept, NASMessageTypeEstablishmentReject,
		NASMessageTypeModificationRequest, NASMessageTypeModificationReject, NASMessageTypeModificationCommand,
		NASMessageTypeModificationComplete, NASMessageTypeModificationCmdReject,
		NASMessageTypeReleaseRequest, NASMessageTypeReleaseReject, NASMessageTypeReleaseCommand, NASMessageTypeReleaseComplete,
	}
}

// IsSupportedNASMessageType reports whether code belongs to the lifecycle set.
func IsSupportedNASMessageType(code int) bool {
	_, ok := nasMessageProfiles[code]
	return ok
}

// nasOptionalIE describes the framing of one optional IE so the duplicate scan
// can walk the message without a second decoder.
type nasOptionalIE struct {
	framing string // "TV", "TLV" or "TLV-E"
	size    int    // complete octets for TV
}

type nasMessageFraming struct {
	mandatoryBytes int
	optional       map[int]nasOptionalIE
}

var nasFramingProfiles = map[int]nasMessageFraming{
	NASMessageCodeEstablishmentRequest: {mandatoryBytes: 2, optional: map[int]nasOptionalIE{
		0x90: {framing: "TV", size: 1}, 0xa0: {framing: "TV", size: 1}, 0x28: {framing: "TLV"},
		0x55: {framing: "TV", size: 3}, 0xb0: {framing: "TV", size: 1}, 0x39: {framing: "TLV"},
		0x7b: {framing: "TLV-E"}, 0x66: {framing: "TLV"}, 0x6e: {framing: "TLV"}, 0x6f: {framing: "TLV"},
		0x74: {framing: "TLV-E"}, 0x1f: {framing: "TLV"}, 0x29: {framing: "TLV"}, 0x72: {framing: "TLV-E"},
		0x70: {framing: "TLV-E"}, 0x34: {framing: "TLV"}, 0x35: {framing: "TLV"},
	}},
	NASMessageCodeEstablishmentReject: {mandatoryBytes: 1, optional: map[int]nasOptionalIE{
		0x37: {framing: "TLV"}, 0xf0: {framing: "TV", size: 1}, 0x78: {framing: "TLV-E"},
		0x61: {framing: "TLV"}, 0x7b: {framing: "TLV-E"}, 0x1d: {framing: "TLV"}, 0x72: {framing: "TLV-E"},
	}},
	NASMessageCodeModificationRequest: {mandatoryBytes: 0, optional: map[int]nasOptionalIE{
		0x28: {framing: "TLV"}, 0x59: {framing: "TV", size: 2}, 0x55: {framing: "TV", size: 3},
		0xb0: {framing: "TV", size: 1}, 0x13: {framing: "TV", size: 3}, 0x7a: {framing: "TLV-E"},
		0x79: {framing: "TLV-E"}, 0x75: {framing: "TLV-E"}, 0x7b: {framing: "TLV-E"}, 0x74: {framing: "TLV-E"},
		0x66: {framing: "TLV"}, 0x1f: {framing: "TLV"}, 0x70: {framing: "TLV-E"}, 0x72: {framing: "TLV-E"},
	}},
	NASMessageCodeModificationReject: {mandatoryBytes: 1, optional: map[int]nasOptionalIE{
		0x37: {framing: "TLV"}, 0x61: {framing: "TLV"}, 0x7b: {framing: "TLV-E"}, 0x1d: {framing: "TLV"},
	}},
	NASMessageCodeModificationCommand: {mandatoryBytes: 0, optional: map[int]nasOptionalIE{
		0x59: {framing: "TV", size: 2}, 0x2a: {framing: "TLV"}, 0x56: {framing: "TV", size: 2},
		0x80: {framing: "TV", size: 1}, 0x7a: {framing: "TLV-E"}, 0x75: {framing: "TLV-E"},
		0x79: {framing: "TLV-E"}, 0x7b: {framing: "TLV-E"}, 0x77: {framing: "TLV-E"}, 0x66: {framing: "TLV"},
		0x74: {framing: "TLV-E"}, 0x1e: {framing: "TLV"}, 0x1f: {framing: "TLV"}, 0x71: {framing: "TLV-E"},
		0x72: {framing: "TLV-E"},
	}},
	NASMessageCodeModificationComplete: {mandatoryBytes: 0, optional: map[int]nasOptionalIE{
		0x7b: {framing: "TLV-E"}, 0x74: {framing: "TLV-E"},
	}},
	NASMessageCodeModificationCmdReject: {mandatoryBytes: 1, optional: map[int]nasOptionalIE{
		0x7b: {framing: "TLV-E"},
	}},
	NASMessageCodeReleaseRequest: {mandatoryBytes: 0, optional: map[int]nasOptionalIE{
		0x59: {framing: "TV", size: 2}, 0x7b: {framing: "TLV-E"},
	}},
	NASMessageCodeReleaseReject: {mandatoryBytes: 1, optional: map[int]nasOptionalIE{
		0x7b: {framing: "TLV-E"},
	}},
	NASMessageCodeReleaseCommand: {mandatoryBytes: 1, optional: map[int]nasOptionalIE{
		0x37: {framing: "TLV"}, 0x78: {framing: "TLV-E"}, 0x61: {framing: "TLV"}, 0x7b: {framing: "TLV-E"},
		0xd0: {framing: "TV", size: 1}, 0x72: {framing: "TLV-E"},
	}},
	NASMessageCodeReleaseComplete: {mandatoryBytes: 0, optional: map[int]nasOptionalIE{
		0x59: {framing: "TV", size: 2}, 0x7b: {framing: "TLV-E"},
	}},
}

var unknownIEIPattern = regexp.MustCompile(`unknown iei\[(\d+)\]`)

// DecodeNAS5GSM decodes exactly one NAS 5GSM PDU Session lifecycle message
// through the pinned Free5GC NAS module. Unknown message types, unknown IEs,
// truncated input and unsupported extensions return explicit closed outcomes.
func DecodeNAS5GSM(input []byte) NASFamilyResult {
	raw := append([]byte(nil), input...)
	result := NASFamilyResult{
		Status:        StatusInvalid,
		MessageType:   NASMessageTypeUnknown,
		RawLength:     len(raw),
		Projection:    map[string]any{},
		IEs:           []IEEvidence{},
		Qualification: newFamilyQualification(len(raw) * 8),
	}
	result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagRawBytesPreserved, "raw_bytes_preserved"))

	if len(raw) < nasHeaderLen {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}
	if raw[0] != nasEPD5GSM {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASHeaderInvalid, "nas_header_invalid"))
		return result
	}
	psi, pti := int(raw[1]), int(raw[2])
	if psi < nasPSIMin || psi > nasPSIMax || pti > nasPTIMax {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASHeaderInvalid, "nas_header_invalid"))
		return result
	}
	result.Header = &NASHeader{ExtendedProtocolDiscriminator: nasEPD5GSM, PDUSessionIdentity: psi, ProcedureTransactionIdentity: pti}
	result.Qualification.StructuralParse = true
	result.Qualification.ConsumedBits = 32

	code := int(raw[3])
	result.MessageTypeCode = code
	profile, inProfile := nasMessageProfiles[code]
	if !inProfile {
		result.Status = StatusUnsupportedMessage
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagMessageTypeUnknown, "message_type_unknown"))
		return result
	}
	result.MessageType = profile.Name
	result.Lifecycle = profile.Lifecycle
	result.Direction = profile.Direction

	// A duplicate IEI is a framing fact that can be proven before the upstream
	// decoder applies last-wins semantics. It is reported explicitly rather than
	// downgraded to a generic round-trip mismatch.
	if iei, duplicate := scanDuplicateIEI(code, raw); duplicate {
		result.Status = StatusDuplicateIE
		result.Diagnostics = append(result.Diagnostics, familyDiagnosticIEI(DiagNASDuplicateIE, "nas_duplicate_iei", iei, nasHeaderLen))
		return result
	}

	msg, err := message.ParseGSM(append([]byte(nil), raw...))
	if err != nil {
		var nasErr *message.Error
		if errors.As(err, &nasErr) && len(nasErr.IEToDoList) > 0 && msg != nil {
			result.Status = StatusPartial
			result.Qualification.Complete = false
			result.Qualification.StructuralParse = true
			result.Qualification.ProjectionValid = true
			result.Qualification.ConsumedBits = result.Qualification.TotalBits
			result.Qualification.IEToDo = toInts(nasErr.IEToDoList)
			result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASIEToDo, "nas_ie_todo"))
			result.Projection, result.IEs = nasProjection(code, msg)
			return result
		}
		if match := unknownIEIPattern.FindStringSubmatch(err.Error()); match != nil {
			iei := atoiSafe(match[1])
			result.Status = StatusUnsupportedIE
			result.Diagnostics = append(result.Diagnostics, familyDiagnosticIEI(DiagNASUnknownIEI, "nas_unknown_iei", iei, nasHeaderLen))
			return result
		}
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}
	if msg == nil {
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}

	result.Projection, result.IEs = nasProjection(code, msg)

	encoded, marshalErr := msg.MarshalBinary()
	verified := marshalErr == nil && bytes.Equal(encoded, raw)
	result.Qualification.ReencodeEligible = marshalErr == nil
	result.Qualification.ReencodeVerified = verified
	result.Qualification.ConsumedBits = result.Qualification.TotalBits

	// projectionValid is a real semantic check, not a hardcoded flag: it holds
	// only when every present IE is covered by the typed projection.
	projectionValid := true
	unprojected := false
	for _, evidence := range result.IEs {
		if evidence.Status == "UNPROJECTED" {
			unprojected = true
		}
		if evidence.Status != "DECODED" {
			projectionValid = false
		}
	}
	result.Qualification.ProjectionValid = projectionValid

	// A Requested QoS that carried a 5QI parameter has no authorized meaning and
	// no independent evidence; it stays decodable but cannot be qualified.
	unauthorizedRequestedFiveQI := false
	if flag, ok := result.Projection["requestedQosHasUnauthorizedFiveQi"].(bool); ok && flag {
		unauthorizedRequestedFiveQI = true
	}

	switch {
	case !verified:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASRoundTripMismatch, "nas_round_trip_mismatch"))
	case unprojected:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASUnprojectedIE, "nas_unprojected_ie"))
	case unauthorizedRequestedFiveQI:
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASMessageOutOfSet, "nas_message_out_of_evidence_set"))
	case !NASQualifiedMessageType(code):
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASMessageOutOfSet, "nas_message_out_of_evidence_set"))
	case !nasInputWithinEvidence(code, result.IEs):
		result.Status = StatusNotQualified
		result.Diagnostics = append(result.Diagnostics, familyDiagnostic(DiagNASMessageOutOfSet, "nas_message_out_of_evidence_set"))
	default:
		result.Status = StatusSuccess
		result.Qualification.Complete = true
		result.Qualification.ProjectionValid = true
		result.Qualification.Qualified = true
	}
	if result.Status != StatusSuccess {
		result.Qualification.Qualified = false
	}
	return result
}

// DecodeNAS5GSMFacade is the Provider-facing entry point. Caller misuse is an
// error; protocol outcomes are returned as a closed result.
func DecodeNAS5GSMFacade(input []byte) (NASFamilyResult, error) {
	if len(input) == 0 {
		return NASFamilyResult{}, &EncodeError{Code: "CODEC_EMPTY_INPUT", Message: "empty NAS input"}
	}
	return DecodeNAS5GSM(input), nil
}

// scanDuplicateIEI walks the optional IE framing of one message profile. It is
// not a decoder: it only proves that no IEI appears twice. An unknown IEI or a
// framing mismatch aborts the scan silently because the upstream decoder is the
// authority on structural validity.
func scanDuplicateIEI(code int, raw []byte) (int, bool) {
	framing, ok := nasFramingProfiles[code]
	if !ok {
		return 0, false
	}
	offset := nasHeaderLen + framing.mandatoryBytes
	if offset > len(raw) {
		return 0, false
	}
	seen := make(map[int]bool)
	for offset < len(raw) {
		ieiByte := int(raw[offset])
		offset++
		iei := ieiByte
		if ieiByte >= 0x80 {
			iei = ieiByte & 0xf0
		}
		meta, known := framing.optional[iei]
		if !known {
			return 0, false
		}
		if seen[iei] {
			return iei, true
		}
		seen[iei] = true
		switch meta.framing {
		case "TV":
			offset += meta.size - 1
		case "TLV":
			if offset >= len(raw) {
				return 0, false
			}
			offset += 1 + int(raw[offset])
		case "TLV-E":
			if offset+2 > len(raw) {
				return 0, false
			}
			offset += 2 + int(raw[offset])<<8 + int(raw[offset+1])
		default:
			return 0, false
		}
		if offset > len(raw) {
			return 0, false
		}
	}
	return 0, false
}

func atoiSafe(value string) int {
	result := 0
	for _, character := range value {
		if character < '0' || character > '9' {
			return result
		}
		result = result*10 + int(character-'0')
	}
	return result
}

// nasProjection builds the typed projection and the per-IE evidence of one
// decoded message. Names are the pinned Free5GC Go field identities.
func nasProjection(code int, msg message.GSMMessage) (map[string]any, []IEEvidence) {
	projection := map[string]any{}
	projected := map[string]bool{}
	switch value := msg.(type) {
	case *message.PDUSessEstReq:
		addIntegrityProtection(projection, projected, "IntegrityProtectionMaxDataRate", value.IntegrityProtectionMaxDataRate)
		if value.PDUSessType != nil {
			projection["pduSessionType"] = int(value.PDUSessType.Value)
			projected["PDUSessType"] = true
		}
		if value.SSCMode != nil {
			projection["sscMode"] = int(value.SSCMode.Mode)
			projected["SSCMode"] = true
		}
		if value.Capability5GSM != nil {
			projection["capability5GSM"] = map[string]any{
				"tpmic": value.Capability5GSM.TPMIC, "atsss": int(value.Capability5GSM.ATSSSST),
				"epts1": value.Capability5GSM.EPTS1, "mh6pdu": value.Capability5GSM.MH6PDU,
				"rqos": value.Capability5GSM.Rqos, "apmqf": value.Capability5GSM.APMQF,
			}
			projected["Capability5GSM"] = true
		}
		if value.MaxNumOfSupportedPktFilters != nil {
			projection["maxSupportedPacketFilters"] = int(value.MaxNumOfSupportedPktFilters.MaxNumOfSupportedPktFilters)
			projected["MaxNumOfSupportedPktFilters"] = true
		}
		if value.AlwaysonPDUSessReq != nil {
			projection["alwaysOnRequested"] = value.AlwaysonPDUSessReq.APSR
			projected["AlwaysonPDUSessReq"] = true
		}
	case *message.PDUSessEstAccept:
		projection["pduSessionType"] = int(value.SelectedPDUSessType.Value)
		projection["sscMode"] = int(value.SelectedSSCMode.Mode)
		projected["SelectedPDUSessType"] = true
		projected["SelectedSSCMode"] = true
		addSessionAMBR(projection, projected, "SessAMBR", value.SessAMBR)
		addQosRules(projection, projected, "AuthoQosRules", value.AuthoQosRules)
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addPDUAddress(projection, projected, "PDUAddr", value.PDUAddr)
		addAuthorizedQosFlows(projection, projected, "AuthoQosFlowDescs", value.AuthoQosFlowDescs)
		addDNN(projection, projected, "DNN", value.DNN)
		addSNSSAI(projection, projected, "SNSSAI", value.SNSSAI)
		if value.AlwaysonPDUSessInd != nil {
			projection["alwaysOnIndication"] = value.AlwaysonPDUSessInd.APSI
			projected["AlwaysonPDUSessInd"] = true
		}
		addGPRSTimer(projection, projected, "RQTimerValue", value.RQTimerValue)
	case *message.PDUSessEstRej:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addBackoffTimer(projection, projected, "BackoffTimerValue", value.BackoffTimerValue)
		addAllowedSSCMode(projection, projected, "AllowedSSCMode", value.AllowedSSCMode)
	case *message.PDUSessModReq:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addRequestedQosFlows(projection, projected, "ReqQosFlowDescs", value.ReqQosFlowDescs)
		addQosRules(projection, projected, "ReqQosRules", value.ReqQosRules)
		if value.Capability5GSM != nil {
			projection["capability5GSM"] = map[string]any{
				"tpmic": value.Capability5GSM.TPMIC, "atsss": int(value.Capability5GSM.ATSSSST),
			}
			projected["Capability5GSM"] = true
		}
		addIntegrityProtection(projection, projected, "IntegrityProtectionMaxDataRate", value.IntegrityProtectionMaxDataRate)
	case *message.PDUSessModRej:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addBackoffTimer(projection, projected, "BackoffTimerValue", value.BackoffTimerValue)
	case *message.PDUSessModCmd:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addSessionAMBR(projection, projected, "SessAMBR", value.SessAMBR)
		addQosRules(projection, projected, "AuthoQosRules", value.AuthoQosRules)
		addAuthorizedQosFlows(projection, projected, "AuthoQosFlowDescs", value.AuthoQosFlowDescs)
		if value.AlwaysonPDUSessInd != nil {
			projection["alwaysOnIndication"] = value.AlwaysonPDUSessInd.APSI
			projected["AlwaysonPDUSessInd"] = true
		}
		addGPRSTimer(projection, projected, "RQTimerValue", value.RQTimerValue)
	case *message.PDUSessModComplete:
	case *message.PDUSessModCmdRej:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
	case *message.PDUSessRelReq:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
	case *message.PDUSessRelRej:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
	case *message.PDUSessRelCmd:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
		addBackoffTimer(projection, projected, "BackoffTimerValue", value.BackoffTimerValue)
		if value.AccessType != nil {
			projection["accessType"] = int(value.AccessType.Value)
			projected["AccessType"] = true
		}
	case *message.PDUSessRelComplete:
		addCause5GSM(projection, projected, "Cause5GSM", value.Cause5GSM)
	}
	return projection, nasIEEvidence(msg, projected)
}

// nasIEEvidence lists every present IE of the decoded struct and marks whether
// the typed projection covers it.
func nasIEEvidence(msg message.GSMMessage, projected map[string]bool) []IEEvidence {
	evidence := []IEEvidence{}
	value := reflect.ValueOf(msg)
	if value.Kind() == reflect.Ptr {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return evidence
	}
	for index := 0; index < value.NumField(); index++ {
		field := value.Field(index)
		name := value.Type().Field(index).Name
		switch name {
		case "PDUSessId", "PTI":
			continue
		}
		if field.Kind() != reflect.Ptr || field.IsNil() {
			continue
		}
		covered := projected[name]
		status := "UNPROJECTED"
		if covered {
			status = "DECODED"
		}
		evidence = append(evidence, IEEvidence{Name: name, Status: status, Projected: covered})
	}
	return evidence
}

func addIntegrityProtection(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["integrityProtectionMaxDataRate"] = map[string]any{
		"uplink":   uint64(fields.FieldByName("Uplink").Uint()),
		"downlink": uint64(fields.FieldByName("Downlink").Uint()),
	}
	projected[name] = true
}

func addCause5GSM(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	cause, ok := value.(*ie.Cause5GSM)
	if !ok || cause == nil {
		return
	}
	projection["cause5gsm"] = int(cause.Value)
	projected[name] = true
}

func addBackoffTimer(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["backoffTimer"] = map[string]any{
		"unit":  uint64(fields.FieldByName("Unit").Uint()),
		"value": uint64(fields.FieldByName("Value").Uint()),
	}
	projected[name] = true
}

func addAllowedSSCMode(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["allowedSSCMode"] = map[string]any{
		"ssc1": uint64(fields.FieldByName("SSC1").Uint()),
		"ssc2": uint64(fields.FieldByName("SSC2").Uint()),
		"ssc3": uint64(fields.FieldByName("SSC3").Uint()),
	}
	projected[name] = true
}

func addSessionAMBR(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["sessionAmbr"] = map[string]any{
		"downlinkUnit":  uint64(fields.FieldByName("UnitDownlink").Uint()),
		"downlinkValue": uint64(fields.FieldByName("ValueDownlink").Uint()),
		"uplinkUnit":    uint64(fields.FieldByName("UnitUplink").Uint()),
		"uplinkValue":   uint64(fields.FieldByName("ValueUplink").Uint()),
	}
	projected[name] = true
}

func addGPRSTimer(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["rqTimer"] = map[string]any{
		"unit":  uint64(fields.FieldByName("Unit").Uint()),
		"value": uint64(fields.FieldByName("TimerValue").Uint()),
	}
	projected[name] = true
}

func addPDUAddress(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	address := map[string]any{}
	if ipv4 := fields.FieldByName("IPv4"); ipv4.IsValid() && ipv4.Len() > 0 {
		address["ipv4"] = hexBytes(ipv4.Bytes())
	}
	if ipv6 := fields.FieldByName("IPv6IfId"); ipv6.IsValid() && ipv6.Len() > 0 {
		address["ipv6InterfaceId"] = hexBytes(ipv6.Bytes())
	}
	projection["pduAddress"] = address
	projected[name] = true
}

func addDNN(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	projection["dnn"] = fields.Elem().FieldByName("Value").String()
	projected[name] = true
}

func addSNSSAI(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	fields = fields.Elem()
	projection["snssai"] = map[string]any{
		"sst": uint64(fields.FieldByName("SST").Uint()),
		"sd":  fields.FieldByName("SD").String(),
	}
	projected[name] = true
}

func addQosRules(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	rules := fields.Elem().FieldByName("Rules")
	rulesProjection := make([]map[string]any, 0, rules.Len())
	for index := 0; index < rules.Len(); index++ {
		rule := rules.Index(index)
		rulesProjection = append(rulesProjection, map[string]any{
			"ruleId":     uint64(rule.FieldByName("RuleId").Uint()),
			"operation":  uint64(rule.FieldByName("OpCode").Uint()),
			"precedence": uint64(rule.FieldByName("Precedence").Uint()),
			"qfi":        uint64(rule.FieldByName("QFI").Uint()),
			"isDefault":  rule.FieldByName("IsDefaultDQR").Bool(),
		})
	}
	projection["qosRules"] = rulesProjection
	projected[name] = true
}

// nasBitRateUnits maps the pinned decoder's unit suffixes to bits per second.
var nasBitRateUnits = map[string]uint64{
	"Kbps": 1_000,
	"Mbps": 1_000_000,
	"Gbps": 1_000_000_000,
	"Tbps": 1_000_000_000_000,
	"Pbps": 1_000_000_000_000_000,
}

// nasBitRateBps normalizes one pinned-decoder bit-rate string ("200 Kbps") to
// bits per second. An unparseable value is omitted rather than guessed.
func nasBitRateBps(raw string) (uint64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	parts := strings.Fields(raw)
	if len(parts) != 2 {
		return 0, false
	}
	value, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		return 0, false
	}
	unit, ok := nasBitRateUnits[parts[1]]
	if !ok {
		return 0, false
	}
	return value * unit, true
}

func addBitRateBps(flow map[string]any, key, raw string) {
	if bps, ok := nasBitRateBps(raw); ok {
		flow[key] = bps
	}
}

// nasQosFlowRates adds GFBR/MFBR in bits per second. Absent parameters are
// omitted, never zero-filled.
func nasQosFlowRates(flow map[string]any, desc reflect.Value) {
	addBitRateBps(flow, "gfbrUplinkBps", desc.FieldByName("GFBRUplink").String())
	addBitRateBps(flow, "gfbrDownlinkBps", desc.FieldByName("GFBRDownlink").String())
	addBitRateBps(flow, "mfbrUplinkBps", desc.FieldByName("MFBRUplink").String())
	addBitRateBps(flow, "mfbrDownlinkBps", desc.FieldByName("MFBRDownlink").String())
}

// addRequestedQosFlows projects the Requested QoS of a 0xC9 PDU Session
// Modification Request.
//
// A Requested QoS carries no authorization: it must never publish a fiveQi
// value. If the peer nevertheless supplied a 5QI parameter, the raw value is
// preserved under an explicitly non-authorized key and the message is reported
// as not qualified; it is neither silently dropped nor re-labelled as an
// authorized 5QI.
func addRequestedQosFlows(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	descs := fields.Elem().FieldByName("Descs")
	flows := make([]map[string]any, 0, descs.Len())
	unauthorizedFiveQI := false
	for index := 0; index < descs.Len(); index++ {
		desc := descs.Index(index)
		flow := map[string]any{
			"qfi":       uint64(desc.FieldByName("QFI").Uint()),
			"operation": uint64(desc.FieldByName("OpCode").Uint()),
		}
		if fiveQI := uint64(desc.FieldByName("FiveQI").Uint()); fiveQI != 0 {
			flow["fiveQiWithoutAuthorization"] = fiveQI
			unauthorizedFiveQI = true
		}
		nasQosFlowRates(flow, desc)
		flows = append(flows, flow)
	}
	projection["requestedQosFlows"] = flows
	if unauthorizedFiveQI {
		projection["requestedQosHasUnauthorizedFiveQi"] = true
	}
	projected[name] = true
}

// addAuthorizedQosFlows projects the Authorized QoS of a 0xC2 Establishment
// Accept or a 0xCB Modification Command. An authorized flow carries QFI,
// operation, authorized 5QI and GFBR/MFBR.
func addAuthorizedQosFlows(projection map[string]any, projected map[string]bool, name string, value any) {
	if value == nil {
		return
	}
	fields := reflect.ValueOf(value)
	if fields.Kind() != reflect.Ptr || fields.IsNil() {
		return
	}
	descs := fields.Elem().FieldByName("Descs")
	flows := make([]map[string]any, 0, descs.Len())
	for index := 0; index < descs.Len(); index++ {
		desc := descs.Index(index)
		flow := map[string]any{
			"qfi":       uint64(desc.FieldByName("QFI").Uint()),
			"operation": uint64(desc.FieldByName("OpCode").Uint()),
			"fiveQi":    uint64(desc.FieldByName("FiveQI").Uint()),
		}
		nasQosFlowRates(flow, desc)
		flows = append(flows, flow)
	}
	projection["authorizedQosFlows"] = flows
	projected[name] = true
}

func hexBytes(value []byte) string {
	const digits = "0123456789abcdef"
	encoded := make([]byte, 0, len(value)*2)
	for _, octet := range value {
		encoded = append(encoded, digits[octet>>4], digits[octet&0x0f])
	}
	return string(encoded)
}
