package nasengine

import (
	"bytes"
	"testing"
)

// These tests exercise the reusable wire primitives without a DescriptorSet, so
// they run in the repository's default `go test ./...` gate.

func TestBitCoordinatesFollowTS24007Mapping(t *testing.T) {
	cases := []struct {
		name  string
		data  []byte
		octet int
		msb   int
		width int
		want  uint64
	}{
		// Octet 1 bit 1 is the least significant bit of the octet.
		{"one bit at bit 1", []byte{0x01}, 1, 1, 1, 1},
		{"one bit at bit 2", []byte{0x02}, 1, 2, 1, 1},
		// Bits 2..1 of octet 1 carry a two-bit value.
		{"two bits at bits 2..1", []byte{0x02}, 1, 2, 2, 2},
		// 11-bit maximum packet filters field: 8 bits of octet 1 plus bits 8..6
		// of octet 2.
		{"11-bit field 64", []byte{0x08, 0x00}, 1, 8, 11, 64},
		{"11-bit field 1024", []byte{0x80, 0x00}, 1, 8, 11, 1024},
		{"11-bit field max", []byte{0xFF, 0xE0}, 1, 8, 11, 2047},
		// A 16-bit field continues at bit 8 of the next octet.
		{"16-bit field", []byte{0x12, 0x34}, 1, 8, 16, 0x1234},
		// A field can start at a non-default most significant bit.
		{"field at bit 6", []byte{0x28}, 1, 6, 6, 0b101000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readBits(tc.data, tc.octet, tc.msb, tc.width)
			if err != nil {
				t.Fatalf("readBits: %v", err)
			}
			if got != tc.want {
				t.Fatalf("readBits = %d, want %d", got, tc.want)
			}
			// Round trip through writeBits into a zeroed buffer.
			buf := make([]byte, len(tc.data))
			writeBits(buf, tc.octet, tc.msb, tc.width, tc.want)
			reread, err := readBits(buf, tc.octet, tc.msb, tc.width)
			if err != nil {
				t.Fatalf("reread: %v", err)
			}
			if reread != tc.want {
				t.Fatalf("write/read round trip = %d, want %d", reread, tc.want)
			}
		})
	}
}

func TestReadBitsFailsClosed(t *testing.T) {
	if _, err := readBits([]byte{0x00}, 2, 8, 1); !IsCode(err, ErrTruncated) {
		t.Fatalf("read past the end = %v, want ErrTruncated", err)
	}
	if _, err := readBits([]byte{0x00}, 1, 9, 1); err == nil {
		t.Fatal("bit_msb 9 must be rejected")
	}
	if _, err := readBits([]byte{0x00}, 0, 8, 1); err == nil {
		t.Fatal("bit_octet 0 must be rejected")
	}
}

func TestIEFramingPrimitives(t *testing.T) {
	iei := uint32(0x28)
	tlv := &Field{Meta: FieldMeta{IEI: &iei, IEIWidthBits: uint32Ptr(8), Format: ieFormatTLV}}
	got, err := appendIEFrame(nil, tlv, []byte{0x03})
	if err != nil {
		t.Fatalf("TLV frame: %v", err)
	}
	if !bytes.Equal(got, []byte{0x28, 0x01, 0x03}) {
		t.Fatalf("TLV frame = %x", got)
	}

	att := uint32(0x0B)
	type1 := &Field{Meta: FieldMeta{IEI: &att, IEIWidthBits: uint32Ptr(4), Format: ieFormatTV}}
	got, err = appendIEFrame(nil, type1, []byte{0x01})
	if err != nil {
		t.Fatalf("type 1 frame: %v", err)
	}
	if !bytes.Equal(got, []byte{0xB1}) {
		t.Fatalf("type 1 frame = %x", got)
	}

	iei79 := uint32(0x79)
	tlve := &Field{Meta: FieldMeta{IEI: &iei79, IEIWidthBits: uint32Ptr(8), Format: ieFormatTLVE}}
	got, err = appendIEFrame(nil, tlve, []byte{0x01, 0x60, 0x44})
	if err != nil {
		t.Fatalf("TLV-E frame: %v", err)
	}
	if !bytes.Equal(got, []byte{0x79, 0x00, 0x03, 0x01, 0x60, 0x44}) {
		t.Fatalf("TLV-E frame = %x", got)
	}

	// Optional trailing octets: the canonical value length covers the widest
	// populated bit field.
	writer := &layoutEncoder{}
	writer.writeBits(1, 1, 1, 1)
	writer.writeBits(1, 2, 1, 1)
	writer.writeBits(4, 8, 80, 0)
	if got := writer.maxOctet(); got != 13 {
		t.Fatalf("spare octet field end = %d, want 13", got)
	}
}

func uint32Ptr(v uint32) *uint32 { return &v }

func TestOctetReaderIsBounded(t *testing.T) {
	r := newWireReader([]byte{0x01, 0x02})
	if v, err := r.readUint(2); err != nil || v != 0x0102 {
		t.Fatalf("readUint = %d, %v", v, err)
	}
	if _, err := r.readOctet(); !IsCode(err, ErrTruncated) {
		t.Fatalf("read past end = %v, want ErrTruncated", err)
	}
	r = newWireReader([]byte{0x01})
	if _, err := r.readBytes(2); !IsCode(err, ErrTruncated) {
		t.Fatalf("readBytes past end = %v, want ErrTruncated", err)
	}
}
