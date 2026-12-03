package codec

// Expected projections of the registered evidence vectors.
//
// Each entry is keyed by evidence ID and aligned by index with CAEvidence.Vectors.
// The values are the independent expected projections of those vectors: a decode
// whose projection differs from the recorded expectation is a projection defect,
// not a qualification difference, and the evidence tests compare them literally.
//
// Provenance per record:
//   - NAS-C9/CB-OPENAMSM-QOS-ORACLE-001: derived from the PR #26 OpenAMSM C
//     Oracle expected JSON shipped in testdata/nas5gsm/openamsm-oracle
//     (modify-request.expected.json, modify-command.expected.json). QFI 1,
//     GFBR UL/DL 200/400 kbit/s, MFBR UL/DL 500/1000 kbit/s, and the authorized
//     5QI 9 on 0xCB are the Oracle's own expected values.
//   - the remaining records: the expected projection of the recorded upstream
//     vector, read from the vector rather than from the local decoder, so a
//     projection regression cannot silently redefine its own expectation.
var expectedProjectionsByEvidenceID = map[string][]string{
	"NAS-C1-CA-ENC-001": {
		`{"integrityProtectionMaxDataRate":{"downlink":255,"uplink":255},"pduSessionType":1,"sscMode":1}`,
	},
	"NAS-C2-OPENAMSM-ENC-001": {
		`{"pduAddress":{"ipv4":"0a0a0008"},"pduSessionType":1,"qosRules":[{"isDefault":true,"operation":1,"precedence":255,"qfi":1,"ruleId":1}],"sessionAmbr":{"downlinkUnit":2,"downlinkValue":25000,"uplinkUnit":2,"uplinkValue":25000},"snssai":{"sd":"000001","sst":1},"sscMode":1}`,
	},
	"NAS-C3-OPENAMSM-ENC-001": {
		`{"cause5gsm":36}`,
	},
	"NAS-C9-OPENAMSM-QOS-ORACLE-001": {
		`{"requestedQosFlows":[{"gfbrDownlinkBps":400000,"gfbrUplinkBps":200000,"mfbrDownlinkBps":1000000,"mfbrUplinkBps":500000,"operation":3,"qfi":1}]}`,
	},
	"NAS-CB-OPENAMSM-QOS-ORACLE-001": {
		`{"authorizedQosFlows":[{"fiveQi":9,"gfbrDownlinkBps":400000,"gfbrUplinkBps":200000,"mfbrDownlinkBps":1000000,"mfbrUplinkBps":500000,"operation":3,"qfi":1}]}`,
	},
	"NAS-D1-CA-ENC-001": {
		`{}`,
	},
	"NAS-D3-OPENAMSM-ENC-001": {
		`{"cause5gsm":36}`,
	},
	"NAS-D4-CA-ENC-001": {
		`{}`,
	},
	"N2-SETUP-REQ-OPENAMSM-001": {
		`{"pduSessionType":0,"qosFlows":[{"fiveQi":9,"qfi":1}],"ulUpTransport":{"teid":"000007d1","transportLayerAddress":"0a0a0001"}}`,
		`{"pduSessionType":0,"qosFlows":[{"fiveQi":9,"qfi":1},{"fiveQi":9,"qfi":2}],"sessionAmbr":{"downlink":1000000,"uplink":1000000},"ulUpTransport":{"teid":"263f2591","transportLayerAddress":"ac101f3d"}}`,
	},
	"N2-MODIFY-REQ-OPENAMSM-001": {
		`{"qosFlows":[{"fiveQi":1,"gfbrDownlink":100000,"gfbrUplink":100000,"mfbrDownlink":200000,"mfbrUplink":200000,"qfi":1}]}`,
	},
	"N2-SETUP-RSP-OPENAMSM-001": {
		`{"dlQosFlowPerTnl":{"associatedQosFlows":[{"qfi":1}],"upTransport":{"teid":"000003e9","transportLayerAddress":"0a0a0008"}}}`,
		`{"dlQosFlowPerTnl":{"associatedQosFlows":[{"qfi":1},{"qfi":2}],"upTransport":{"teid":"01020304","transportLayerAddress":"c0a80a01"}}}`,
		`{"dlQosFlowPerTnl":{"associatedQosFlows":[{"qfi":1}],"upTransport":{"teid":"000003eb","transportLayerAddress":"20010db8000000000000000000000001"}}}`,
		`{"dlQosFlowPerTnl":{"associatedQosFlows":[{"qfi":1},{"qfi":5},{"qfi":9}],"upTransport":{"teid":"12345678","transportLayerAddress":"0a141e28"}}}`,
		`{"dlQosFlowPerTnl":{"associatedQosFlows":[{"qfi":7},{"qfi":63}],"upTransport":{"teid":"10203040","transportLayerAddress":"20010db8000000000000000000000002"}}}`,
	},
	"N2-MODIFY-RSP-OPENAMSM-001": {
		`{"qosFlows":[{"qfi":1}]}`,
	},
	"N2-RELEASE-CMD-OPENAMSM-001": {
		`{"cause":{"choice":"CauseNas","value":0}}`,
	},
	"N2-RELEASE-RSP-OPENAMSM-001": {
		`{}`,
	},
}

// expectedProjections returns the independent expected projection of every
// registered vector, aligned by index with Vectors. A record without an
// expectation entry returns nil, which the evidence test treats as a registry
// defect rather than as a pass.
func (e CAEvidence) expectedProjections() []string {
	return expectedProjectionsByEvidenceID[e.ID]
}
