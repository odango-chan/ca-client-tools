package codec

import "fmt"

// nasIEProjectionKeys maps every NAS IE name that the family decoder declares
// as DECODED to the projection keys that must therefore be present.
//
// The invariant is the production counterpart of the projection tests: a decode
// that keeps a non-empty projection but drops one declared field is rejected
// here, before the result can become a Provider Response.
var nasIEProjectionKeys = map[string][]string{
	"Cause5GSM":                      {"cause5gsm"},
	"ReqQosFlowDescs":                {"requestedQosFlows"},
	"AuthoQosFlowDescs":              {"authorizedQosFlows"},
	"SessAMBR":                       {"sessionAmbr"},
	"ReqQosRules":                    {"qosRules"},
	"AuthoQosRules":                  {"qosRules"},
	"PDUAddr":                        {"pduAddress"},
	"DNN":                            {"dnn"},
	"SNSSAI":                         {"snssai"},
	"BackoffTimerValue":              {"backoffTimer"},
	"AllowedSSCMode":                 {"allowedSSCMode"},
	"RQTimerValue":                   {"rqTimer"},
	"AccessType":                     {"accessType"},
	"PDUSessType":                    {"pduSessionType"},
	"SelectedPDUSessType":            {"pduSessionType"},
	"SSCMode":                        {"sscMode"},
	"SelectedSSCMode":                {"sscMode"},
	"Capability5GSM":                 {"capability5GSM"},
	"MaxNumOfSupportedPktFilters":    {"maxSupportedPacketFilters"},
	"AlwaysonPDUSessReq":             {"alwaysOnRequested"},
	"AlwaysonPDUSessInd":             {"alwaysOnIndication"},
	"IntegrityProtectionMaxDataRate": {"integrityProtectionMaxDataRate"},
}

// n2IEProjectionKeys is the N2 counterpart. IEs that the family deliberately
// reports as UNPROJECTED (AdditionalDLQosFlowPerTNLInformation and
// SecurityResult in a SetupResponse) never appear here, because they are never
// declared DECODED.
var n2IEProjectionKeys = map[string][]string{
	"PDUSessionAggregateMaximumBitRate":    {"sessionAmbr"},
	"PDUSessionType":                       {"pduSessionType"},
	"NetworkInstance":                      {"networkInstance"},
	"QosFlowSetupRequestList":              {"qosFlows"},
	"ULNGUUPTNLInformation":                {"ulUpTransport"},
	"ULNGUUPTNLModifyList":                 {"ulUpTransportList"},
	"DLNGUUPTNLInformation":                {"dlUpTransport"},
	"QosFlowAddOrModifyRequestList":        {"qosFlows"},
	"QosFlowAddOrModifyResponseList":       {"qosFlows"},
	"QosFlowToReleaseList":                 {"qosFlowsToRelease"},
	"QosFlowFailedToSetupList":             {"qosFlowsFailed"},
	"QosFlowFailedToAddOrModifyList":       {"qosFlowsFailed"},
	"AdditionalDLQosFlowPerTNLInformation": {"additionalDlQosFlowPerTnl"},
	"DLQosFlowPerTNLInformation":           {"dlQosFlowPerTnl"},
	"Cause":                                {"cause"},
}

// checkDeclaredIEProjections enforces that every IE declared DECODED has its
// corresponding projection field. It is what makes "projection is non-empty" a
// weaker guarantee than "projection covers everything that was declared
// decoded".
func checkDeclaredIEProjections(object map[string]any, family string) error {
	table := nasIEProjectionKeys
	if family == FamilyN2 {
		table = n2IEProjectionKeys
	}
	projection, ok := object["projection"].(map[string]any)
	if !ok {
		if family == FamilyNAS || family == FamilyN2 {
			return fmt.Errorf("invariant: projection must be an object")
		}
		return nil
	}
	for _, evidence := range familyEvidence(object) {
		if familyString(evidence, "status") != "DECODED" {
			continue
		}
		name := familyString(evidence, "name")
		keys, known := table[name]
		if !known {
			return fmt.Errorf("invariant: declared IE %q has no projection mapping", name)
		}
		for _, key := range keys {
			if _, present := projection[key]; !present {
				return fmt.Errorf("invariant: declared IE %q requires projection field %q", name, key)
			}
		}
	}
	return nil
}

// projectionEntries returns the object entries of a projection list field. The
// invariant always receives a JSON-parsed document, so list items are []any, but
// direct callers may hand over a typed slice.
func projectionEntries(value any) []map[string]any {
	switch typed := value.(type) {
	case []map[string]any:
		return typed
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if entry, ok := item.(map[string]any); ok {
				out = append(out, entry)
			}
		}
		return out
	}
	return nil
}

// checkProjectionValues enforces that the typed projection carries real values.
// A declared field whose key survives while its value is nulled out is a
// producer defect: the decoder never emits null, so the value proves nothing
// about the message.
func checkProjectionValues(object map[string]any) error {
	projection, ok := object["projection"].(map[string]any)
	if !ok {
		return nil
	}
	return requireNonNullProjection(projection, "projection")
}

func requireNonNullProjection(value any, path string) error {
	switch typed := value.(type) {
	case nil:
		return fmt.Errorf("invariant: %s must not be null", path)
	case map[string]any:
		for key, item := range typed {
			if err := requireNonNullProjection(item, path+"."+key); err != nil {
				return err
			}
		}
	case []any:
		for index, item := range typed {
			if err := requireNonNullProjection(item, fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
	case []map[string]any:
		for index, item := range typed {
			if err := requireNonNullProjection(item, fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkRequestedQoSRejectsAuthorization enforces that no Requested QoS entry
// carries an authorized fiveQi.
//
// A Requested QoS (0xC9) asks for authorization and has no authorized 5QI. When
// the peer nevertheless sends a 5QI parameter the decoder preserves it under
// fiveQiWithoutAuthorization and reports NOT_QUALIFIED; it never publishes it as
// an authorized fiveQi. An authorized fiveQi key in a Requested flow is
// therefore a producer bug, not a decode outcome.
func checkRequestedQoSRejectsAuthorization(object map[string]any) error {
	projection, _ := object["projection"].(map[string]any)
	if projection == nil {
		return nil
	}
	for index, flow := range projectionEntries(projection["requestedQosFlows"]) {
		if _, present := flow["fiveQi"]; present {
			return fmt.Errorf("invariant: requestedQosFlows[%d] must not carry an authorized fiveQi", index)
		}
	}
	return nil
}

// checkNASMessageIdentity enforces that the reported message identity is the one
// the message type code actually denotes. A projection or identity pair that
// disagrees with the frozen profile is a producer defect.
func checkNASMessageIdentity(object map[string]any) error {
	code, ok := familyInteger(object, "messageTypeCode")
	if !ok {
		return nil
	}
	profile, known := nasMessageProfiles[int(code)]
	if !known {
		return nil
	}
	if got := familyString(object, "messageType"); got != profile.Name {
		return fmt.Errorf("invariant: messageType %q does not match code %#x (%s)", got, code, profile.Name)
	}
	if got := familyString(object, "lifecycle"); got != profile.Lifecycle {
		return fmt.Errorf("invariant: lifecycle %q does not match code %#x (%s)", got, code, profile.Lifecycle)
	}
	if got := familyString(object, "direction"); got != profile.Direction {
		return fmt.Errorf("invariant: direction %q does not match code %#x (%s)", got, code, profile.Direction)
	}
	return nil
}

// checkN2RootIdentity enforces that the reported N2 lifecycle and direction
// match the frozen root profile.
func checkN2RootIdentity(object map[string]any) error {
	profile, known := n2RootProfiles[familyString(object, "root")]
	if !known {
		return nil
	}
	if got := familyString(object, "lifecycle"); got != profile.Lifecycle {
		return fmt.Errorf("invariant: lifecycle %q does not match root %q", got, profile.Root)
	}
	if got := familyString(object, "direction"); got != profile.Direction {
		return fmt.Errorf("invariant: direction %q does not match root %q", got, profile.Root)
	}
	return nil
}

// checkNASQoSProfileExclusivity enforces that the Requested and Authorized QoS
// projections are never mixed. A 0xC9 Modification Request is a request for
// authorization and must not publish authorized QoS; a 0xC2 Establishment Accept
// and a 0xCB Modification Command carry authorization and must not publish
// requested QoS.
func checkNASQoSProfileExclusivity(object map[string]any) error {
	projection, _ := object["projection"].(map[string]any)
	_, hasRequested := projection["requestedQosFlows"]
	_, hasAuthorized := projection["authorizedQosFlows"]
	if hasRequested && hasAuthorized {
		return fmt.Errorf("invariant: requestedQosFlows and authorizedQosFlows must not coexist")
	}
	code, ok := familyInteger(object, "messageTypeCode")
	if !ok {
		return nil
	}
	switch int(code) {
	case NASMessageCodeModificationRequest:
		if hasAuthorized {
			return fmt.Errorf("invariant: 0xC9 must not publish authorizedQosFlows")
		}
	case NASMessageCodeEstablishmentAccept, NASMessageCodeModificationCommand:
		if hasRequested {
			return fmt.Errorf("invariant: 0x%X must not publish requestedQosFlows", int(code))
		}
	}
	return nil
}
