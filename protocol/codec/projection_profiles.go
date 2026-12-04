package codec

import "fmt"

// This file fixes which typed-projection fields each message profile and each N2
// root may publish. It is the per-profile half of the projection contract that
// the public Output Schemas carry:
//
//   - the Output Schema declares the closed set of projection fields, their
//     types and their nested structure, because a G.4 Schema document has no
//     conditional construct and therefore cannot select a branch by
//     messageType / root;
//   - the tables below bind that closed field set to the profile that owns each
//     field, so a producer can never publish a field its message type or root
//     does not have.
//
// Both halves are enforced before a result becomes a Provider Response, and both
// are covered by tests that start from the candidate package's exported Schema.

// nasProjectionProfiles lists, per NAS 5GSM message type code, every projection
// field that message type can publish. A field that a message type does not own
// is a producer defect even though the Output Schema accepts the field for some
// other message type.
var nasProjectionProfiles = map[int][]string{
	NASMessageCodeEstablishmentRequest: {
		"integrityProtectionMaxDataRate",
		"pduSessionType",
		"sscMode",
		"capability5GSM",
		"maxSupportedPacketFilters",
		"alwaysOnRequested",
	},
	NASMessageCodeEstablishmentAccept: {
		"pduSessionType",
		"sscMode",
		"sessionAmbr",
		"qosRules",
		"cause5gsm",
		"pduAddress",
		"authorizedQosFlows",
		"dnn",
		"snssai",
		"alwaysOnIndication",
		"rqTimer",
	},
	NASMessageCodeEstablishmentReject: {
		"cause5gsm",
		"backoffTimer",
		"allowedSSCMode",
	},
	NASMessageCodeModificationRequest: {
		"cause5gsm",
		"requestedQosFlows",
		"requestedQosHasUnauthorizedFiveQi",
		"qosRules",
		"capability5GSM",
		"integrityProtectionMaxDataRate",
	},
	NASMessageCodeModificationReject: {
		"cause5gsm",
		"backoffTimer",
	},
	NASMessageCodeModificationCommand: {
		"cause5gsm",
		"sessionAmbr",
		"qosRules",
		"authorizedQosFlows",
		"alwaysOnIndication",
		"rqTimer",
	},
	// A Modification Complete carries no projected field.
	NASMessageCodeModificationComplete: {},
	NASMessageCodeModificationCmdReject: {
		"cause5gsm",
	},
	NASMessageCodeReleaseRequest: {
		"cause5gsm",
	},
	NASMessageCodeReleaseReject: {
		"cause5gsm",
	},
	NASMessageCodeReleaseCommand: {
		"cause5gsm",
		"backoffTimer",
		"accessType",
	},
	NASMessageCodeReleaseComplete: {
		"cause5gsm",
	},
}

// n2ProjectionProfiles lists, per frozen N2 SM Transfer root, every projection
// field that root can publish.
var n2ProjectionProfiles = map[string][]string{
	N2RootSetupRequest: {
		"sessionAmbr",
		"ulUpTransport",
		"pduSessionType",
		"networkInstance",
		"qosFlows",
	},
	N2RootSetupResponse: {
		"dlQosFlowPerTnl",
		"qosFlowsFailed",
	},
	N2RootModifyRequest: {
		"sessionAmbr",
		"ulUpTransportList",
		"qosFlows",
		"qosFlowsToRelease",
		"networkInstance",
	},
	N2RootModifyResponse: {
		"dlUpTransport",
		"ulUpTransport",
		"qosFlows",
		"additionalDlQosFlowPerTnl",
		"qosFlowsFailed",
	},
	N2RootReleaseCommand: {
		"cause",
	},
	// A Release Response carries no projected field.
	N2RootReleaseResponse: {},
}

// checkProjectionProfile enforces that a result publishes only the projection
// fields its own profile owns.
//
// A result whose profile is unknown (an unsupported message type, an unknown
// root, an INVALID decode) may publish no field at all: nothing about it was
// decoded, so any projection would be invented.
func checkProjectionProfile(object map[string]any, family string) error {
	projection, ok := object["projection"].(map[string]any)
	if !ok {
		return nil
	}
	var allowed map[string]bool
	switch family {
	case FamilyNAS:
		if code, present := familyInteger(object, "messageTypeCode"); present {
			allowed = profileFieldSet(nasProjectionProfiles[int(code)])
		}
	case FamilyN2:
		allowed = profileFieldSet(n2ProjectionProfiles[familyString(object, "root")])
	}
	for key := range projection {
		if !allowed[key] {
			return fmt.Errorf("invariant: projection field %q is not part of the %s profile",
				key, profileIdentity(object, family))
		}
	}
	return nil
}

func profileFieldSet(fields []string) map[string]bool {
	set := make(map[string]bool, len(fields))
	for _, field := range fields {
		set[field] = true
	}
	return set
}

func profileIdentity(object map[string]any, family string) string {
	if family == FamilyNAS {
		return fmt.Sprintf("NAS %#x profile", integerOrZero(object, "messageTypeCode"))
	}
	return fmt.Sprintf("N2 root %q", familyString(object, "root"))
}

func integerOrZero(object map[string]any, name string) int64 {
	value, _ := familyInteger(object, name)
	return value
}
