package nasengine

// This file contains the reusable NAS wire primitives. All higher layers
// (message framing, IE framing, element layouts, nested values) are expressed in
// terms of these primitives; no message-specific byte arithmetic lives outside
// this file and the generic interpreters.

// bitOffset converts the schema bit coordinate (1-based octet, 1-based bit
// number where 1 is the least significant bit of the octet and 8 the most
// significant bit) to a 0-based offset counted from the most significant bit of
// the first octet. Bits are consumed from the most significant bit towards bit 1
// of the octet and then from bit 8 of every following octet, matching the
// TS 24.007 clause 11.2.1.1 mapping declared by the schema.
func bitOffset(octet, msb int) int {
	return (octet-1)*8 + (8 - msb)
}

func bitCapacity(octets int) int { return octets * 8 }

// readBits reads width bits from data at the declared coordinates.
func readBits(data []byte, octet, msb, width int) (uint64, error) {
	if octet < 1 {
		return 0, newError(ErrInvalidDescriptor, "bit_octet must be >= 1, got %d", octet)
	}
	if msb < 1 || msb > 8 {
		return 0, newError(ErrInvalidDescriptor, "bit_msb must be in 1..8, got %d", msb)
	}
	if width < 0 {
		return 0, newError(ErrInvalidDescriptor, "negative bit width")
	}
	if width == 0 {
		return 0, nil
	}
	start := bitOffset(octet, msb)
	if start+width > bitCapacity(len(data)) {
		return 0, &Error{Code: ErrTruncated, Offset: start / 8,
			Message: "bit field exceeds the available value octets"}
	}
	var v uint64
	for k := 0; k < width; k++ {
		i := start + k
		octetIndex := i / 8
		bitFromMSB := i % 8
		if data[octetIndex]&(1<<uint(7-bitFromMSB)) != 0 {
			v |= 1 << uint(width-1-k)
		}
	}
	return v, nil
}

// writeBits writes width bits of v into buf at the declared coordinates. The
// buffer must already be large enough.
func writeBits(buf []byte, octet, msb, width int, v uint64) {
	if width == 0 {
		return
	}
	start := bitOffset(octet, msb)
	for k := 0; k < width; k++ {
		i := start + k
		octetIndex := i / 8
		bitFromMSB := i % 8
		mask := byte(1 << uint(7-bitFromMSB))
		if v&(1<<uint(width-1-k)) != 0 {
			buf[octetIndex] |= mask
		} else {
			buf[octetIndex] &^= mask
		}
	}
}

// ensureBits grows the buffer so that width bits at the declared coordinates
// fit.
func ensureBits(buf []byte, octet, msb, width int) []byte {
	if width == 0 {
		return buf
	}
	need := (bitOffset(octet, msb) + width + 7) / 8
	return ensureOctets(buf, need)
}

func ensureOctets(buf []byte, n int) []byte {
	if len(buf) >= n {
		return buf
	}
	grown := make([]byte, n)
	copy(grown, buf)
	return grown
}

// wireReader is a bounded octet reader with position-aware errors.
type wireReader struct {
	data []byte
	pos  int
}

func newWireReader(data []byte) *wireReader { return &wireReader{data: data} }

func (r *wireReader) posOr0() int { return r.pos }

func (r *wireReader) remaining() int { return len(r.data) - r.pos }

func (r *wireReader) readOctet() (byte, error) {
	if r.pos >= len(r.data) {
		return 0, &Error{Code: ErrTruncated, Offset: r.pos, Message: "expected one octet, input ended"}
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *wireReader) readUint(octets int) (uint64, error) {
	if octets <= 0 || octets > 8 {
		return 0, newError(ErrInvalidDescriptor, "unsupported integer width %d", octets)
	}
	if r.remaining() < octets {
		return 0, &Error{Code: ErrTruncated, Offset: r.pos, Message: "length indicator/value exceeds input"}
	}
	var v uint64
	for i := 0; i < octets; i++ {
		v = (v << 8) | uint64(r.data[r.pos+i])
	}
	r.pos += octets
	return v, nil
}

func (r *wireReader) readBytes(n int) ([]byte, error) {
	if n < 0 {
		return nil, newError(ErrInvalidLength, "negative octet count")
	}
	if r.remaining() < n {
		return nil, &Error{Code: ErrTruncated, Offset: r.pos, Message: "declared length exceeds the available input"}
	}
	out := make([]byte, n)
	copy(out, r.data[r.pos:r.pos+n])
	r.pos += n
	return out, nil
}

// writeUint appends the big-endian integer in octets bytes.
func writeUint(buf []byte, v uint64, octets int) []byte {
	for i := octets - 1; i >= 0; i-- {
		buf = append(buf, byte(v>>uint(i*8)))
	}
	return buf
}
