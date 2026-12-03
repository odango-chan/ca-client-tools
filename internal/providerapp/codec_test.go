package providerapp

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/odango-chan/ca-client-tools/internal/provider"
)

const testArtifactToken = "art_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func hostArtifactServer(t *testing.T, mediaType, slot string, payload []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodGet && strings.HasPrefix(request.URL.EscapedPath(), "/v2/artifacts/"):
			reference := strings.TrimPrefix(request.URL.EscapedPath(), "/v2/artifacts/")
			if reference != testArtifactToken {
				http.Error(writer, "not found", http.StatusNotFound)
				return
			}
			writer.Header().Set("Content-Type", mediaType)
			writer.Header().Set("X-CA-Slot", slot)
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write(payload)
		default:
			http.Error(writer, "unexpected", http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func codecRuntime(t *testing.T, server *httptest.Server, configured bool) provider.Runtime {
	t.Helper()
	config := provider.ArtifactChannelConfig{}
	if configured {
		config = provider.ArtifactChannelConfig{
			APIVersion:        provider.ArtifactChannelAPIVersionV2,
			BaseURL:           server.URL,
			ProcessToken:      "codec-test-token",
			RequestTimeout:    2_000_000_000,
			MaxArtifactBytes:  1 << 20,
			MaxAggregateBytes: 1 << 20,
			MaxAttachments:    4,
		}
	}
	// A trusted transport must exist so the Provider process can initialize; the
	// Codec handler itself makes no remote call and this origin is never contacted.
	runtime, err := newRuntime(lookup(map[string]string{
		EnvSMFSBIOrigin: "http://127.0.0.1:1",
		EnvQueryToken:   "codec-test-query-token",
	}), config)
	if err != nil {
		t.Fatalf("newRuntime: %v", err)
	}
	t.Cleanup(runtime.Close)
	return runtime
}

func TestCodecReadRuntimeDecodesNASFamilyHeaderOnly(t *testing.T) {
	server := hostArtifactServer(t, "application/vnd.3gpp.5gnas", "n1Message", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime := codecRuntime(t, server, true)
	binding, ok := runtime.Binding("protocol.nas.5gsm.decode")
	if !ok || !binding.Available {
		t.Fatalf("codec binding = %#v", binding)
	}
	result, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-codec", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	response, ok := result.Response.(map[string]any)
	if !ok {
		t.Fatalf("response = %#v", result.Response)
	}
	if response["status"] != "SUCCESS" || fmt.Sprint(response["messageTypeCode"]) != "209" {
		t.Fatalf("response = %#v", response)
	}
	if response["messageType"] != "PDU_SESSION_RELEASE_REQUEST" || response["lifecycle"] != "RELEASE" ||
		response["direction"] != "UE_TO_NETWORK" {
		t.Fatalf("profile = %#v", response)
	}
	header, _ := response["header"].(map[string]any)
	if fmt.Sprint(header["pduSessionIdentity"]) != "5" || fmt.Sprint(header["procedureTransactionIdentity"]) != "1" {
		t.Fatalf("header = %#v", response["header"])
	}
	qualification, _ := response["qualification"].(map[string]any)
	if qualification["qualified"] != true || fmt.Sprint(qualification["consumedBits"]) != "32" {
		t.Fatalf("qualification = %#v", qualification)
	}
}

func TestCodecReadRuntimeDecodesN2SetupRequest(t *testing.T) {
	payload, err := hex.DecodeString("00000400820008080f4240200f4240008b000a01f0ac101f3d263f259100860001000088000700010000091d00")
	if err != nil {
		t.Fatalf("vector: %v", err)
	}
	server := hostArtifactServer(t, "application/vnd.3gpp.ngap", "n2Message", payload)
	runtime := codecRuntime(t, server, true)
	result, err := runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2", map[string]any{
		"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
		"n2_root": "PDUSessionResourceSetupRequestTransfer",
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	response, _ := result.Response.(map[string]any)
	if response["status"] != "SUCCESS" || response["root"] != "PDUSessionResourceSetupRequestTransfer" {
		t.Fatalf("response = %#v", response)
	}
	if response["lifecycle"] != "CREATE" || response["direction"] != "REQUEST" {
		t.Fatalf("profile = %#v", response)
	}
	projection, _ := response["projection"].(map[string]any)
	ambr, _ := projection["sessionAmbr"].(map[string]any)
	// The Provider Response carries the exact JSON number, never a float64
	// rounded value: fmt.Sprint of a float64 1000000 would be "1e+06".
	if value := fmt.Sprint(ambr["downlink"]); value != "1000000" {
		t.Fatalf("sessionAmbr = %#v (downlink=%q)", projection["sessionAmbr"], value)
	}
}

func TestCodecReadRuntimeNegativeVectors(t *testing.T) {
	cases := []struct {
		name      string
		mediaType string
		slot      string
		raw       []byte
		status    string
		diag      string
	}{
		{"truncated nas", "application/vnd.3gpp.5gnas", "n1Message", []byte{0x2e, 0x05, 0x01}, "INVALID", "NAS_LENGTH_INVALID"},
		{"unqualified nas modify reject", "application/vnd.3gpp.5gnas", "n1Message", []byte{0x2e, 0x05, 0x01, 0xca, 0x01}, "NOT_QUALIFIED", "NAS_MESSAGE_OUT_OF_EVIDENCE_SET"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := hostArtifactServer(t, testCase.mediaType, testCase.slot, testCase.raw)
			runtime := codecRuntime(t, server, true)
			result, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-codec", map[string]any{
				"n1_sm": map[string]any{"artifactRef": testArtifactToken},
			})
			if err != nil {
				t.Fatalf("invoke: %v", err)
			}
			response, _ := result.Response.(map[string]any)
			if response["status"] != testCase.status {
				t.Fatalf("status = %v, want %s", response["status"], testCase.status)
			}
			diagnostics, _ := response["diagnostics"].([]any)
			found := false
			for _, rawDiagnostic := range diagnostics {
				diagnostic, _ := rawDiagnostic.(map[string]any)
				if diagnostic["code"] == testCase.diag {
					found = true
				}
			}
			if !found {
				t.Fatalf("diagnostics = %#v, want %s", diagnostics, testCase.diag)
			}
		})
	}
}

func TestCodecReadRequiresChannelAndCorrectMediaType(t *testing.T) {
	server := hostArtifactServer(t, "application/vnd.3gpp.5gnas", "n1Message", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime := codecRuntime(t, server, false)
	if _, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-codec", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	}); err == nil {
		t.Fatal("expected NOT_CONFIGURED fault without an Artifact Channel v2")
	}

	wrongType := hostArtifactServer(t, "application/json", "n1Message", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime = codecRuntime(t, wrongType, true)
	if _, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.decode", "inv-codec", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	}); err == nil {
		t.Fatal("expected ARTIFACT_REFERENCE_INVALID for a wrong media type")
	}

	n2WrongType := hostArtifactServer(t, "application/vnd.3gpp.5gnas", "n2Message", []byte{0x00})
	runtime = codecRuntime(t, n2WrongType, true)
	if _, err := runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2", map[string]any{
		"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
		"n2_root": "PDUSessionResourceSetupRequestTransfer",
	}); err == nil {
		t.Fatal("expected ARTIFACT_REFERENCE_INVALID for a wrong N2 media type")
	}
}

func TestCodecReadN2RequiresFrozenRoot(t *testing.T) {
	server := hostArtifactServer(t, "application/vnd.3gpp.ngap", "n2Message", []byte{0x00})
	runtime := codecRuntime(t, server, true)
	for _, root := range []any{"", "PDUSessionResourceBogusTransfer", nil} {
		if _, err := runtime.Invoke(context.Background(), "protocol.ngap.n2-sm-transfer.decode", "inv-n2", map[string]any{
			"n2_sm":   map[string]any{"artifactRef": testArtifactToken},
			"n2_root": root,
		}); err == nil {
			t.Fatalf("expected a fault for n2_root=%v", root)
		}
	}
}
