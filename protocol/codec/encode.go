package codec

import (
	"fmt"

	"github.com/free5gc/nas/message"
	"github.com/free5gc/ngap/aper"
)

// EncodeNAS5GSM is the trusted Encode helper of the NAS 5GSM facade. It is used
// by Mock AMF and test integration code to build N1 messages; it is not an
// Agent-facing mutation Capability and is never registered as a Callable. The
// result is the canonical encoding of the pinned Free5GC message value.
func EncodeNAS5GSM(value message.GSMMessage) ([]byte, error) {
	if value == nil {
		return nil, &EncodeError{Code: "CODEC_NIL_VALUE", Message: "NAS message is required"}
	}
	encoded, err := value.MarshalBinary()
	if err != nil {
		return nil, &EncodeError{Code: "CODEC_ENCODE_FAILED", Message: err.Error()}
	}
	return encoded, nil
}

// N2RootValue is the APER write surface every generated N2 root implements.
type N2RootValue interface {
	Write(*aper.PerBitData) error
}

// EncodeN2Transfer is the trusted Encode helper of the N2 SM Transfer facade.
// The root must be one of the six frozen roots: the helper never guesses a root
// from the value. It is not an Agent-facing mutation Capability.
func EncodeN2Transfer(root string, value N2RootValue) ([]byte, error) {
	if _, ok := n2RootProfiles[root]; !ok {
		return nil, &EncodeError{Code: "CODEC_ROOT_UNKNOWN", Message: fmt.Sprintf("unsupported N2 root %q", root)}
	}
	if value == nil {
		return nil, &EncodeError{Code: "CODEC_NIL_VALUE", Message: "N2 root value is required"}
	}
	pd := aper.NewPerBitData(nil)
	if err := value.Write(pd); err != nil {
		return nil, &EncodeError{Code: "CODEC_ENCODE_FAILED", Message: err.Error()}
	}
	return pd.Bytes(), nil
}
