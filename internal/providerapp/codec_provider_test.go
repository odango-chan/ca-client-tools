package providerapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/odango-chan/ca-client-tools/internal/provider"
)

// TestProviderCodecCatalogAndInvoke drives the real Provider process protocol
// for the Codec READ: initialize with the seven-field Artifact Channel v2,
// catalog the private binding and inspect the Host-visible artifactSlots
// descriptor, then invoke with Host-injected private material. It proves the
// 3/3 public closure reports the slot, the decode is in-process, the raw bytes
// stay in the Host ArtifactStore, and the observation is Schema-valid.
func TestProviderCodecCatalogAndInvoke(t *testing.T) {
	const codecBackendID = "protocol.nas.5gsm.release-request.decode"
	var hostGets atomic.Int64
	var hostPosts atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.Method == http.MethodGet && request.URL.EscapedPath() == "/v2/artifacts/"+testArtifactToken:
			hostGets.Add(1)
			writer.Header().Set("Content-Type", "application/vnd.3gpp.5gnas")
			writer.Header().Set("X-CA-Slot", "n1Message")
			_, _ = writer.Write([]byte{0x2e, 0x05, 0x01, 0xd1})
		case request.Method == http.MethodPost:
			hostPosts.Add(1)
			http.Error(writer, "unexpected", http.StatusBadRequest)
		default:
			http.Error(writer, "unexpected", http.StatusBadRequest)
		}
	}))
	t.Cleanup(host.Close)

	env := map[string]string{
		EnvSMFSBIOrigin: "http://127.0.0.1:1",
		EnvQueryToken:   "codec-test-query-token",
	}
	inputReader, inputWriter := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- provider.Serve(context.Background(), provider.Options{
			In:  inputReader,
			Out: outputWriter,
			Err: io.Discard,
			Info: provider.ProviderInfo{
				ProviderID:      provider.ProviderID,
				ProviderVersion: ProviderVersion,
				BuildDigest:     BuildDigest(),
			},
			NewRuntime: func(config provider.ArtifactChannelConfig) (provider.Runtime, error) {
				return newRuntime(lookup(env), config)
			},
		})
		_ = outputWriter.Close()
	}()
	t.Cleanup(func() {
		_ = inputWriter.Close()
		_ = inputReader.Close()
		_ = outputReader.Close()
	})

	frames := []map[string]any{
		{
			"protocolVersion": provider.ProtocolVersion, "type": "request", "requestId": "init",
			"method": "initialize",
			"params": map[string]any{
				"hostInstanceId":     "host",
				"providerInstanceId": "ca-client-tools.sbi",
				"limits":             map[string]any{"maxFrameBytes": 1 << 20, "maxInFlight": 4, "maxCallDurationMs": 2000},
				"artifactChannel": map[string]any{
					"apiVersion":        provider.ArtifactChannelAPIVersionV2,
					"baseUrl":           host.URL,
					"processToken":      "codec-test-token",
					"requestTimeoutMs":  2000,
					"maxArtifactBytes":  1 << 20,
					"maxAggregateBytes": 1 << 20,
					"maxAttachments":    4,
				},
			},
		},
		{
			"protocolVersion": provider.ProtocolVersion, "type": "request", "requestId": "catalog",
			"method": "catalog",
			"params": map[string]any{"backendOperationIds": []string{codecBackendID}},
		},
		{
			"protocolVersion": provider.ProtocolVersion, "type": "request", "requestId": "invoke",
			"method": "invoke",
			"params": map[string]any{
				"backendOperationId": codecBackendID,
				"arguments":          map[string]any{"n1_sm": map[string]any{"artifactRef": testArtifactToken}},
				"invocation": map[string]any{
					"invocationId": "inv-codec", "producerInvocationId": "producer-codec",
					"deadline": time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339),
				},
			},
		},
	}
	go func() {
		encoder := json.NewEncoder(inputWriter)
		for _, frame := range frames {
			if err := encoder.Encode(frame); err != nil {
				break
			}
		}
		_ = inputWriter.Close()
	}()

	decoder := json.NewDecoder(outputReader)
	responses := make(map[string]map[string]any, len(frames))
	for range frames {
		var response map[string]any
		if err := decoder.Decode(&response); err != nil {
			t.Fatal(err)
		}
		if response["ok"] != true {
			t.Fatalf("unexpected response: %#v", response)
		}
		responses[response["requestId"].(string)] = response
	}

	// initialize must accept the exact v2 channel and report catalog version 3.
	initializeResult, _ := responses["init"]["result"].(map[string]any)
	if initializeResult["catalogVersion"] != "3" {
		t.Fatalf("catalogVersion = %#v, want 3", initializeResult["catalogVersion"])
	}

	// catalog must expose the codec binding with its single Host-injected slot.
	catalogResult, _ := responses["catalog"]["result"].(map[string]any)
	supported, _ := catalogResult["supported"].([]any)
	if len(supported) != 1 || supported[0] != codecBackendID {
		t.Fatalf("supported = %#v, want [%s]", supported, codecBackendID)
	}
	if unsupported, _ := catalogResult["unsupported"].([]any); len(unsupported) != 0 {
		t.Fatalf("unsupported = %#v, want empty", unsupported)
	}
	bindings, _ := catalogResult["bindings"].([]any)
	if len(bindings) != 1 {
		t.Fatalf("bindings = %#v, want exactly one", bindings)
	}
	descriptor, _ := bindings[0].(map[string]any)
	wantSlots := map[string]any{
		"inputs": []any{
			map[string]any{
				"slot":      "n1Message",
				"pointer":   "/n1_sm",
				"mediaType": "application/vnd.3gpp.5gnas",
				"required":  true,
			},
		},
		"outputs": []any{},
	}
	if !reflect.DeepEqual(descriptor["artifactSlots"], wantSlots) {
		t.Fatalf("artifactSlots = %#v, want %#v", descriptor["artifactSlots"], wantSlots)
	}
	if _, leaked := descriptor["argumentSchema"]; leaked {
		t.Fatalf("typed Codec descriptor leaked a generic argumentSchema: %#v", descriptor)
	}

	// invoke must decode in-process, preserve raw bytes in the Host store and
	// return the closed normative observation without any raw payload field.
	invokeResult, _ := responses["invoke"]["result"].(map[string]any)
	if invokeResult["httpStatus"] != float64(http.StatusOK) {
		t.Fatalf("httpStatus = %#v, want 200", invokeResult["httpStatus"])
	}
	observation, _ := invokeResult["response"].(map[string]any)
	if observation["status"] != "SUCCESS" || observation["messageTypeCode"] != float64(209) {
		t.Fatalf("observation = %#v", observation)
	}
	qualification, _ := observation["qualification"].(map[string]any)
	if qualification["qualified"] != true || qualification["consumedBits"] != float64(32) {
		t.Fatalf("qualification = %#v", qualification)
	}
	for _, forbidden := range []string{"raw", "rawBytes", "bytes", "n1_sm"} {
		if _, present := observation[forbidden]; present {
			t.Fatalf("observation leaked %q: %#v", forbidden, observation)
		}
	}
	if got := hostGets.Load(); got != 1 {
		t.Fatalf("Host artifact GETs = %d, want exactly 1", got)
	}
	if got := hostPosts.Load(); got != 0 {
		t.Fatalf("Host artifact POSTs = %d, want 0", got)
	}
	if err := <-done; err != nil {
		t.Fatalf("provider serve: %v", err)
	}
}
