// Package codec provides the CA NAS-only codec facade used by the Provider
// 2.0.0 Codec READ operation.
//
// Scope is deliberately narrow: one NAS 5GSM message type, PDU Session Release
// Request (0xD1), is structurally decoded through the pinned Free5GC NAS
// module. The package performs no network I/O, owns no business state, starts
// no worker process and never substitutes a re-encoded payload for the raw
// bytes supplied by the Host Artifact Store. NGAP/N2 and Encode are out of
// scope for this Capability.
package codec

import "fmt"

// Status is the declared outcome of one Codec READ decode.
type Status string

const (
	StatusSuccess            Status = "SUCCESS"
	StatusPartial            Status = "PARTIAL"
	StatusUnsupportedMessage Status = "UNSUPPORTED_MESSAGE"
	StatusUnsupportedIE      Status = "UNSUPPORTED_IE"
	StatusDuplicateIE        Status = "DUPLICATE_IE"
	StatusInvalid            Status = "INVALID"
	StatusNotQualified       Status = "NOT_QUALIFIED"
)

// Message type names fixed by the public Output Schema.
const (
	MessageTypeReleaseRequest  = "PDU_SESSION_RELEASE_REQUEST"
	MessageTypeReleaseComplete = "PDU_SESSION_RELEASE_COMPLETE"
	MessageTypeUnknown         = "UNKNOWN"
)

// NAS message type codes in scope.
const (
	MessageTypeCodeReleaseRequest  = 0xd1
	MessageTypeCodeReleaseComplete = 0xd4
)

// Stable diagnostic codes fixed by the public Output Schema.
const (
	DiagNASHeaderInvalid      = "NAS_HEADER_INVALID"
	DiagNASLengthInvalid      = "NAS_LENGTH_INVALID"
	DiagMessageTypeUnknown    = "MESSAGE_TYPE_UNKNOWN"
	DiagMessageTypeOutOfScope = "MESSAGE_TYPE_OUT_OF_SCOPE"
	DiagNASUnknownIEI         = "NAS_UNKNOWN_IEI"
	DiagNASDuplicateIEI       = "NAS_DUPLICATE_IEI"
	DiagNASIEToDo             = "NAS_IE_TODO"
	DiagNASNotQualified       = "NAS_NOT_QUALIFIED"
	DiagNASRoundTripMismatch  = "NAS_ROUND_TRIP_MISMATCH"
	DiagRawBytesPreserved     = "RAW_BYTES_PRESERVED"
)

// Diagnostic is one non-normative, machine-readable explanation. Message text
// is never parsed by a consumer.
type Diagnostic struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	IEI     *int   `json:"iei,omitempty"`
	Offset  *int   `json:"offset,omitempty"`
}

func diagnostic(code, message string) Diagnostic {
	return Diagnostic{Code: code, Message: message}
}

func diagnosticIEI(code, message string, iei, offset int) Diagnostic {
	return Diagnostic{Code: code, Message: message, IEI: &iei, Offset: &offset}
}

// DecodeResult carries the protocol outcome. Raw is always a private copy of
// the input; the typed projection is never a replacement for those bytes.
type DecodeResult struct {
	Status           Status
	MessageType      string
	MessageTypeCode  int
	Raw              []byte
	RawLength        int
	RawPreserved     bool
	StructuralParse  bool
	ProjectionValid  bool
	Complete         bool
	Qualified        bool
	ReencodeEligible bool
	ReencodeVerified bool
	IEToDo           []int
	ConsumedBits     int
	TotalBits        int
	Diagnostics      []Diagnostic
	Header           *NASHeader
}

// NASHeader is the accepted 4-octet 5GSM header of an in-scope message.
type NASHeader struct {
	ExtendedProtocolDiscriminator int
	PDUSessionIdentity            int
	ProcedureTransactionIdentity  int
}

// EncodeError is returned only for caller-side misuse, never for a protocol
// decode outcome.
type EncodeError struct {
	Code    string
	Message string
}

func (e *EncodeError) Error() string {
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}
