package nas5gsm

import (
	"bytes"
	"errors"
	"testing"
)

func TestClassifyMessageTypeSupportedVectors(t *testing.T) {
	cases := []struct {
		name string
		hex  string
		want uint8
	}{
		{"modification request", "2e0501c9", MessageTypePDUSessionModificationRequest},
		{"release request", "2e0501d1", MessageTypePDUSessionReleaseRequest},
		{"release complete", "2e0501d4", MessageTypePDUSessionReleaseComplete},
		{"release request with trailing ies", "2e0501d1ffffffff", MessageTypePDUSessionReleaseRequest},
		{"release complete with trailing ies", "2e0507d4ff", MessageTypePDUSessionReleaseComplete},
		// Only octet 3 selects the message type; PSI and PTI are not
		// interpreted by this discriminator.
		{"zero psi and pti", "2e0000d1", MessageTypePDUSessionReleaseRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ClassifyMessageType(mustHex(t, tc.hex))
			if err != nil {
				t.Fatalf("ClassifyMessageType(%s): unexpected error: %v", tc.hex, err)
			}
			if got != tc.want {
				t.Fatalf("ClassifyMessageType(%s) = 0x%02x, want 0x%02x", tc.hex, got, tc.want)
			}
		})
	}
}

func TestClassifyMessageTypeRejectsShortInput(t *testing.T) {
	cases := []struct {
		name string
		hex  string
	}{
		{"nil", ""},
		{"one octet", "2e"},
		{"two octets", "2e05"},
		{"three octets", "2e0501"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ClassifyMessageType(mustHex(t, tc.hex))
			if got != 0 {
				t.Fatalf("ClassifyMessageType(%s) = 0x%02x, want 0", tc.hex, got)
			}
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, want errors.Is %v", tc.hex, err, ErrMalformed)
			}
			if errors.Is(err, ErrUnsupported) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, must not also match ErrUnsupported", tc.hex, err)
			}
		})
	}
}

func TestClassifyMessageTypeRejectsWrongEPD(t *testing.T) {
	cases := []struct {
		name string
		hex  string
	}{
		{"epd 0x7e", "7e0501d1"},
		{"epd 0x2f", "2f0501d1"},
		{"epd zero", "000501d1"},
		{"epd is a message type", "d10501d1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ClassifyMessageType(mustHex(t, tc.hex))
			if got != 0 {
				t.Fatalf("ClassifyMessageType(%s) = 0x%02x, want 0", tc.hex, got)
			}
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, want errors.Is %v", tc.hex, err, ErrMalformed)
			}
			if errors.Is(err, ErrUnsupported) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, must not also match ErrUnsupported", tc.hex, err)
			}
		})
	}
}

func TestClassifyMessageTypeRejectsUnknownAndUnsupportedTypes(t *testing.T) {
	cases := []struct {
		name string
		hex  string
	}{
		{"establishment request", "2e0501c1"},
		{"establishment accept", "2e0501c2"},
		{"modification reject", "2e0501ca"},
		{"release reject", "2e0501d2"},
		{"type zero", "2e050100"},
		{"type 0xff", "2e0501ff"},
		{"epd in message type octet", "2e05012e"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ClassifyMessageType(mustHex(t, tc.hex))
			if got != 0 {
				t.Fatalf("ClassifyMessageType(%s) = 0x%02x, want 0", tc.hex, got)
			}
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, want errors.Is %v", tc.hex, err, ErrUnsupported)
			}
			if errors.Is(err, ErrMalformed) {
				t.Fatalf("ClassifyMessageType(%s) error = %v, must not also match ErrMalformed", tc.hex, err)
			}
		})
	}
}

func TestClassifyMessageTypeDoesNotMutateInput(t *testing.T) {
	messages := [][]byte{
		mustHex(t, "2e0501c9"),
		mustHex(t, "2e0501d1"),
		mustHex(t, "2e0501d4"),
		mustHex(t, "2e0501d1deadbeef"),
		mustHex(t, "7e0501d1"),
		mustHex(t, "2e0501c1"),
		mustHex(t, "2e0501"),
	}
	for _, msg := range messages {
		before := append([]byte(nil), msg...)
		if _, err := ClassifyMessageType(msg); err != nil && !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("ClassifyMessageType(%x): unexpected error class: %v", msg, err)
		}
		if !bytes.Equal(msg, before) {
			t.Fatalf("ClassifyMessageType mutated input: got %x, want %x", msg, before)
		}
	}
}

// TestClassifyMessageTypeDoesNotRetainInput proves the result is a value, not
// an alias into the caller's buffer: overwriting the whole input after the
// call cannot change the returned discriminator or a later result.
func TestClassifyMessageTypeDoesNotRetainInput(t *testing.T) {
	msg := mustHex(t, "2e0501d1")
	got, err := ClassifyMessageType(msg)
	if err != nil {
		t.Fatalf("ClassifyMessageType: %v", err)
	}
	for i := range msg {
		msg[i] = 0xff
	}
	if got != MessageTypePDUSessionReleaseRequest {
		t.Fatalf("returned discriminator changed after input overwrite: 0x%02x", got)
	}
	if _, err := ClassifyMessageType(msg); !errors.Is(err, ErrMalformed) {
		t.Fatalf("later call error = %v, want errors.Is %v", err, ErrMalformed)
	}
}

func TestClassifyMessageTypeErrorVocabulary(t *testing.T) {
	if !errors.Is(ErrMalformed, ErrMalformed) || !errors.Is(ErrUnsupported, ErrUnsupported) {
		t.Fatal("sentinel errors must match themselves via errors.Is")
	}
	if errors.Is(ErrMalformed, ErrUnsupported) {
		t.Fatal("ErrMalformed and ErrUnsupported must be distinct sentinels")
	}
}
