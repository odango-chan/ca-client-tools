package providerapp

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
)

// TestCodecResponsePreservesExactIntegers is the R2 boundary proof. The Provider
// parse entry point must never round a JSON integer through float64: every value
// below, including 2^53+1, must survive a re-serialization byte for byte.
func TestCodecResponsePreservesExactIntegers(t *testing.T) {
	numbers := []string{
		"0",
		"1",
		"9007199254740991", // 2^53-1, largest exact float64 integer
		"9007199254740992", // 2^53
		"9007199254740993", // 2^53+1, NOT representable as float64
		"9223372036854775807",
		"-9223372036854775808",
	}
	for _, number := range numbers {
		raw := []byte(`{"value":` + number + `}`)
		object, err := codecResponse(raw)
		if err != nil {
			t.Fatalf("codecResponse(%s): %v", number, err)
		}
		if _, ok := object["value"].(json.Number); !ok {
			t.Fatalf("value %s is %T, want json.Number", number, object["value"])
		}
		encoded, err := json.Marshal(object)
		if err != nil {
			t.Fatalf("marshal %s: %v", number, err)
		}
		if string(encoded) != string(raw) {
			t.Fatalf("precision lost: %s -> %s", raw, encoded)
		}
	}
}

func TestCodecResponseRejectsInvalidDocuments(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty document", ""},
		{"whitespace only", "   \n\t "},
		{"non-object top level array", `[{"value":1}]`},
		{"non-object top level string", `"plain"`},
		{"non-object top level number", `123`},
		{"non-object top level null", `null`},
		{"trailing second JSON value", `{"value":1}{"value":2}`},
		{"trailing garbage", `{"value":1} trailing`},
		{"malformed", `{"value":`},
		{"duplicate key", `{"value":1,"value":2}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := codecResponse([]byte(testCase.raw)); err == nil {
				t.Fatalf("codecResponse accepted %q", testCase.raw)
			}
		})
	}
}

// TestCodecProviderResponseCarriesExactNumbers proves both Codec handlers return
// the same number-preserving document that was validated: the Response fields are
// json.Number, never float64.
func TestCodecProviderResponseCarriesExactNumbers(t *testing.T) {
	nasVector := []byte{0x2e, 0x05, 0x01, 0xd1}
	nasServer := hostArtifactServer(t, "application/vnd.3gpp.5gnas", "n1Message", nasVector)
	nasRuntime := codecRuntime(t, nasServer, true)
	nasResult, err := nasRuntime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-nas-precision", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	})
	if err != nil {
		t.Fatalf("NAS invoke: %v", err)
	}
	nasResponse, ok := nasResult.Response.(map[string]any)
	if !ok {
		t.Fatalf("NAS response = %#v", nasResult.Response)
	}
	if _, isNumber := nasResponse["messageTypeCode"].(json.Number); !isNumber {
		t.Fatalf("NAS messageTypeCode is %T, want json.Number", nasResponse["messageTypeCode"])
	}
	if _, isNumber := nasResponse["rawLength"].(json.Number); !isNumber {
		t.Fatalf("NAS rawLength is %T, want json.Number", nasResponse["rawLength"])
	}

	// One evidenced SetupRequest vector: small integers only, but the same parse
	// path must be in force.
	setupRequest, err := hex.DecodeString("00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000700010000091d00")
	if err != nil {
		t.Fatalf("vector: %v", err)
	}
	n2Server := hostArtifactServer(t, "application/vnd.3gpp.ngap", "n2Message", setupRequest)
	n2Runtime := codecRuntime(t, n2Server, true)
	n2Result, err := n2Runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2-precision", map[string]any{
		"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
		"n2_root": "PDUSessionResourceSetupRequestTransfer",
	})
	if err != nil {
		t.Fatalf("N2 invoke: %v", err)
	}
	n2Response, ok := n2Result.Response.(map[string]any)
	if !ok {
		t.Fatalf("N2 response = %#v", n2Result.Response)
	}
	projection, _ := n2Response["projection"].(map[string]any)
	ambr, _ := projection["sessionAmbr"].(map[string]any)
	if _, isNumber := ambr["downlink"].(json.Number); !isNumber {
		t.Fatalf("N2 downlink is %T, want json.Number", ambr["downlink"])
	}
	// The exact decimal form must survive: a float64 would print as 1e+06.
	if got := fmt.Sprint(ambr["downlink"]); got != "1000000" {
		t.Fatalf("N2 downlink = %s, want 1000000", got)
	}
}
