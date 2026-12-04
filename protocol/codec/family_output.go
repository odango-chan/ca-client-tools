package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// NASFamilyOutput is the closed public NAS 5GSM family result. It is defined by
// contracts/provider-bindings/v3/schemas/codec/nas-5gsm-decode-output.schema.json.
type NASFamilyOutput struct {
	Protocol        string              `json:"protocol"`
	Status          string              `json:"status"`
	MessageType     string              `json:"messageType"`
	MessageTypeCode int                 `json:"messageTypeCode"`
	Lifecycle       string              `json:"lifecycle"`
	Direction       string              `json:"direction"`
	RawLength       int                 `json:"rawLength"`
	Header          *OutputHeader       `json:"header,omitempty"`
	Projection      map[string]any      `json:"projection"`
	IEs             []IEEvidence        `json:"ies"`
	Qualification   FamilyQualification `json:"qualification"`
	Diagnostics     []Diagnostic        `json:"diagnostics"`
}

// N2FamilyOutput is the closed public N2 SM Transfer family result. It is
// defined by
// contracts/provider-bindings/v3/schemas/codec/ngap-n2-sm-transfer-decode-output.schema.json.
type N2FamilyOutput struct {
	Protocol      string              `json:"protocol"`
	Status        string              `json:"status"`
	Root          string              `json:"root"`
	Lifecycle     string              `json:"lifecycle"`
	Direction     string              `json:"direction"`
	RawLength     int                 `json:"rawLength"`
	Projection    map[string]any      `json:"projection"`
	IEs           []IEEvidence        `json:"ies"`
	Qualification FamilyQualification `json:"qualification"`
	Diagnostics   []Diagnostic        `json:"diagnostics"`
}

// RenderNASFamilyOutput maps one NAS family result onto the published Schema.
// It never returns raw N1 bytes.
func RenderNASFamilyOutput(result NASFamilyResult) NASFamilyOutput {
	output := NASFamilyOutput{
		Protocol:        FamilyNAS,
		Status:          string(result.Status),
		MessageType:     result.MessageType,
		MessageTypeCode: result.MessageTypeCode,
		Lifecycle:       result.Lifecycle,
		Direction:       result.Direction,
		RawLength:       result.RawLength,
		Projection:      nonNilProjection(result.Projection),
		IEs:             append([]IEEvidence{}, result.IEs...),
		Qualification:   result.Qualification,
		Diagnostics:     append([]Diagnostic{}, result.Diagnostics...),
	}
	output.Qualification.IEToDo = append([]int{}, result.Qualification.IEToDo...)
	if output.Qualification.IEToDo == nil {
		output.Qualification.IEToDo = []int{}
	}
	if output.Lifecycle == "" {
		output.Lifecycle = "UNKNOWN"
	}
	if output.Direction == "" {
		output.Direction = "UNKNOWN"
	}
	if result.Header != nil && result.Status != StatusInvalid {
		output.Header = &OutputHeader{
			ExtendedProtocolDiscriminator: result.Header.ExtendedProtocolDiscriminator,
			PDUSessionIdentity:            result.Header.PDUSessionIdentity,
			ProcedureTransactionIdentity:  result.Header.ProcedureTransactionIdentity,
		}
	}
	if result.Status == StatusInvalid {
		output.MessageType = MessageTypeUnknown
		output.MessageTypeCode = 0
		output.Qualification.ConsumedBits = 0
	}
	return output
}

// RenderN2FamilyOutput maps one N2 family result onto the published Schema. It
// never returns raw N2 bytes.
func RenderN2FamilyOutput(result N2FamilyResult) N2FamilyOutput {
	output := N2FamilyOutput{
		Protocol:      FamilyN2,
		Status:        string(result.Status),
		Root:          result.Root,
		Lifecycle:     result.Lifecycle,
		Direction:     result.Direction,
		RawLength:     result.RawLength,
		Projection:    nonNilProjection(result.Projection),
		IEs:           append([]IEEvidence{}, result.IEs...),
		Qualification: result.Qualification,
		Diagnostics:   append([]Diagnostic{}, result.Diagnostics...),
	}
	output.Qualification.IEToDo = append([]int{}, result.Qualification.IEToDo...)
	if output.Qualification.IEToDo == nil {
		output.Qualification.IEToDo = []int{}
	}
	if output.Root == "" {
		output.Root = N2RootUnknownName
	}
	if output.Lifecycle == "" {
		output.Lifecycle = "UNKNOWN"
	}
	if output.Direction == "" {
		output.Direction = "UNKNOWN"
	}
	return output
}

func nonNilProjection(projection map[string]any) map[string]any {
	if projection == nil {
		return map[string]any{}
	}
	return projection
}

// MarshalNASFamilyOutput returns the deterministic canonical JSON.
func MarshalNASFamilyOutput(output NASFamilyOutput) ([]byte, error) {
	return json.Marshal(output)
}

// MarshalN2FamilyOutput returns the deterministic canonical JSON.
func MarshalN2FamilyOutput(output N2FamilyOutput) ([]byte, error) {
	return json.Marshal(output)
}

// CheckNASFamilyInvariants validates the cross-field Producer invariants that
// JSON Schema cannot express.
func CheckNASFamilyInvariants(raw []byte) error {
	object, err := familyObject(raw)
	if err != nil {
		return err
	}
	if err := checkFamilyQualification(object); err != nil {
		return err
	}
	status := familyString(object, "status")
	messageType := familyString(object, "messageType")
	_, headerPresent := object["header"]
	qualification, _ := object["qualification"].(map[string]any)
	total, _ := familyInteger(qualification, "totalBits")
	rawLength, _ := familyInteger(object, "rawLength")
	if total != rawLength*8 {
		return fmt.Errorf("invariant: totalBits must equal rawLength*8")
	}
	if status != "SUCCESS" && familyBool(qualification, "qualified") {
		return fmt.Errorf("invariant: qualified must be false unless status is SUCCESS")
	}
	if status == "SUCCESS" {
		for _, flag := range []string{"complete", "qualified", "structuralParse", "projectionValid", "reencodeEligible", "reencodeVerified"} {
			if !familyBool(qualification, flag) {
				return fmt.Errorf("invariant: SUCCESS requires %s", flag)
			}
		}
		for _, evidence := range familyEvidence(object) {
			if familyString(evidence, "status") == "UNPROJECTED" {
				return fmt.Errorf("invariant: SUCCESS forbids unprojected IEs")
			}
		}
	}
	if err := checkIEConsistency(object); err != nil {
		return err
	}
	if status == "SUCCESS" {
		for _, evidence := range familyEvidence(object) {
			if status := familyString(evidence, "status"); status != "DECODED" {
				return fmt.Errorf("invariant: SUCCESS forbids IE status %s", status)
			}
		}
	}
	if err := checkEvidenceQualification(object, FamilyNAS); err != nil {
		return err
	}
	if err := checkDeclaredIEProjections(object, FamilyNAS); err != nil {
		return err
	}
	if err := checkProjectionProfile(object, FamilyNAS); err != nil {
		return err
	}
	if err := checkProjectionValues(object); err != nil {
		return err
	}
	if err := checkRequestedQoSRejectsAuthorization(object); err != nil {
		return err
	}
	if err := checkNASMessageIdentity(object); err != nil {
		return err
	}
	if err := checkNASQoSProfileExclusivity(object); err != nil {
		return err
	}
	if err := checkProjectionPresence(object); err != nil {
		return err
	}
	if status == "INVALID" {
		if headerPresent || messageType != MessageTypeUnknown {
			return fmt.Errorf("invariant: INVALID forbids header and message type")
		}
	}
	if status == "PARTIAL" && len(familyIntArray(qualification, "ieToDo")) == 0 {
		return fmt.Errorf("invariant: PARTIAL requires non-empty ieToDo")
	}
	if status != "PARTIAL" && len(familyIntArray(qualification, "ieToDo")) != 0 {
		return fmt.Errorf("invariant: only PARTIAL may carry ieToDo")
	}
	return requireRawBytesPreserved(object)
}

// CheckN2FamilyInvariants validates the cross-field Producer invariants of the
// N2 family result.
func CheckN2FamilyInvariants(raw []byte) error {
	object, err := familyObject(raw)
	if err != nil {
		return err
	}
	if err := checkFamilyQualification(object); err != nil {
		return err
	}
	status := familyString(object, "status")
	root := familyString(object, "root")
	qualification, _ := object["qualification"].(map[string]any)
	total, _ := familyInteger(qualification, "totalBits")
	rawLength, _ := familyInteger(object, "rawLength")
	if total != rawLength*8 {
		return fmt.Errorf("invariant: totalBits must equal rawLength*8")
	}
	if status != "SUCCESS" && familyBool(qualification, "qualified") {
		return fmt.Errorf("invariant: qualified must be false unless status is SUCCESS")
	}
	if status == "SUCCESS" {
		if root == N2RootUnknownName || !IsSupportedN2Root(root) {
			return fmt.Errorf("invariant: SUCCESS requires one of the six frozen roots")
		}
		if familyBool(qualification, "extensionRisk") {
			return fmt.Errorf("invariant: SUCCESS forbids extension risk")
		}
		for _, flag := range []string{"complete", "qualified", "structuralParse", "projectionValid", "reencodeEligible", "reencodeVerified"} {
			if !familyBool(qualification, flag) {
				return fmt.Errorf("invariant: SUCCESS requires %s", flag)
			}
		}
	}
	if status == "UNSUPPORTED_MESSAGE" && root != N2RootUnknownName {
		return fmt.Errorf("invariant: unsupported root requires root UNKNOWN")
	}
	if err := checkIEConsistency(object); err != nil {
		return err
	}
	if status == "SUCCESS" {
		for _, evidence := range familyEvidence(object) {
			if status := familyString(evidence, "status"); status != "DECODED" {
				return fmt.Errorf("invariant: SUCCESS forbids IE status %s", status)
			}
		}
	}
	if err := checkEvidenceQualification(object, FamilyN2); err != nil {
		return err
	}
	if err := checkDeclaredIEProjections(object, FamilyN2); err != nil {
		return err
	}
	if err := checkProjectionProfile(object, FamilyN2); err != nil {
		return err
	}
	if err := checkProjectionValues(object); err != nil {
		return err
	}
	if err := checkN2RootIdentity(object); err != nil {
		return err
	}
	if err := checkProjectionPresence(object); err != nil {
		return err
	}
	return requireRawBytesPreserved(object)
}

// checkIEConsistency enforces that the per-IE projected flag and the per-IE
// status cannot disagree: an IE is projected exactly when it was decoded.
func checkIEConsistency(object map[string]any) error {
	for _, evidence := range familyEvidence(object) {
		status := familyString(evidence, "status")
		if familyBool(evidence, "projected") != (status == "DECODED") {
			return fmt.Errorf("invariant: IE %q projects=%v but status is %s",
				familyString(evidence, "name"), familyBool(evidence, "projected"), status)
		}
	}
	return nil
}

// checkEvidenceQualification enforces that a qualified result names a subject
// that actually has an independent evidence record. The registry is the single
// source of truth, so an output can never claim a qualification the evidence
// does not back.
func checkEvidenceQualification(object map[string]any, family string) error {
	qualification, _ := object["qualification"].(map[string]any)
	if !familyBool(qualification, "qualified") {
		return nil
	}
	switch family {
	case FamilyNAS:
		code, ok := familyInteger(object, "messageTypeCode")
		if !ok || !NASQualifiedMessageType(int(code)) {
			return fmt.Errorf("invariant: qualified NAS message type has no evidence record")
		}
	case FamilyN2:
		if !N2QualifiedRoot(familyString(object, "root")) {
			return fmt.Errorf("invariant: qualified N2 root has no evidence record")
		}
	}
	return nil
}

// checkProjectionPresence enforces that a SUCCESS result which reports IEs also
// carries a typed projection. A successful decode with present IEs and an empty
// projection is a producer bug, not a qualified result.
func checkProjectionPresence(object map[string]any) error {
	if familyString(object, "status") != "SUCCESS" {
		return nil
	}
	if len(familyEvidence(object)) == 0 {
		return nil
	}
	projection, ok := object["projection"].(map[string]any)
	if !ok || len(projection) == 0 {
		return fmt.Errorf("invariant: SUCCESS with present IEs requires a non-empty projection")
	}
	return nil
}

func requireRawBytesPreserved(object map[string]any) error {
	diagnostics, _ := object["diagnostics"].([]any)
	count := 0
	for _, entry := range diagnostics {
		item, _ := entry.(map[string]any)
		if familyString(item, "code") == DiagRawBytesPreserved {
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("invariant: exactly one RAW_BYTES_PRESERVED is required")
	}
	return nil
}

func checkFamilyQualification(object map[string]any) error {
	qualification, ok := object["qualification"].(map[string]any)
	if !ok {
		return fmt.Errorf("invariant: qualification is required")
	}
	if verified := familyBool(qualification, "reencodeVerified"); verified && !familyBool(qualification, "reencodeEligible") {
		return fmt.Errorf("invariant: reencodeVerified implies reencodeEligible")
	}
	if !familyBool(qualification, "rawPreserved") {
		return fmt.Errorf("invariant: rawPreserved must be true")
	}
	return nil
}

func familyObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var instance any
	if err := decoder.Decode(&instance); err != nil {
		return nil, fmt.Errorf("family output JSON is invalid: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("family output JSON must contain exactly one value")
	}
	object, ok := instance.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("family output must be a JSON object")
	}
	return object, nil
}

func familyString(object map[string]any, name string) string {
	value, _ := object[name].(string)
	return value
}

func familyBool(object map[string]any, name string) bool {
	value, _ := object[name].(bool)
	return value
}

func familyInteger(object map[string]any, name string) (int64, bool) {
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

func familyEvidence(object map[string]any) []map[string]any {
	raw, _ := object["ies"].([]any)
	evidence := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		if item, ok := entry.(map[string]any); ok {
			evidence = append(evidence, item)
		}
	}
	return evidence
}

func familyIntArray(object map[string]any, name string) []int {
	raw, _ := object[name].([]any)
	values := make([]int, 0, len(raw))
	for _, entry := range raw {
		number, ok := entry.(json.Number)
		if !ok {
			continue
		}
		value, err := number.Int64()
		if err == nil {
			values = append(values, int(value))
		}
	}
	return values
}
