package codec

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/free5gc/nas/message"
)

const (
	nasEPD5GSM   = 0x2e
	nasHeaderLen = 4
	nasPSIMin    = 1
	nasPSIMax    = 15
	nasPTIMax    = 254
)

// nasIEMeta is the framing subset of one optional Release Request IE. It is
// derived from the pinned Free5GC NAS v1.3.1 PDUSessRelReq declaration; it is
// not a second decoder and never supplies a semantic projection.
type nasIEMeta struct {
	IEI     int
	Framing string // "TV" or "TLV-E"
	Size    int    // complete IE length for TV, zero for length-prefixed forms
}

var releaseRequestOptionalIEs = map[int]nasIEMeta{
	0x59: {IEI: 0x59, Framing: "TV", Size: 2},    // Cause5GSM, TV 2B
	0x7b: {IEI: 0x7b, Framing: "TLV-E", Size: 0}, // ExtendedProtCfgOpts, TLV-E
}

// DecodeReleaseRequest decodes exactly one NAS 5GSM PDU Session Release Request.
// The input buffer is never mutated or retained; Raw is a private copy.
//
// The first public batch is the header-only 0xD1 vector. Optional IEs that the
// upstream decoder understands are structurally accepted, but they are outside
// the frozen first-batch projection: the result is NOT_QUALIFIED rather than a
// silently dropped IE.
func DecodeReleaseRequest(input []byte) DecodeResult {
	raw := append([]byte(nil), input...)
	result := DecodeResult{
		Status:       StatusInvalid,
		MessageType:  MessageTypeUnknown,
		Raw:          raw,
		RawLength:    len(raw),
		RawPreserved: true,
		TotalBits:    len(raw) * 8,
		IEToDo:       []int{},
	}
	result.Diagnostics = append(result.Diagnostics, diagnostic(DiagRawBytesPreserved, "raw_bytes_preserved"))

	if len(raw) < nasHeaderLen {
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}
	if raw[0] != nasEPD5GSM {
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASHeaderInvalid, "nas_header_invalid"))
		return result
	}
	psi := int(raw[1])
	pti := int(raw[2])
	if psi < nasPSIMin || psi > nasPSIMax || pti > nasPTIMax {
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASHeaderInvalid, "nas_header_invalid"))
		return result
	}

	// The header is accepted; every non-INVALID outcome carries it.
	result.Header = &NASHeader{
		ExtendedProtocolDiscriminator: nasEPD5GSM,
		PDUSessionIdentity:            psi,
		ProcedureTransactionIdentity:  pti,
	}
	result.StructuralParse = true
	result.ConsumedBits = 32

	messageTypeCode := int(raw[3])
	if messageTypeCode == MessageTypeCodeReleaseComplete {
		// Known 5GSM type, but explicitly outside this Capability's profile.
		result.Status = StatusUnsupportedMessage
		result.MessageType = MessageTypeReleaseComplete
		result.MessageTypeCode = MessageTypeCodeReleaseComplete
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagMessageTypeOutOfScope, "message_type_out_of_scope"))
		return result
	}
	if messageTypeCode != MessageTypeCodeReleaseRequest {
		result.Status = StatusUnsupportedMessage
		result.MessageType = MessageTypeUnknown
		result.MessageTypeCode = messageTypeCode
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagMessageTypeUnknown, "message_type_unknown"))
		return result
	}

	result.MessageType = MessageTypeReleaseRequest
	result.MessageTypeCode = MessageTypeCodeReleaseRequest

	// A structural IEI walk rejects unknown, duplicate and truncated IEs before
	// the upstream decoder can silently skip them.
	if issue := scanReleaseRequest(raw); issue != nil {
		result.Status = issue.status
		result.Diagnostics = append(result.Diagnostics, issue.diag)
		if issue.status == StatusUnsupportedIE || issue.status == StatusDuplicateIE {
			result.ConsumedBits = issue.consumedBits
		} else {
			result.MessageType = MessageTypeUnknown
			result.MessageTypeCode = 0
			result.Header = nil
			result.StructuralParse = false
			result.ConsumedBits = 0
		}
		return result
	}

	// The header-only vector is the only fully qualified first-batch profile.
	if len(raw) > nasHeaderLen {
		result.Status = StatusNotQualified
		result.Complete = true
		result.ProjectionValid = true
		result.ConsumedBits = result.TotalBits
		result.ReencodeEligible, result.ReencodeVerified = reencodeMatches(raw)
		if result.ReencodeVerified {
			result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASNotQualified, "nas_not_qualified"))
		} else {
			result.ReencodeEligible = false
			result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASRoundTripMismatch, "nas_round_trip_mismatch"))
		}
		return result
	}

	msg, err := message.ParseGSM(append([]byte(nil), raw...))
	if err != nil {
		var nasErr *message.Error
		if errors.As(err, &nasErr) && len(nasErr.IEToDoList) > 0 {
			result.Status = StatusPartial
			result.Complete = false
			result.StructuralParse = true
			result.ProjectionValid = msg != nil
			result.IEToDo = append([]int(nil), toInts(nasErr.IEToDoList)...)
			result.ConsumedBits = result.TotalBits
			result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASIEToDo, "nas_ie_todo"))
			return result
		}
		result.Status = StatusInvalid
		result.MessageType = MessageTypeUnknown
		result.MessageTypeCode = 0
		result.Header = nil
		result.StructuralParse = false
		result.ConsumedBits = 0
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}
	if msg == nil {
		result.Status = StatusInvalid
		result.MessageType = MessageTypeUnknown
		result.MessageTypeCode = 0
		result.Header = nil
		result.StructuralParse = false
		result.ConsumedBits = 0
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASLengthInvalid, "nas_length_invalid"))
		return result
	}

	result.Complete = true
	result.ProjectionValid = true
	if eligible, verified := reencodeMatchesWith(raw, msg); !verified || !eligible {
		result.Status = StatusNotQualified
		result.ConsumedBits = result.TotalBits
		result.Diagnostics = append(result.Diagnostics, diagnostic(DiagNASRoundTripMismatch, "nas_round_trip_mismatch"))
		return result
	}

	result.Status = StatusSuccess
	result.Qualified = true
	result.ReencodeEligible = true
	result.ReencodeVerified = true
	result.ConsumedBits = result.TotalBits
	return result
}

type scanIssue struct {
	status       Status
	diag         Diagnostic
	consumedBits int
}

// scanReleaseRequest walks the optional IE framing of a 0xD1 message. It is not
// a decoder: it only proves the message is framed exactly and reports the first
// unsupported or duplicate IE.
func scanReleaseRequest(raw []byte) *scanIssue {
	offset := nasHeaderLen
	seen := make(map[int]bool)
	for offset < len(raw) {
		start := offset
		ieiByte := int(raw[offset])
		offset++
		iei := ieiByte
		if ieiByte >= 0x80 {
			iei = ieiByte & 0xf0
		}
		meta, ok := releaseRequestOptionalIEs[iei]
		if !ok {
			return &scanIssue{
				status:       StatusUnsupportedIE,
				diag:         diagnosticIEI(DiagNASUnknownIEI, "nas_unknown_iei", iei, start),
				consumedBits: start * 8,
			}
		}
		if seen[iei] {
			return &scanIssue{
				status:       StatusDuplicateIE,
				diag:         diagnosticIEI(DiagNASDuplicateIEI, "nas_duplicate_iei", iei, start),
				consumedBits: start * 8,
			}
		}
		seen[iei] = true

		switch meta.Framing {
		case "TV":
			valueBytes := meta.Size - 1
			if valueBytes < 0 || offset+valueBytes > len(raw) {
				return &scanIssue{
					status: StatusInvalid,
					diag:   diagnosticIEI(DiagNASLengthInvalid, "nas_length_invalid", iei, start),
				}
			}
			offset += valueBytes
		case "TLV-E":
			length, ok := readLength(raw, &offset, 2)
			if !ok || length < 0 || offset+length > len(raw) {
				return &scanIssue{
					status: StatusInvalid,
					diag:   diagnosticIEI(DiagNASLengthInvalid, "nas_length_invalid", iei, start),
				}
			}
			offset += length
		default:
			return &scanIssue{
				status: StatusInvalid,
				diag:   diagnosticIEI(DiagNASLengthInvalid, "nas_length_invalid", iei, start),
			}
		}
	}
	if offset != len(raw) {
		return &scanIssue{status: StatusInvalid, diag: diagnostic(DiagNASLengthInvalid, "nas_length_invalid")}
	}
	return nil
}

func readLength(raw []byte, offset *int, octets int) (int, bool) {
	if *offset+octets > len(raw) {
		return 0, false
	}
	if octets == 1 {
		length := int(raw[*offset])
		*offset++
		return length, true
	}
	length := int(binary.BigEndian.Uint16(raw[*offset : *offset+2]))
	*offset += 2
	return length, true
}

func reencodeMatches(raw []byte) (bool, bool) {
	msg, err := message.ParseGSM(append([]byte(nil), raw...))
	if err != nil || msg == nil {
		return false, false
	}
	return reencodeMatchesWith(raw, msg)
}

func reencodeMatchesWith(raw []byte, msg message.GSMMessage) (bool, bool) {
	out, err := msg.MarshalBinary()
	if err != nil {
		return false, false
	}
	if !bytes.Equal(out, raw) {
		return false, false
	}
	return true, true
}

func toInts(values []byte) []int {
	result := make([]int, 0, len(values))
	for _, value := range values {
		result = append(result, int(value))
	}
	return result
}

// DecodeReleaseRequestFacade is the named entry point used by tests and the
// Provider handler. It keeps the facade intentionally local to one profile.
func DecodeReleaseRequestFacade(input []byte) (DecodeResult, error) {
	if len(input) == 0 {
		return DecodeResult{}, &EncodeError{Code: "CODEC_EMPTY_INPUT", Message: "empty NAS input"}
	}
	return DecodeReleaseRequest(input), nil
}
