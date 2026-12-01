package providerapp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/odango-chan/ca-client-tools/internal/provider"
)

const testArtifactToken = "art_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func hostArtifactServer(t *testing.T, mediaType string, payload []byte) *httptest.Server {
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
			writer.Header().Set("X-CA-Slot", "n1Message")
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

func TestCodecReadRuntimeDecodesHeaderOnly(t *testing.T) {
	server := hostArtifactServer(t, "application/vnd.3gpp.5gnas", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime := codecRuntime(t, server, true)
	binding, ok := runtime.Binding("protocol.nas.5gsm.release-request.decode")
	if !ok || !binding.Available {
		t.Fatalf("codec binding = %#v", binding)
	}
	result, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.release-request.decode", "inv-codec", map[string]any{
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
	header, _ := response["header"].(map[string]any)
	if fmt.Sprint(header["pduSessionIdentity"]) != "5" || fmt.Sprint(header["procedureTransactionIdentity"]) != "1" {
		t.Fatalf("header = %#v", response["header"])
	}
	qualification, _ := response["qualification"].(map[string]any)
	if qualification["qualified"] != true || fmt.Sprint(qualification["consumedBits"]) != "32" {
		t.Fatalf("qualification = %#v", qualification)
	}
}

func TestCodecReadRuntimeNegativeVectors(t *testing.T) {
	cases := []struct {
		name   string
		raw    []byte
		status string
		diag   string
	}{
		{"truncated", []byte{0x2e, 0x05, 0x01}, "INVALID", "NAS_LENGTH_INVALID"},
		{"release complete", []byte{0x2e, 0x05, 0x07, 0xd4}, "UNSUPPORTED_MESSAGE", "MESSAGE_TYPE_OUT_OF_SCOPE"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := hostArtifactServer(t, "application/vnd.3gpp.5gnas", testCase.raw)
			runtime := codecRuntime(t, server, true)
			result, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.release-request.decode", "inv-codec", map[string]any{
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
	server := hostArtifactServer(t, "application/vnd.3gpp.5gnas", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime := codecRuntime(t, server, false)
	if _, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.release-request.decode", "inv-codec", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	}); err == nil {
		t.Fatal("expected NOT_CONFIGURED fault without an Artifact Channel v2")
	}

	wrongType := hostArtifactServer(t, "application/json", []byte{0x2e, 0x05, 0x01, 0xd1})
	runtime = codecRuntime(t, wrongType, true)
	if _, err := runtime.Invoke(context.Background(), "protocol.nas.5gsm.release-request.decode", "inv-codec", map[string]any{
		"n1_sm": map[string]any{"artifactRef": testArtifactToken},
	}); err == nil {
		t.Fatal("expected ARTIFACT_REFERENCE_INVALID for a wrong media type")
	}
}
