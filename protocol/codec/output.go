package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Output is the closed public READ Observation defined by
// schemas/codec/nas-pdu-session-release-request-output.schema.json.
type Output struct {
	Protocol        string         `json:"protocol"`
	Status          string         `json:"status"`
	MessageType     string         `json:"messageType"`
	MessageTypeCode int            `json:"messageTypeCode"`
	RawLength       int            `json:"rawLength"`
	Header          *OutputHeader  `json:"header,omitempty"`
	Message         *OutputMessage `json:"message,omitempty"`
	Qualification   Qualification  `json:"qualification"`
	Diagnostics     []Diagnostic   `json:"diagnostics"`
}

// OutputHeader is the accepted 5GSM header.
type OutputHeader struct {
	ExtendedProtocolDiscriminator int `json:"extendedProtocolDiscriminator"`
	PDUSessionIdentity            int `json:"pduSessionIdentity"`
	ProcedureTransactionIdentity  int `json:"procedureTransactionIdentity"`
}

// OutputMessage is the frozen first-batch projection. It is always the empty
// closed object: optional IEs are not first-batch fields.
type OutputMessage struct{}

// Qualification carries the structural and round-trip evidence flags.
type Qualification struct {
	Complete         bool  `json:"complete"`
	Qualified        bool  `json:"qualified"`
	RawPreserved     bool  `json:"rawPreserved"`
	StructuralParse  bool  `json:"structuralParse"`
	ProjectionValid  bool  `json:"projectionValid"`
	ReencodeEligible bool  `json:"reencodeEligible"`
	ReencodeVerified bool  `json:"reencodeVerified"`
	ConsumedBits     int   `json:"consumedBits"`
	TotalBits        int   `json:"totalBits"`
	IEToDo           []int `json:"ieToDo"`
}

// RenderOutput maps one facade result onto the normative public Schema. It
// never returns raw bytes and never synthesizes an IE projection.
func RenderOutput(result DecodeResult) Output {
	output := Output{
		Protocol:        "NAS",
		Status:          string(result.Status),
		MessageType:     result.MessageType,
		MessageTypeCode: result.MessageTypeCode,
		RawLength:       result.RawLength,
		Qualification: Qualification{
			Complete:         result.Complete,
			Qualified:        result.Qualified,
			RawPreserved:     true,
			StructuralParse:  result.StructuralParse,
			ProjectionValid:  result.ProjectionValid,
			ReencodeEligible: result.ReencodeEligible,
			ReencodeVerified: result.ReencodeVerified,
			ConsumedBits:     result.ConsumedBits,
			TotalBits:        result.TotalBits,
			IEToDo:           append([]int{}, result.IEToDo...),
		},
		Diagnostics: append([]Diagnostic{}, result.Diagnostics...),
	}
	if result.Status == StatusInvalid {
		// INVALID has no accepted header and no message.
		output.MessageType = MessageTypeUnknown
		output.MessageTypeCode = 0
		output.Qualification.ConsumedBits = 0
		return output
	}
	if result.Header != nil {
		output.Header = &OutputHeader{
			ExtendedProtocolDiscriminator: result.Header.ExtendedProtocolDiscriminator,
			PDUSessionIdentity:            result.Header.PDUSessionIdentity,
			ProcedureTransactionIdentity:  result.Header.ProcedureTransactionIdentity,
		}
	}
	switch result.Status {
	case StatusSuccess, StatusPartial, StatusNotQualified:
		output.Message = &OutputMessage{}
	}
	return output
}

// MarshalOutput returns the deterministic canonical JSON of one observation.
func MarshalOutput(output Output) ([]byte, error) {
	encoded, err := json.Marshal(output)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

// CheckSchema validates the JSON Schema 2020-12 structure exported by the
// Package. Cross-field producer invariants are checked separately by
// CheckInvariants.
func CheckSchema(raw []byte) error {
	parsed, err := parseOutput(raw)
	if err != nil {
		return err
	}
	return parsed.checkSchema()
}

// CheckInvariants validates the frozen Producer invariants that standard JSON
// Schema cannot express.
func CheckInvariants(raw []byte) error {
	parsed, err := parseOutput(raw)
	if err != nil {
		return err
	}
	// The normative fixture set treats every Schema-invalid instance as also
	// invariant-invalid; only cross-field cases are Schema-valid but fail the
	// Producer invariants.
	if err := parsed.checkSchema(); err != nil {
		return err
	}
	return parsed.checkInvariants()
}

type parsedOutput struct {
	instance map[string]any

	protocol        string
	status          string
	messageType     string
	messageTypeCode int64
	rawLength       int64
	header          map[string]any
	headerPresent   bool
	messagePresent  bool
	qualification   map[string]any
	diagnostics     []any
}

func parseOutput(raw []byte) (*parsedOutput, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var instance any
	if err := decoder.Decode(&instance); err != nil {
		return nil, fmt.Errorf("output JSON is invalid: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("output JSON must contain exactly one value")
	}
	object, ok := instance.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("output must be a JSON object")
	}
	parsed := &parsedOutput{instance: object}
	if value, ok := object["protocol"].(string); ok {
		parsed.protocol = value
	}
	if value, ok := object["status"].(string); ok {
		parsed.status = value
	}
	if value, ok := object["messageType"].(string); ok {
		parsed.messageType = value
	}
	parsed.messageTypeCode, _ = integerField(object, "messageTypeCode")
	parsed.rawLength, _ = integerField(object, "rawLength")
	if header, ok := object["header"].(map[string]any); ok {
		parsed.header = header
		parsed.headerPresent = true
	} else if _, present := object["header"]; present {
		parsed.headerPresent = true
	}
	if _, present := object["message"]; present {
		parsed.messagePresent = true
	}
	if qualification, ok := object["qualification"].(map[string]any); ok {
		parsed.qualification = qualification
	}
	if diagnostics, ok := object["diagnostics"].([]any); ok {
		parsed.diagnostics = diagnostics
	} else if _, present := object["diagnostics"]; present {
		parsed.diagnostics = []any{}
	}
	return parsed, nil
}

func (o *parsedOutput) checkSchema() error {
	if err := exactKeys(o.instance, "protocol", "status", "messageType", "messageTypeCode",
		"rawLength", "header", "message", "qualification", "diagnostics"); err != nil {
		return err
	}
	if o.protocol != "NAS" {
		return fmt.Errorf("protocol must be NAS")
	}
	switch o.status {
	case "SUCCESS", "PARTIAL", "UNSUPPORTED_MESSAGE", "UNSUPPORTED_IE", "DUPLICATE_IE", "INVALID", "NOT_QUALIFIED":
	default:
		return fmt.Errorf("status is not in the closed enum")
	}
	switch o.messageType {
	case MessageTypeReleaseRequest, MessageTypeReleaseComplete, MessageTypeUnknown:
	default:
		return fmt.Errorf("messageType is not in the closed enum")
	}
	if value, ok := integerField(o.instance, "messageTypeCode"); !ok || value < 0 || value > 255 {
		return fmt.Errorf("messageTypeCode must be an integer in [0,255]")
	}
	if value, ok := integerField(o.instance, "rawLength"); !ok || value < 0 {
		return fmt.Errorf("rawLength must be a non-negative integer")
	}
	if o.headerPresent {
		if o.header == nil {
			return fmt.Errorf("header must be an object")
		}
		if err := exactKeys(o.header, "extendedProtocolDiscriminator", "pduSessionIdentity", "procedureTransactionIdentity"); err != nil {
			return err
		}
		if value, ok := integerField(o.header, "extendedProtocolDiscriminator"); !ok || value != 46 {
			return fmt.Errorf("extendedProtocolDiscriminator must be 46")
		}
		if value, ok := integerField(o.header, "pduSessionIdentity"); !ok || value < 1 || value > 15 {
			return fmt.Errorf("pduSessionIdentity must be in [1,15]")
		}
		if value, ok := integerField(o.header, "procedureTransactionIdentity"); !ok || value < 0 || value > 254 {
			return fmt.Errorf("procedureTransactionIdentity must be in [0,254]")
		}
	}
	if o.messagePresent {
		message, ok := o.instance["message"].(map[string]any)
		if !ok {
			return fmt.Errorf("message must be an object")
		}
		if len(message) != 0 {
			return fmt.Errorf("message must be the empty closed object")
		}
	}
	if err := o.checkQualificationSchema(); err != nil {
		return err
	}
	if err := o.checkDiagnosticsSchema(); err != nil {
		return err
	}
	return o.checkStatusSchema()
}

func (o *parsedOutput) checkQualificationSchema() error {
	q := o.qualification
	if q == nil {
		return fmt.Errorf("qualification must be an object")
	}
	if err := exactKeys(q, "complete", "qualified", "rawPreserved", "structuralParse", "projectionValid",
		"reencodeEligible", "reencodeVerified", "consumedBits", "totalBits", "ieToDo"); err != nil {
		return err
	}
	for _, name := range []string{"complete", "qualified", "rawPreserved", "structuralParse",
		"projectionValid", "reencodeEligible", "reencodeVerified"} {
		if _, ok := q[name].(bool); !ok {
			return fmt.Errorf("qualification.%s must be a boolean", name)
		}
	}
	if rawPreserved, _ := q["rawPreserved"].(bool); !rawPreserved {
		return fmt.Errorf("qualification.rawPreserved must be true")
	}
	if value, ok := integerField(q, "consumedBits"); !ok || value < 0 {
		return fmt.Errorf("qualification.consumedBits must be a non-negative integer")
	}
	if value, ok := integerField(q, "totalBits"); !ok || value < 0 {
		return fmt.Errorf("qualification.totalBits must be a non-negative integer")
	}
	ieToDo, ok := q["ieToDo"].([]any)
	if !ok {
		return fmt.Errorf("qualification.ieToDo must be an array")
	}
	seen := make(map[int64]bool, len(ieToDo))
	for _, entry := range ieToDo {
		number, ok := entry.(json.Number)
		if !ok {
			return fmt.Errorf("qualification.ieToDo entries must be integers")
		}
		value, err := number.Int64()
		if err != nil || value < 0 || value > 255 {
			return fmt.Errorf("qualification.ieToDo entries must be integers in [0,255]")
		}
		if seen[value] {
			return fmt.Errorf("qualification.ieToDo entries must be unique")
		}
		seen[value] = true
	}
	if verified, _ := q["reencodeVerified"].(bool); verified {
		if eligible, _ := q["reencodeEligible"].(bool); !eligible {
			return fmt.Errorf("reencodeVerified implies reencodeEligible")
		}
	}
	return nil
}

func (o *parsedOutput) checkDiagnosticsSchema() error {
	if len(o.diagnostics) < 1 {
		return fmt.Errorf("diagnostics must contain at least one item")
	}
	for _, entry := range o.diagnostics {
		item, ok := entry.(map[string]any)
		if !ok {
			return fmt.Errorf("diagnostics entries must be objects")
		}
		if err := exactKeys(item, "code", "message", "iei", "offset"); err != nil {
			return err
		}
		code, ok := item["code"].(string)
		if !ok {
			return fmt.Errorf("diagnostics.code must be a string")
		}
		switch code {
		case DiagNASHeaderInvalid, DiagNASLengthInvalid, DiagMessageTypeUnknown, DiagMessageTypeOutOfScope,
			DiagNASUnknownIEI, DiagNASDuplicateIEI, DiagNASIEToDo, DiagNASNotQualified,
			DiagNASRoundTripMismatch, DiagRawBytesPreserved:
		default:
			return fmt.Errorf("diagnostics.code is not in the closed enum")
		}
		message, ok := item["message"].(string)
		if !ok || message == "" {
			return fmt.Errorf("diagnostics.message must be a non-empty string")
		}
		if _, present := item["iei"]; present {
			if value, ok := integerField(item, "iei"); !ok || value < 0 || value > 255 {
				return fmt.Errorf("diagnostics.iei must be an integer in [0,255]")
			}
		}
		if _, present := item["offset"]; present {
			if value, ok := integerField(item, "offset"); !ok || value < 0 {
				return fmt.Errorf("diagnostics.offset must be a non-negative integer")
			}
		}
	}
	if o.diagnosticCodes()[DiagRawBytesPreserved] != 1 {
		return fmt.Errorf("diagnostics must contain exactly one RAW_BYTES_PRESERVED")
	}
	return nil
}

func (o *parsedOutput) checkStatusSchema() error {
	q := o.qualification
	complete := booleanField(q, "complete")
	structural := booleanField(q, "structuralParse")
	projection := booleanField(q, "projectionValid")
	eligible := booleanField(q, "reencodeEligible")
	verified := booleanField(q, "reencodeVerified")
	consumed, _ := integerField(q, "consumedBits")
	ieToDoCount := len(arrayField(q, "ieToDo"))
	diagnosticCodes := o.diagnosticCodes()

	switch o.status {
	case "SUCCESS":
		if !o.headerPresent || !o.messagePresent {
			return fmt.Errorf("SUCCESS requires header and message")
		}
		if o.messageType != MessageTypeReleaseRequest || o.messageTypeCode != 209 {
			return fmt.Errorf("SUCCESS requires PDU_SESSION_RELEASE_REQUEST/209")
		}
		if !complete || !booleanField(q, "qualified") || !structural || !projection || !eligible || !verified {
			return fmt.Errorf("SUCCESS requires every qualification flag")
		}
		if consumed < 32 || ieToDoCount != 0 {
			return fmt.Errorf("SUCCESS requires consumedBits >= 32 and empty ieToDo")
		}
		if len(o.diagnostics) != 1 || diagnosticCodes[DiagRawBytesPreserved] != 1 {
			return fmt.Errorf("SUCCESS diagnostics must be exactly RAW_BYTES_PRESERVED")
		}
	case "PARTIAL":
		if !o.headerPresent || !o.messagePresent {
			return fmt.Errorf("PARTIAL requires header and message")
		}
		if o.messageType != MessageTypeReleaseRequest || o.messageTypeCode != 209 {
			return fmt.Errorf("PARTIAL requires PDU_SESSION_RELEASE_REQUEST/209")
		}
		if complete || !structural || consumed < 32 || ieToDoCount < 1 {
			return fmt.Errorf("PARTIAL requires complete=false, structuralParse=true and non-empty ieToDo")
		}
		if len(o.diagnostics) > 2 || diagnosticCodes[DiagNASIEToDo] != 1 {
			return fmt.Errorf("PARTIAL diagnostics must contain NAS_IE_TODO")
		}
		if !onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagNASIEToDo) {
			return fmt.Errorf("PARTIAL diagnostics carry an unrelated code")
		}
	case "UNSUPPORTED_MESSAGE":
		if !o.headerPresent || o.messagePresent {
			return fmt.Errorf("UNSUPPORTED_MESSAGE requires header and forbids message")
		}
		if complete || booleanField(q, "qualified") || !structural || consumed < 32 || ieToDoCount != 0 {
			return fmt.Errorf("UNSUPPORTED_MESSAGE qualification flags are invalid")
		}
		if o.messageType == MessageTypeUnknown {
			if o.messageTypeCode == 209 || o.messageTypeCode == 212 {
				return fmt.Errorf("unknown message type must not use 209 or 212")
			}
			if diagnosticCodes[DiagMessageTypeUnknown] != 1 || diagnosticCodes[DiagMessageTypeOutOfScope] != 0 {
				return fmt.Errorf("unknown message type requires MESSAGE_TYPE_UNKNOWN only")
			}
		} else if o.messageType == MessageTypeReleaseComplete {
			if o.messageTypeCode != 212 {
				return fmt.Errorf("PDU_SESSION_RELEASE_COMPLETE requires 212")
			}
			if diagnosticCodes[DiagMessageTypeOutOfScope] != 1 || diagnosticCodes[DiagMessageTypeUnknown] != 0 {
				return fmt.Errorf("D4 requires MESSAGE_TYPE_OUT_OF_SCOPE only")
			}
		} else {
			return fmt.Errorf("UNSUPPORTED_MESSAGE messageType is invalid")
		}
		if !onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagMessageTypeUnknown, DiagMessageTypeOutOfScope) {
			return fmt.Errorf("UNSUPPORTED_MESSAGE diagnostics carry an unrelated code")
		}
	case "UNSUPPORTED_IE":
		if !o.headerPresent || o.messagePresent || o.messageType != MessageTypeReleaseRequest || o.messageTypeCode != 209 {
			return fmt.Errorf("UNSUPPORTED_IE requires the D1 header and forbids message")
		}
		if complete || booleanField(q, "qualified") || !structural || consumed < 32 || ieToDoCount != 0 {
			return fmt.Errorf("UNSUPPORTED_IE qualification flags are invalid")
		}
		if diagnosticCodes[DiagNASUnknownIEI] != 1 || !onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagNASUnknownIEI) {
			return fmt.Errorf("UNSUPPORTED_IE requires NAS_UNKNOWN_IEI only")
		}
	case "DUPLICATE_IE":
		if !o.headerPresent || o.messagePresent || o.messageType != MessageTypeReleaseRequest || o.messageTypeCode != 209 {
			return fmt.Errorf("DUPLICATE_IE requires the D1 header and forbids message")
		}
		if complete || booleanField(q, "qualified") || !structural || consumed < 32 || ieToDoCount != 0 {
			return fmt.Errorf("DUPLICATE_IE qualification flags are invalid")
		}
		if diagnosticCodes[DiagNASDuplicateIEI] != 1 || !onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagNASDuplicateIEI) {
			return fmt.Errorf("DUPLICATE_IE requires NAS_DUPLICATE_IEI only")
		}
	case "INVALID":
		if o.messageType != MessageTypeUnknown || o.messageTypeCode != 0 {
			return fmt.Errorf("INVALID requires UNKNOWN/0")
		}
		if o.headerPresent || o.messagePresent {
			return fmt.Errorf("INVALID forbids header and message")
		}
		if complete || booleanField(q, "qualified") || structural || projection || eligible || verified || consumed != 0 || ieToDoCount != 0 {
			return fmt.Errorf("INVALID qualification flags are invalid")
		}
		if diagnosticCodes[DiagNASHeaderInvalid]+diagnosticCodes[DiagNASLengthInvalid] != 1 {
			return fmt.Errorf("INVALID requires exactly one header/length diagnostic")
		}
		if len(o.diagnostics) > 2 || diagnosticCodes[DiagRawBytesPreserved] != 1 ||
			!onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagNASHeaderInvalid, DiagNASLengthInvalid) {
			return fmt.Errorf("INVALID diagnostics are invalid")
		}
	case "NOT_QUALIFIED":
		if !o.headerPresent || !o.messagePresent || o.messageType != MessageTypeReleaseRequest || o.messageTypeCode != 209 {
			return fmt.Errorf("NOT_QUALIFIED requires the D1 header and message")
		}
		if booleanField(q, "qualified") || !complete || !structural || consumed < 32 || ieToDoCount != 0 {
			return fmt.Errorf("NOT_QUALIFIED qualification flags are invalid")
		}
		if diagnosticCodes[DiagNASNotQualified]+diagnosticCodes[DiagNASRoundTripMismatch] != 1 {
			return fmt.Errorf("NOT_QUALIFIED requires exactly one qualification diagnostic")
		}
		if len(o.diagnostics) > 2 || diagnosticCodes[DiagRawBytesPreserved] != 1 ||
			!onlyDiagnostics(diagnosticCodes, DiagRawBytesPreserved, DiagNASNotQualified, DiagNASRoundTripMismatch) {
			return fmt.Errorf("NOT_QUALIFIED diagnostics are invalid")
		}
	}
	if o.status != "SUCCESS" && booleanField(q, "qualified") {
		return fmt.Errorf("qualified must be false unless status is SUCCESS")
	}
	return nil
}

func (o *parsedOutput) checkInvariants() error {
	q := o.qualification
	if q == nil {
		return fmt.Errorf("invariant: qualification is required")
	}
	consumed, _ := integerField(q, "consumedBits")
	total, _ := integerField(q, "totalBits")
	rawLength, _ := integerField(o.instance, "rawLength")
	if total != rawLength*8 {
		return fmt.Errorf("invariant: totalBits must equal rawLength*8")
	}
	ieToDo := arrayField(q, "ieToDo")
	switch o.status {
	case "INVALID":
		if consumed != 0 {
			return fmt.Errorf("invariant: INVALID requires consumedBits 0")
		}
		if o.headerPresent || o.messagePresent {
			return fmt.Errorf("invariant: INVALID forbids header and message")
		}
	case "UNSUPPORTED_MESSAGE":
		if consumed != 32 {
			return fmt.Errorf("invariant: UNSUPPORTED_MESSAGE requires consumedBits 32")
		}
	case "UNSUPPORTED_IE", "DUPLICATE_IE":
		if consumed < 32 || consumed >= total {
			return fmt.Errorf("invariant: unsupported/duplicate IE cursor must satisfy 32 <= consumedBits < totalBits")
		}
	case "SUCCESS", "PARTIAL", "NOT_QUALIFIED":
		if consumed != total {
			return fmt.Errorf("invariant: %s requires consumedBits == totalBits", o.status)
		}
	}
	if o.status == "PARTIAL" && len(ieToDo) == 0 {
		return fmt.Errorf("invariant: PARTIAL requires non-empty ieToDo")
	}
	if o.status != "PARTIAL" && len(ieToDo) != 0 {
		return fmt.Errorf("invariant: %s requires empty ieToDo", o.status)
	}
	if o.diagnosticCodes()[DiagRawBytesPreserved] != 1 {
		return fmt.Errorf("invariant: exactly one RAW_BYTES_PRESERVED is required")
	}
	if o.status != "INVALID" && !o.headerPresent {
		return fmt.Errorf("invariant: non-INVALID result requires a header")
	}
	if o.status == "SUCCESS" {
		if !booleanField(q, "complete") || !booleanField(q, "qualified") ||
			!booleanField(q, "projectionValid") || !booleanField(q, "reencodeEligible") ||
			!booleanField(q, "reencodeVerified") || len(ieToDo) != 0 {
			return fmt.Errorf("invariant: SUCCESS requires every qualification flag")
		}
	}
	if o.status != "SUCCESS" && booleanField(q, "qualified") {
		return fmt.Errorf("invariant: qualified must be false unless SUCCESS")
	}
	if booleanField(q, "reencodeVerified") && !booleanField(q, "reencodeEligible") {
		return fmt.Errorf("invariant: reencodeVerified implies reencodeEligible")
	}
	return nil
}

func (o *parsedOutput) diagnosticCodes() map[string]int {
	codes := make(map[string]int, len(o.diagnostics))
	for _, entry := range o.diagnostics {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if code, ok := item["code"].(string); ok {
			codes[code]++
		}
	}
	return codes
}

func onlyDiagnostics(codes map[string]int, allowed ...string) bool {
	allowedSet := make(map[string]bool, len(allowed))
	for _, code := range allowed {
		allowedSet[code] = true
	}
	for code, count := range codes {
		if !allowedSet[code] || count < 0 {
			return false
		}
	}
	return true
}

func exactKeys(object map[string]any, allowed ...string) error {
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	for key := range object {
		if !allowedSet[key] {
			return fmt.Errorf("unexpected property %q", key)
		}
	}
	return nil
}

func integerField(object map[string]any, name string) (int64, bool) {
	number, ok := object[name].(json.Number)
	if !ok {
		return 0, false
	}
	value, err := number.Int64()
	if err != nil {
		return 0, false
	}
	return value, true
}

func booleanField(object map[string]any, name string) bool {
	value, _ := object[name].(bool)
	return value
}

func arrayField(object map[string]any, name string) []any {
	value, _ := object[name].([]any)
	return value
}
