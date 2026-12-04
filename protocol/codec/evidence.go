package codec

import (
	"encoding/hex"
	"sync"

	"github.com/free5gc/nas/message"
)

// CAEvidence is the single independent-evidence registry of the family-level
// Codec. It is the one source consulted by both the runtime qualification gate
// and the evidence tests: a message type or N2 root that has no record here can
// never report qualified=true, no matter how well the pinned Free5GC module
// happens to decode or re-encode it.
//
// A record may exist for a message or root whose decode has been exercised but
// whose evidence does not justify qualification. In that case Qualified is
// false and the runtime must report qualified=false even when the current input
// re-encodes byte-identically.
type CAEvidence struct {
	// ID is a stable traceability identifier. Tests and documents refer to it.
	ID string
	// Source names who produced the vectors and why they are independent of the
	// pinned Free5GC encoder.
	Source string
	// SourceRevision pins the revision the vectors were taken from.
	SourceRevision string
	// Vectors are the exact wire inputs used as evidence, lowercase hex.
	Vectors []string
	// ScopeIEIDs limits a container-root qualification to the Protocol IE IDs
	// actually exercised by Vectors. It is only used by container N2 roots; a
	// non-container root is qualified by exact vector match instead.
	ScopeIEIDs []int64
	// Qualified reports whether the recorded vectors justify a CA qualification
	// claim for the declared scope.
	Qualified bool
}

// decodedVectors returns the decoded evidence vectors. The registry is
// compile-time data, so an invalid literal is a programming error surfaced by
// the evidence tests rather than a runtime concern.
func (e CAEvidence) decodedVectors() [][]byte {
	out := make([][]byte, 0, len(e.Vectors))
	for _, vector := range e.Vectors {
		raw, err := hex.DecodeString(vector)
		if err != nil {
			continue
		}
		out = append(out, raw)
	}
	return out
}

func (e CAEvidence) vectorSet() map[string]bool {
	out := make(map[string]bool, len(e.Vectors))
	for _, vector := range e.Vectors {
		out[vector] = true
	}
	return out
}

// nasEvidence is the only NAS qualification source.
//
// The four PDU Session reject/complete types 0xCA, 0xCC, 0xCD and 0xD2
// deliberately have no record: no independent vector exists for them, so their
// decode stays available through the pinned upstream decoder while their
// qualification stays false.
//
// qosFlowDescriptionScope marks the two Modify types. Their qualification is
// asserted by the OpenAMSM C Oracle vectors, not by a header-only vector: the
// Requested (0xC9) oracle carries QFI plus GFBR/MFBR and no 5QI parameter,
// while the Authorized (0xCB) oracle additionally carries the authorized 5QI.
var nasEvidence = map[int]CAEvidence{
	NASMessageCodeEstablishmentRequest: {
		ID:             "NAS-C1-CA-ENC-001",
		Source:         "CA TS 24.501 encoder vector (independent of Free5GC)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0101c1ffff91a1"},
		Qualified:      true,
	},
	NASMessageCodeEstablishmentAccept: {
		ID:             "NAS-C2-OPENAMSM-ENC-001",
		Source:         "OpenAMSM ogs_nas_5gs_plain_encode vector (openamsm@594dec78)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0101c211000901000631310101ff01060261a80261a82905010a0a0008220401000001"},
		Qualified:      true,
	},
	NASMessageCodeEstablishmentReject: {
		ID:             "NAS-C3-OPENAMSM-ENC-001",
		Source:         "OpenAMSM ogs_nas_5gs_plain_encode vector (openamsm@594dec78)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0101c324"},
		Qualified:      true,
	},
	NASMessageCodeModificationRequest: {
		ID:             "NAS-C9-OPENAMSM-QOS-ORACLE-001",
		Source:         "OpenAMSM C Oracle modify-request vector via PR #26; carries QFI 1 and GFBR/MFBR, no 5QI parameter",
		SourceRevision: "ca-client-tools testdata/nas5gsm/openamsm-oracle/modify-request.hex; Oracle run 46161385918",
		Vectors:        []string{"2e0601c979001701604402030100c8030301019004030101f405030103e8"},
		Qualified:      true,
	},
	NASMessageCodeModificationCommand: {
		ID:             "NAS-CB-OPENAMSM-QOS-ORACLE-001",
		Source:         "OpenAMSM C Oracle modify-command vector via PR #26; carries QFI 1, authorized 5QI 9 and GFBR/MFBR",
		SourceRevision: "ca-client-tools testdata/nas5gsm/openamsm-oracle/modify-command.hex; Oracle run 46161385918",
		Vectors:        []string{"2e0601cb79001a01604501010902030100c8030301019004030101f405030103e8"},
		Qualified:      true,
	},
	NASMessageCodeReleaseRequest: {
		ID:             "NAS-D1-CA-ENC-001",
		Source:         "CA TS 24.501 encoder vector (independent of Free5GC)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0501d1"},
		Qualified:      true,
	},
	NASMessageCodeReleaseCommand: {
		ID:             "NAS-D3-OPENAMSM-ENC-001",
		Source:         "OpenAMSM ogs_nas_5gs_plain_encode vector (openamsm@594dec78)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0101d324"},
		Qualified:      true,
	},
	NASMessageCodeReleaseComplete: {
		ID:             "NAS-D4-CA-ENC-001",
		Source:         "CA TS 24.501 encoder vector (independent of Free5GC)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"2e0507d4"},
		Qualified:      true,
	},
}

// n2Evidence is the only standalone N2 transfer qualification source. Only the
// six roots frozen by SR-026 appear here. The Setup Unsuccessful root is
// deliberately absent: SR-026 freezes six roots and the family does not
// introduce a seventh.
//
// SetupRequest and ModifyRequest are container roots, so their qualification is
// limited to the Protocol IE IDs the evidenced vectors actually exercise.
// The remaining four roots are qualified by exact vector match only.
var n2Evidence = map[string]CAEvidence{
	N2RootSetupRequest: {
		ID:             "N2-SETUP-REQ-OPENAMSM-001",
		Source:         "OpenAMSM asn1c APER vectors plus a live D5 modify capture",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors: []string{
			"000003008b000a01f00a0a0001000007d100860001000088000700010000091c00",
			"00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000d04010000091d00200000091d00",
		},
		ScopeIEIDs: []int64{130, 134, 136, 139},
		Qualified:  true,
	},
	N2RootModifyRequest: {
		ID:             "N2-MODIFY-REQ-OPENAMSM-001",
		Source:         "live D5 SMF capture stored by the Mock AMF tests",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"000001008700170100a000011c0040030d4020030d40200186a0200186a0"},
		ScopeIEIDs:     []int64{135},
		Qualified:      true,
	},
	N2RootSetupResponse: {
		ID:             "N2-SETUP-RSP-OPENAMSM-001",
		Source:         "OpenAMSM asn1c APER vectors (IPv4, IPv6, multi-QFI) and env-5gc-sim#83 re-verification",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors: []string{
			"0003e00a0a0008000003e90001",
			"0003e0c0a80a010102030404010080",
			"000fe020010db8000000000000000000000001000003eb0001",
			"0003e00a141e28123456780801014090",
			"000fe020010db80000000000000000000000021020304004070fc0",
		},
		Qualified: true,
	},
	N2RootModifyResponse: {
		ID:             "N2-MODIFY-RSP-OPENAMSM-001",
		Source:         "OpenAMSM asn1c APER harness vector (pycrate cross-checked)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"100004"},
		Qualified:      true,
	},
	N2RootReleaseCommand: {
		ID:             "N2-RELEASE-CMD-OPENAMSM-001",
		Source:         "OpenAMSM asn1c APER harness vector (pycrate cross-checked)",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"10"},
		Qualified:      true,
	},
	N2RootReleaseResponse: {
		ID:             "N2-RELEASE-RSP-OPENAMSM-001",
		Source:         "OpenAMSM asn1c APER vector",
		SourceRevision: "PR #39 @ eb1169fe1d0e2e691d101908aad08ee8801da754",
		Vectors:        []string{"00"},
		Qualified:      true,
	},
}

// NASEvidenceFor returns the registered NAS evidence record for a message type.
func NASEvidenceFor(code int) (CAEvidence, bool) {
	evidence, ok := nasEvidence[code]
	return evidence, ok
}

// N2EvidenceFor returns the registered N2 evidence record for a root.
func N2EvidenceFor(root string) (CAEvidence, bool) {
	evidence, ok := n2Evidence[root]
	return evidence, ok
}

// NASQualifiedMessageType reports whether a message type has independent CA
// evidence. The caller must still prove completeness, non-duplication, non-lossy
// projection, byte-identical re-encode and in-scope IEs before reporting
// qualified=true.
func NASQualifiedMessageType(code int) bool {
	evidence, ok := nasEvidence[code]
	return ok && evidence.Qualified
}

// N2QualifiedRoot reports whether a root has independent CA evidence.
func N2QualifiedRoot(root string) bool {
	evidence, ok := n2Evidence[root]
	return ok && evidence.Qualified
}

// nasEvidenceScope is the per-message IE-name scope derived from the record's
// own vectors, plus the number of vectors that actually decoded. The scope is
// the union of IE field names present in the messages the evidenced vectors
// produce, so the registry and the runtime gate cannot drift apart.
//
// The decodedVectors count separates two very different situations that both
// used to yield an empty scope:
//
//   - a valid header-only evidence record (for example 0xD1 / 0xD4): the vectors
//     decode and simply carry no optional IEs, so the evidenced IE scope is
//     legitimately empty;
//   - evidence that is missing, invalid or unparseable: nothing can be proven,
//     so qualification must be refused.
var (
	nasScopeMu    sync.Mutex
	nasScopeCache = map[int]nasScopeEntry{}
)

type nasScopeEntry struct {
	scope          map[string]bool
	decodedVectors int
}

// nasMessageTypeOffset is the byte index of the NAS 5GSM message type: the byte
// after the extended protocol discriminator, PDU session identity and procedure
// transaction identity.
const nasMessageTypeOffset = nasHeaderLen - 1

func nasEvidenceScopeState(code int) nasScopeEntry {
	nasScopeMu.Lock()
	defer nasScopeMu.Unlock()
	if entry, ok := nasScopeCache[code]; ok {
		return entry
	}
	entry := nasScopeEntry{scope: map[string]bool{}}
	evidence, ok := nasEvidence[code]
	if ok {
		for _, raw := range evidence.decodedVectors() {
			// A vector only evidences this record when it actually is a message
			// of this type. A vector bound to the wrong record proves nothing
			// about this message type, so it neither counts as a valid vector nor
			// extends the evidenced IE scope.
			if len(raw) < nasHeaderLen || int(raw[nasMessageTypeOffset]) != code {
				continue
			}
			msg, err := message.ParseGSM(append([]byte(nil), raw...))
			if err != nil || msg == nil {
				continue
			}
			entry.decodedVectors++
			_, ies := nasProjection(code, msg)
			for _, item := range ies {
				entry.scope[item.Name] = true
			}
		}
	}
	nasScopeCache[code] = entry
	return entry
}

// nasInputWithinEvidence reports whether the current input is inside the
// evidenced scope of its message type.
//
// Qualification is refused when the record is absent, when no registered vector
// could be parsed, and when the input presents an IE that no evidenced vector
// exercises. A header-only record with a successfully parsed vector and an empty
// IE scope qualifies only an input that carries no optional IEs either. None of
// this depends on the upstream encoder agreeing with the decoder: a byte
// identical round trip outside the evidenced scope stays unqualified.
func nasInputWithinEvidence(code int, ies []IEEvidence) bool {
	evidence, ok := nasEvidence[code]
	if !ok || !evidence.Qualified {
		return false
	}
	state := nasEvidenceScopeState(code)
	if state.decodedVectors == 0 {
		// The record exists but its evidence is missing, invalid or unparseable.
		return false
	}
	for _, item := range ies {
		if !state.scope[item.Name] {
			return false
		}
	}
	return true
}

// n2EvidenceIsContainer reports whether a root is qualified per IE ID rather
// than by exact vector match.
func n2EvidenceIsContainer(evidence CAEvidence) bool {
	return len(evidence.ScopeIEIDs) > 0
}

// n2InputWithinEvidence reports whether the current input is inside the
// evidenced scope of its root: a container root must present only evidenced IE
// IDs, and a non-container root must equal an evidenced vector byte for byte.
func n2InputWithinEvidence(root string, raw []byte, ies []IEEvidence) bool {
	evidence, ok := n2Evidence[root]
	if !ok || !evidence.Qualified {
		return false
	}
	if n2EvidenceIsContainer(evidence) {
		allowed := make(map[int64]bool, len(evidence.ScopeIEIDs))
		for _, id := range evidence.ScopeIEIDs {
			allowed[id] = true
		}
		for _, item := range ies {
			if item.ID == 0 {
				continue
			}
			if !allowed[int64(item.ID)] {
				return false
			}
		}
		return true
	}
	return evidence.vectorSet()[hex.EncodeToString(raw)]
}
