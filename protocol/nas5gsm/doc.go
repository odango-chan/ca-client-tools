// Package nas5gsm implements the scoped 5GSM NAS codec used by the Mock AMF
// SBI test peer and by Host ingress validation.
//
// The establishment slice covers the PDU Session Establishment Request
// (TS 24.501 §8.3.1, message type 0xC1) and the IEs needed by the
// OpenAMSM PDU session establishment path:
//
//   - PDU session identity (octet 2)
//   - Procedure transaction identity (octet 3)
//   - Integrity protection maximum data rate (mandatory, 2 octets)
//   - PDU Session Type (optional TV, IEI 0x9)
//   - SSC Mode (optional TV, IEI 0xA)
//   - Extended protocol configuration options (optional TLV-E, IEI 0x7B)
//
// The release slice covers the header-only PDU Session Release
// Request/Command/Complete (0xD1/0xD3/0xD4). The modification slice covers
// the PDU Session Modification Request (0xC9) with Requested QoS flow
// descriptions, the Modification Command (0xCB) with Authorized QoS flow
// descriptions, and the header-only Modification Complete (0xCC). Requested
// QoS rules and every unsupported IE fail closed.
//
// ClassifyMessageType is the T0 pre-selection discriminator used by the
// OpenAMSM Event Plugin. It validates only the four-octet 5GSM header (length,
// EPD and octet 3) and returns 0xC9, 0xD1 or 0xD4; it never decodes IEs.
//
// Unknown optional IEs and malformed lengths fail closed. This package is a
// protocol codec only: it performs no I/O, holds no state, is not an Agent
// tool and does not authorize any NF mutation.
//
// A zero PduSessionType or SSCMode means "IE absent". Encoding an absent IE
// omits it; decoding an absent IE leaves the zero value, so Encode(Decode(b))
// preserves the supported semantic projection.
package nas5gsm
