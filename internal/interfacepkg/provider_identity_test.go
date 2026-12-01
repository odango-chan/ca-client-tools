package interfacepkg

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	yaml "gopkg.in/yaml.v3"
)

// withEnv returns the environment with exactly one value for name.
func withEnv(environment []string, name, value string) []string {
	prefix := name + "="
	result := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		result = append(result, entry)
	}
	return append(result, prefix+value)
}

// TestProviderManifestMatchesBinary proves the published runtime binding agrees
// with the actual Go binary: the initialize identity, version and reported
// backend catalog digest must equal provider.yaml, and every published public
// binding must resolve in the catalog RPC.
func TestProviderManifestMatchesBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("provider process identity gate is skipped in -short mode")
	}
	root := repoRoot(t)
	version := "2.0.0-rc.1"
	binary := filepath.Join(t.TempDir(), "ca-client-tools-test.exe")
	if os.PathSeparator != '\\' {
		binary = strings.TrimSuffix(binary, ".exe")
	}
	build := exec.Command("go", "build", "-trimpath",
		"-ldflags", "-X github.com/odango-chan/ca-client-tools/internal/providerapp.ProviderVersion="+version,
		"-o", binary, "./cmd/ca-client-tools")
	build.Dir = root
	build.Env = withEnv(os.Environ(), "GOWORK", "off")
	build.Env = withEnv(build.Env, "CGO_ENABLED", "0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build provider: %v\n%s", err, output)
	}

	result, err := Generate(Options{
		CatalogPath:     filepath.Join(root, CatalogPathV3),
		PackageVersion:  version,
		ProviderVersion: version,
		TestFixtureOnly: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var manifest providerManifest
	if err := yaml.Unmarshal(result.ProviderManifest, &manifest); err != nil {
		t.Fatalf("decode provider.yaml: %v", err)
	}

	command := exec.Command(binary, manifest.Transport.Argv[1:]...)
	command.Dir = filepath.Dir(binary)
	command.Env = withEnv(os.Environ(), "CA_OPENAMSM_SMF_SBI_ORIGIN", "http://127.0.0.1:1")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_QUERY_TOKEN", "interfacepkg-test-token")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_AMF_METRICS_ORIGIN", "http://127.0.0.1:2")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_SMF_METRICS_ORIGIN", "http://127.0.0.1:3")
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatalf("stdin: %v", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start provider: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		done := make(chan struct{})
		go func() { _ = command.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
		}
	}()

	reader := bufio.NewReader(stdout)
	request := func(id, method string, params map[string]any) map[string]any {
		t.Helper()
		frame := map[string]any{
			"protocolVersion": "ca-client-tools.provider/v2",
			"type":            "request",
			"requestId":       id,
			"method":          method,
			"params":          params,
		}
		encoded, err := json.Marshal(frame)
		if err != nil {
			t.Fatalf("encode %s: %v", method, err)
		}
		if _, err := stdin.Write(append(encoded, '\n')); err != nil {
			t.Fatalf("write %s: %v", method, err)
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read %s response: %v", method, err)
		}
		var response map[string]any
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("decode %s response: %v", method, err)
		}
		if response["ok"] != true {
			t.Fatalf("%s failed: %s", method, line)
		}
		result, ok := response["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s result is not an object: %s", method, line)
		}
		return result
	}

	initialized := request("init-1", "initialize", map[string]any{
		"hostInstanceId":     "host:interfacepkg-test",
		"providerInstanceId": "provider:interfacepkg-test",
		"limits": map[string]any{
			"maxFrameBytes":     8388608,
			"maxInFlight":       4,
			"maxCallDurationMs": 30000,
		},
	})
	if initialized["providerId"] != manifest.ProviderID {
		t.Fatalf("initialize providerId = %v, want %s", initialized["providerId"], manifest.ProviderID)
	}
	if initialized["providerVersion"] != manifest.ProviderVersion {
		t.Fatalf("initialize providerVersion = %v, want %s", initialized["providerVersion"], manifest.ProviderVersion)
	}
	if initialized["backendBindingCatalogDigest"] != manifest.BackendCatalogDigest {
		t.Fatalf("initialize backendBindingCatalogDigest = %v, want %s",
			initialized["backendBindingCatalogDigest"], manifest.BackendCatalogDigest)
	}

	operationIDs := make([]string, 0, len(manifest.Bindings))
	for _, binding := range manifest.Bindings {
		operationIDs = append(operationIDs, binding.BackendOperationID)
	}
	catalogued := request("catalog-1", "catalog", map[string]any{"backendOperationIds": operationIDs})
	supported, ok := catalogued["supported"].([]any)
	if !ok {
		t.Fatalf("catalog supported = %v", catalogued["supported"])
	}
	supportedIDs := make(map[string]bool, len(supported))
	for _, id := range supported {
		supportedIDs[id.(string)] = true
	}
	// Without a Host Artifact Channel the Codec binding is explicitly
	// NOT_CONFIGURED, never silently omitted and never misreported as supported.
	unsupportedReasons := make(map[string]string)
	if unsupported, ok := catalogued["unsupported"].([]any); ok {
		for _, rawEntry := range unsupported {
			entry, _ := rawEntry.(map[string]any)
			id, _ := entry["backendOperationId"].(string)
			reason, _ := entry["reason"].(string)
			unsupportedReasons[id] = reason
		}
	}
	for _, binding := range manifest.Bindings {
		if supportedIDs[binding.BackendOperationID] {
			continue
		}
		if unsupportedReasons[binding.BackendOperationID] == "NOT_CONFIGURED" {
			continue
		}
		t.Fatalf("published binding %q is neither supported nor NOT_CONFIGURED", binding.BackendOperationID)
	}
}

// TestProviderProcessCodecReadWithArtifactChannelV2 starts the real Provider
// binary built from the v3 Catalog, configures the seven-field
// ca-host.artifact-store/v2 channel and drives initialize/catalog/invoke. It
// proves the published Package's Codec READ reports the private artifact slot,
// decodes the fixed 0xD1 vector in-process, reaches no SBI origin and returns
// no raw NAS bytes.
func TestProviderProcessCodecReadWithArtifactChannelV2(t *testing.T) {
	if testing.Short() {
		t.Skip("provider process codec gate is skipped in -short mode")
	}
	root := repoRoot(t)
	version := "2.0.0-rc.1"
	binary := filepath.Join(t.TempDir(), "ca-client-tools-codec-test.exe")
	if os.PathSeparator != '\\' {
		binary = strings.TrimSuffix(binary, ".exe")
	}
	build := exec.Command("go", "build", "-trimpath",
		"-ldflags", "-X github.com/odango-chan/ca-client-tools/internal/providerapp.ProviderVersion="+version,
		"-o", binary, "./cmd/ca-client-tools")
	build.Dir = root
	build.Env = withEnv(os.Environ(), "GOWORK", "off")
	build.Env = withEnv(build.Env, "CGO_ENABLED", "0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build provider: %v\n%s", err, output)
	}

	result, err := Generate(Options{
		CatalogPath:     filepath.Join(root, CatalogPathV3),
		PackageVersion:  version,
		ProviderVersion: version,
		TestFixtureOnly: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var manifest providerManifest
	if err := yaml.Unmarshal(result.ProviderManifest, &manifest); err != nil {
		t.Fatalf("decode provider.yaml: %v", err)
	}

	const artifactRef = "art_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	var artifactGets int
	host := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.EscapedPath() != "/v2/artifacts/"+artifactRef {
			http.Error(writer, "unexpected", http.StatusBadRequest)
			return
		}
		artifactGets++
		writer.Header().Set("Content-Type", "application/vnd.3gpp.5gnas")
		writer.Header().Set("X-CA-Slot", "n1Message")
		writer.Header().Set("Content-Length", "4")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte{0x2e, 0x05, 0x01, 0xd1})
	}))
	t.Cleanup(host.Close)

	command := exec.Command(binary, manifest.Transport.Argv[1:]...)
	command.Dir = filepath.Dir(binary)
	command.Env = withEnv(os.Environ(), "CA_OPENAMSM_SMF_SBI_ORIGIN", "http://127.0.0.1:1")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_QUERY_TOKEN", "interfacepkg-codec-token")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_AMF_METRICS_ORIGIN", "http://127.0.0.1:2")
	command.Env = withEnv(command.Env, "CA_OPENAMSM_SMF_METRICS_ORIGIN", "http://127.0.0.1:3")
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatalf("stdin: %v", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start provider: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		done := make(chan struct{})
		go func() { _ = command.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
		}
	}()

	reader := bufio.NewReader(stdout)
	request := func(id, method string, params map[string]any) map[string]any {
		t.Helper()
		frame := map[string]any{
			"protocolVersion": "ca-client-tools.provider/v2",
			"type":            "request",
			"requestId":       id,
			"method":          method,
			"params":          params,
		}
		encoded, err := json.Marshal(frame)
		if err != nil {
			t.Fatalf("encode %s: %v", method, err)
		}
		if _, err := stdin.Write(append(encoded, '\n')); err != nil {
			t.Fatalf("write %s: %v", method, err)
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read %s response: %v", method, err)
		}
		var response map[string]any
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("decode %s response: %v", method, err)
		}
		if response["ok"] != true {
			t.Fatalf("%s failed: %s", method, line)
		}
		body, ok := response["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s result is not an object: %s", method, line)
		}
		return body
	}

	request("init-codec", "initialize", map[string]any{
		"hostInstanceId":     "host:interfacepkg-codec",
		"providerInstanceId": "provider:interfacepkg-codec",
		"limits": map[string]any{
			"maxFrameBytes":     8388608,
			"maxInFlight":       4,
			"maxCallDurationMs": 30000,
		},
		"artifactChannel": map[string]any{
			"apiVersion":        "ca-host.artifact-store/v2",
			"baseUrl":           host.URL,
			"processToken":      "interfacepkg-codec-token",
			"requestTimeoutMs":  5000,
			"maxArtifactBytes":  1048576,
			"maxAggregateBytes": 4194304,
			"maxAttachments":    4,
		},
	})

	operationIDs := make([]string, 0, len(manifest.Bindings))
	for _, binding := range manifest.Bindings {
		operationIDs = append(operationIDs, binding.BackendOperationID)
	}
	catalogued := request("catalog-codec", "catalog", map[string]any{"backendOperationIds": operationIDs})
	supported, _ := catalogued["supported"].([]any)
	if len(supported) != 3 {
		t.Fatalf("supported = %#v, want the 3/3 public closure", supported)
	}
	if unsupported, _ := catalogued["unsupported"].([]any); len(unsupported) != 0 {
		t.Fatalf("unsupported = %#v, want empty with a valid v2 channel", unsupported)
	}
	descriptors, _ := catalogued["bindings"].([]any)
	var codecDescriptor map[string]any
	for _, raw := range descriptors {
		descriptor, _ := raw.(map[string]any)
		if descriptor["backendOperationId"] == "protocol.nas.5gsm.release-request.decode" {
			codecDescriptor = descriptor
		}
	}
	if codecDescriptor == nil {
		t.Fatal("catalog does not describe the Codec READ binding")
	}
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
	if !reflect.DeepEqual(codecDescriptor["artifactSlots"], wantSlots) {
		t.Fatalf("catalog artifactSlots = %#v, want %#v", codecDescriptor["artifactSlots"], wantSlots)
	}

	invoked := request("invoke-codec", "invoke", map[string]any{
		"backendOperationId": "protocol.nas.5gsm.release-request.decode",
		"arguments":          map[string]any{"n1_sm": map[string]any{"artifactRef": artifactRef}},
		"invocation": map[string]any{
			"invocationId": "inv-codec-process", "producerInvocationId": "producer-codec-process",
			"deadline": time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339),
		},
	})
	if invoked["httpStatus"] != float64(http.StatusOK) {
		t.Fatalf("invoke httpStatus = %#v, want 200", invoked["httpStatus"])
	}
	observation, _ := invoked["response"].(map[string]any)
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
	if artifactGets != 1 {
		t.Fatalf("Host artifact GETs = %d, want exactly 1", artifactGets)
	}
}

func TestRuntimeBindingsV2SeparatesPackageAndProviderVersions(t *testing.T) {
	root := repoRoot(t)
	const packageVersion = "1.6.0"
	const providerVersion = "2.0.0-rc.2"

	result, err := Generate(Options{
		CatalogPath:     filepath.Join(root, CatalogPathV3),
		PackageVersion:  packageVersion,
		ProviderVersion: providerVersion,
		TestFixtureOnly: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	var sidecar struct {
		ProviderVersion  string `yaml:"providerVersion"`
		InterfacePackage struct {
			Version string `yaml:"version"`
		} `yaml:"interfacePackage"`
	}
	if err := yaml.Unmarshal(result.RuntimeBindingsManifest, &sidecar); err != nil {
		t.Fatalf("decode runtime-bindings.yaml: %v", err)
	}
	if sidecar.ProviderVersion != providerVersion {
		t.Fatalf("providerVersion = %q, want %q", sidecar.ProviderVersion, providerVersion)
	}
	if sidecar.InterfacePackage.Version != packageVersion {
		t.Fatalf("interfacePackage.version = %q, want %q", sidecar.InterfacePackage.Version, packageVersion)
	}
}
