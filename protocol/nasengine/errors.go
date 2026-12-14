// Package nasengine implements a DescriptorSet-driven 5GS NAS Codec Engine.
//
// The package is intentionally not a message-specific NAS parser. It loads a
// pinned ProtoBuf FileDescriptorSet that carries the 3GPP NAS wire metadata in
// typed custom options, then interprets that metadata with reusable wire
// primitives. No generated Go NAS message structs and no Free5GC NAS runtime are
// used or required.
//
// Phase B support boundary (see docs/nas-codec-engine-phase-b-20261214.md):
//   - message: PDU SESSION MODIFICATION REQUEST (0xC9), UE to network;
//   - IE formats: V, TV (full and half octet), TLV, TLV-E; LV/LV-E/T inside
//     element layouts;
//   - rule kinds: conditional, element-layout, count, length-derivation,
//     delegated-structure with a known boundary;
//   - anything else is rejected with an explicit error, never silently skipped.
package nasengine

import (
	"errors"
	"fmt"
)

// ErrorCode classifies an engine failure. Callers should use errors.As to obtain
// *Error and branch on Code; the code is stable, the message is not.
type ErrorCode string

const (
	// ErrInvalidDescriptor means the FileDescriptorSet could not be parsed or
	// does not carry the required NAS custom options.
	ErrInvalidDescriptor ErrorCode = "INVALID_DESCRIPTOR"
	// ErrDescriptorDigestMismatch means the SHA-256 of the descriptor set bytes
	// does not match the pinned identity record.
	ErrDescriptorDigestMismatch ErrorCode = "DESCRIPTOR_DIGEST_MISMATCH"
	// ErrUnsupportedSchemaVersion means the schema version is not understood.
	ErrUnsupportedSchemaVersion ErrorCode = "UNSUPPORTED_SCHEMA_VERSION"
	// ErrUnsupportedRegistryVersion means the embedded rule registry version is
	// not understood. A newer or older registry must not be interpreted.
	ErrUnsupportedRegistryVersion ErrorCode = "UNSUPPORTED_REGISTRY_VERSION"
	// ErrUnknownEPD means no message descriptor is indexed for the wire EPD.
	ErrUnknownEPD ErrorCode = "UNKNOWN_EPD"
	// ErrUnknownMessageType means the EPD group is known but the message type
	// code has no message descriptor.
	ErrUnknownMessageType ErrorCode = "UNKNOWN_MESSAGE_TYPE"
	// ErrTruncated means the input ended before a declared field, length
	// indicator or element ended.
	ErrTruncated ErrorCode = "TRUNCATED"
	// ErrInvalidLength means a length indicator disagrees with the framing that
	// contains it.
	ErrInvalidLength ErrorCode = "INVALID_LENGTH"
	// ErrMissingMandatory means a mandatory field/element could not be decoded
	// or encoded.
	ErrMissingMandatory ErrorCode = "MISSING_MANDATORY"
	// ErrUnknownIEI means an information element identifier is not declared for
	// the message. The engine fails closed instead of invoking a heuristic skip
	// rule.
	ErrUnknownIEI ErrorCode = "UNKNOWN_IEI"
	// ErrDuplicateIE means a non-repeatable IE occurred more than once.
	ErrDuplicateIE ErrorCode = "DUPLICATE_IE"
	// ErrUnsupportedFormat means the IE format is not implemented.
	ErrUnsupportedFormat ErrorCode = "UNSUPPORTED_FORMAT"
	// ErrUnsupportedRule means a rule kind, layout step kind or operand kind
	// that the engine does not implement is referenced by metadata that the
	// requested operation actually needs.
	ErrUnsupportedRule ErrorCode = "UNSUPPORTED_RULE"
	// ErrIncompleteRule means the schema records a rule as INCOMPLETE. Such a
	// rule must fail closed; it is never interpreted as success.
	ErrIncompleteRule ErrorCode = "INCOMPLETE_RULE"
	// ErrDelegationRequired means a delegated structure is needed but the engine
	// does not implement a generic handler for its boundary.
	ErrDelegationRequired ErrorCode = "DELEGATION_REQUIRED"
	// ErrMissingContext means an EXECUTABLE_WITH_CONTEXT condition needs a
	// caller-supplied context key that was not provided. The engine never
	// defaults such a decision.
	ErrMissingContext ErrorCode = "MISSING_CONTEXT"
	// ErrConditionViolation means a decoded/encoded field contradicts its
	// conditional-presence or direction rule.
	ErrConditionViolation ErrorCode = "CONDITION_VIOLATION"
	// ErrValueRange means a numeric field is outside the range declared by the
	// schema.
	ErrValueRange ErrorCode = "VALUE_RANGE"
	// ErrFixedBits means a spare/reserved bit region did not carry the declared
	// value.
	ErrFixedBits ErrorCode = "FIXED_BITS"
	// ErrTrailingOctets means bytes remain after the declared content ended.
	ErrTrailingOctets ErrorCode = "TRAILING_OCTETS"
	// ErrNotNASMessage means the ProtoBuf message descriptor is not a NAS
	// message known to the loaded DescriptorSet.
	ErrNotNASMessage ErrorCode = "NOT_A_NAS_MESSAGE"
	// ErrOneofSelection means a oneof discriminator did not select exactly one
	// member.
	ErrOneofSelection ErrorCode = "ONEOF_SELECTION"
	// ErrInvalidIEIWidth means an IEI width other than 4 or 8 bits was declared.
	ErrInvalidIEIWidth ErrorCode = "INVALID_IEI_WIDTH"
	// ErrInvalidMessage means a message cannot be encoded because a value is
	// inconsistent with the schema.
	ErrInvalidMessage ErrorCode = "INVALID_MESSAGE"
	// ErrHeaderMismatch means EPD/message-type values in the ProtoBuf message do
	// not match the message descriptor metadata.
	ErrHeaderMismatch ErrorCode = "HEADER_MISMATCH"
)

// Error is the engine's structured error. Offset is the 0-based octet offset in
// the NAS input where the failure was detected, or -1 when not applicable.
// RuleID/Field/ContextKey/Message identify the failing metadata where known.
type Error struct {
	Code       ErrorCode
	Message    string
	Offset     int
	RuleID     string
	RuleKind   string
	Field      string
	ContextKey string
	MessageTy  string
	Err        error
}

func (e *Error) Error() string {
	parts := string(e.Code)
	if e.MessageTy != "" {
		parts += " message=" + e.MessageTy
	}
	if e.Field != "" {
		parts += " field=" + e.Field
	}
	if e.RuleID != "" {
		parts += " rule=" + e.RuleID
	}
	if e.RuleKind != "" {
		parts += " kind=" + e.RuleKind
	}
	if e.ContextKey != "" {
		parts += " context_key=" + e.ContextKey
	}
	if e.Message != "" {
		parts += ": " + e.Message
	}
	if e.Offset >= 0 {
		parts += fmt.Sprintf(" (offset %d)", e.Offset)
	}
	if e.Err != nil {
		parts += ": " + e.Err.Error()
	}
	return parts
}

func (e *Error) Unwrap() error { return e.Err }

// Is makes errors.Is(err, target) work for sentinel *Error values that carry
// only a code.
func (e *Error) Is(target error) bool {
	var other *Error
	if !errors.As(target, &other) {
		return false
	}
	return e.Code == other.Code
}

func newError(code ErrorCode, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Offset: -1}
}

// IsCode reports whether err is an engine error with the given code.
func IsCode(err error, code ErrorCode) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Code == code
	}
	return false
}

// CodeOf returns the engine error code of err, or "" when err is not an engine
// error.
func CodeOf(err error) ErrorCode {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
