package nas5gsm

import "fmt"

// ClassifyMessageType returns the 5GSM message type discriminator of a
// minimally valid N1/5GSM message.
//
// It validates only the 5GSM header contract needed for T0 pre-selection:
//
//   - n1 has at least four octets;
//   - n1[0] is the 5GSM extended protocol discriminator 0x2e;
//   - n1[3] is the 5GSM message type.
//
// It returns n1[3] when that octet is 0xC9 (PDU Session Modification
// Request), 0xD1 (PDU Session Release Request) or 0xD4 (PDU Session Release
// Complete). Short input and a wrong extended protocol discriminator wrap
// ErrMalformed; any other message type wraps ErrUnsupported. Callers decide
// which of the supported types their operation accepts. Error text is
// diagnostic only: callers must use errors.Is and must not parse the message.
//
// ClassifyMessageType does not mutate, copy or retain n1, does not decode NAS
// information elements and produces no business fields. It performs no I/O,
// invokes no Owner or Provider and has no side effects. It is a library-level
// pre-selection helper, not an Agent Tool, Capability or Provider Callable.
func ClassifyMessageType(n1 []byte) (uint8, error) {
	if len(n1) < 4 {
		return 0, fmt.Errorf("%w: n1 length %d shorter than the 4-octet 5GSM header", ErrMalformed, len(n1))
	}
	if n1[0] != ExtendedProtocolDiscriminator5GSM {
		return 0, fmt.Errorf("%w: extended protocol discriminator 0x%02x is not 5GSM", ErrMalformed, n1[0])
	}

	messageType := n1[3]
	switch messageType {
	case MessageTypePDUSessionModificationRequest,
		MessageTypePDUSessionReleaseRequest,
		MessageTypePDUSessionReleaseComplete:
		return messageType, nil
	default:
		return 0, fmt.Errorf("%w: message type 0x%02x is outside the supported T0 discriminators", ErrUnsupported, messageType)
	}
}
