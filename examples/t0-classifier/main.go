// Command t0-classifier demonstrates the published T0 5GSM message-type
// discriminator used by the OpenAMSM Event Plugin.
package main

import (
	"errors"
	"fmt"

	"github.com/odango-chan/ca-client-tools/protocol/nas5gsm"
)

func main() {
	for _, n1 := range [][]byte{
		{0x2e, 0x05, 0x01, 0xd1},
		{0x2e, 0x05, 0x01, 0xc9},
		{0x2e, 0x05, 0x01, 0xd4},
		{0x2e, 0x05, 0x01},
		{0x7e, 0x05, 0x01, 0xd1},
		{0x2e, 0x05, 0x01, 0xc1},
	} {
		messageType, err := nas5gsm.ClassifyMessageType(n1)
		switch {
		case errors.Is(err, nas5gsm.ErrMalformed):
			fmt.Printf("%x: malformed: %v\n", n1, err)
		case errors.Is(err, nas5gsm.ErrUnsupported):
			fmt.Printf("%x: unsupported: %v\n", n1, err)
		case err != nil:
			fmt.Printf("%x: unexpected error: %v\n", n1, err)
		default:
			fmt.Printf("%x: message type 0x%02x\n", n1, messageType)
		}
	}
}
