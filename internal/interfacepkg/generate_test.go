package interfacepkg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	yaml "gopkg.in/yaml.v3"

	"github.com/odango-chan/ca-client-tools/internal/catalog"
)

const testPackageVersion = "2.0.0-rc.1"

func generateV3ForTest(t *testing.T, packageVersion string) *Result {
	t.Helper()
	result, err := Generate(Options{
		CatalogPath:     filepath.Join(repoRoot(t), CatalogPathV3),
		PackageVersion:  packageVersion,
		ProviderVersion: packageVersion,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return result
}

// manifestBytes returns the package.json bytes of a generation.
func manifestBytes(t *testing.T, result *Result) []byte {
	t.Helper()
	for _, file := range result.Files {
		if file.Path == PackageManifestName {
			return file.Bytes
		}
	}
	t.Fatal("package.json missing from the generation")
	return nil
}

// decodedManifest decodes the manifest with generic JSON so unknown/forbidden
// fields are observable in addition to the typed view.
func decodedManifest(t *testing.T, result *Result) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(manifestBytes(t, result), &decoded); err != nil {
		t.Fatalf("decode package.json: %v", err)
	}
	return decoded
}

func TestGenerateIsDeterministicAndEmitsInterfacePackage2(t *testing.T) {
	first := generateV3ForTest(t, testPackageVersion)
	second := generateV3ForTest(t, testPackageVersion)
	if len(first.Files) != len(second.Files) {
		t.Fatalf("generation file count changed between runs")
	}
	for index := range first.Files {
		if first.Files[index].Path != second.Files[index].Path {
			t.Fatalf("generation path order changed: %q vs %q", first.Files[index].Path, second.Files[index].Path)
		}
		if string(first.Files[index].Bytes) != string(second.Files[index].Bytes) {
			t.Fatalf("generation is not deterministic for %s", first.Files[index].Path)
		}
	}
	if len(first.RuntimeBindingsFiles) != len(second.RuntimeBindingsFiles) {
		t.Fatalf("runtime binding file count changed between runs")
	}
	for index := range first.RuntimeBindingsFiles {
		if first.RuntimeBindingsFiles[index].Path != second.RuntimeBindingsFiles[index].Path ||
			string(first.RuntimeBindingsFiles[index].Bytes) != string(second.RuntimeBindingsFiles[index].Bytes) {
			t.Fatalf("runtime binding generation is not deterministic for %s", first.RuntimeBindingsFiles[index].Path)
		}
	}
	if first.InterfaceSnapshotDigest != second.InterfaceSnapshotDigest {
		t.Fatalf("snapshot digest changed between runs")
	}

	// package.json plus the eight standalone Schema sources.
	if len(first.Files) != 9 {
		paths := make([]string, 0, len(first.Files))
		for _, file := range first.Files {
			paths = append(paths, file.Path)
		}
		t.Fatalf("generated %d interface files, want 9: %v", len(first.Files), paths)
	}

	manifest := decodedManifest(t, first)
	wantTopLevel := map[string]bool{
		"apiVersion": true, "packageId": true, "version": true, "languageTarget": true,
		"publisher": true, "dependencies": true, "exports": true, "files": true,
	}
	for key := range manifest {
		if !wantTopLevel[key] {
			t.Fatalf("package.json carries an undeclared top-level field %q: %v", key, manifest)
		}
	}
	if len(manifest) != len(wantTopLevel) {
		t.Fatalf("package.json top-level fields = %v, want exactly %v", manifest, wantTopLevel)
	}
	if manifest["apiVersion"] != InterfacePackageAPIVersion {
		t.Fatalf("apiVersion = %v, want %s", manifest["apiVersion"], InterfacePackageAPIVersion)
	}
	if manifest["languageTarget"] != LanguageTarget {
		t.Fatalf("languageTarget = %v, want %s", manifest["languageTarget"], LanguageTarget)
	}
	if manifest["packageId"] != "urn:wtlab:ca-client-tools:openamsm-sbi-interface" {
		t.Fatalf("packageId = %v", manifest["packageId"])
	}
	if manifest["version"] != testPackageVersion {
		t.Fatalf("version = %v", manifest["version"])
	}
	publisher, ok := manifest["publisher"].(map[string]any)
	if !ok || len(publisher) != 2 || publisher["id"] != "urn:wtlab:ca-client-tools" || publisher["kind"] != "provider" {
		t.Fatalf("publisher = %v, want {id: urn:wtlab:ca-client-tools, kind: provider}", manifest["publisher"])
	}
	dependencies, ok := manifest["dependencies"].([]any)
	if !ok || len(dependencies) != 0 {
		t.Fatalf("dependencies = %v, want an explicit empty array", manifest["dependencies"])
	}

	// No digest/checksum/signature/trust field may appear anywhere in the
	// `/2` manifest, including inside files[].
	raw := strings.ToLower(string(manifestBytes(t, first)))
	for _, forbidden := range []string{"sha256", "digest", "checksum", "signature", "trust"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("package.json contains the forbidden field %q:\n%s", forbidden, manifestBytes(t, first))
		}
	}

	files, ok := manifest["files"].([]any)
	if !ok || len(files) != 8 {
		t.Fatalf("files = %v, want 8 Schema files", manifest["files"])
	}
	declared := make(map[string]bool, len(files))
	for _, entry := range files {
		file, ok := entry.(map[string]any)
		if !ok || len(file) != 1 {
			t.Fatalf("files[] entry = %v, want exactly {path}", entry)
		}
		path, ok := file["path"].(string)
		if !ok || path == "" {
			t.Fatalf("files[] entry has no path: %v", entry)
		}
		if path == PackageManifestName {
			t.Fatal("package.json must not list itself in files[]")
		}
		if !strings.HasPrefix(path, "schemas/") {
			t.Fatalf("declared file %q is not a Schema export", path)
		}
		declared[path] = true
	}
	if len(first.Files)-1 != len(declared) {
		t.Fatalf("package.json lists %d files, generation produced %d non-manifest files", len(declared), len(first.Files)-1)
	}

	exports, ok := manifest["exports"].([]any)
	if !ok || len(exports) == 0 {
		t.Fatalf("exports = %v", manifest["exports"])
	}
	callables := make(map[string]map[string]any)
	schemas := make(map[string]map[string]any)
	capabilities := make(map[string]map[string]any)
	for _, rawExport := range exports {
		export, ok := rawExport.(map[string]any)
		if !ok {
			t.Fatalf("export is not an object: %v", rawExport)
		}
		id, _ := export["id"].(string)
		switch export["kind"] {
		case "capability":
			capabilities[id] = export
		case "callable":
			callables[id] = export
		case "schema":
			schemas[id] = export
		default:
			t.Fatalf("unexpected export kind %q", export["kind"])
		}
	}
	if len(capabilities) != 4 || len(callables) != 4 || len(schemas) != 8 {
		t.Fatalf("export index = %d capabilities, %d callables, %d schemas; want 4/4/8",
			len(capabilities), len(callables), len(schemas))
	}
	claimed := make(map[string]string, len(callables))
	for id, capability := range capabilities {
		if capability["owner"] != "ca-client-tools" {
			t.Fatalf("Capability %q owner = %v", id, capability["owner"])
		}
		members, ok := capability["callables"].([]any)
		if !ok || len(members) != 1 {
			t.Fatalf("Capability %q callables = %v, want exactly one Callable", id, capability["callables"])
		}
		callableID, _ := members[0].(string)
		if _, ok := callables[callableID]; !ok {
			t.Fatalf("Capability %q resolves to unknown Callable %q", id, callableID)
		}
		if previous, duplicate := claimed[callableID]; duplicate {
			t.Fatalf("Callable %q claimed by Capabilities %q and %q", callableID, previous, id)
		}
		claimed[callableID] = id
		if _, ok := capability["callableKind"]; ok {
			t.Fatalf("Capability %q carries callable fields", id)
		}
	}
	for id, callable := range callables {
		if _, ok := claimed[id]; !ok {
			t.Fatalf("Callable %q is not claimed by any Capability", id)
		}
		if callable["owner"] != "ca-client-tools" {
			t.Fatalf("Callable %q owner = %v", id, callable["owner"])
		}
		if callable["callableKind"] != "observation" || callable["effect"] != "READ" {
			t.Fatalf("Callable %q = callableKind %v / effect %v, want observation / READ", id, callable["callableKind"], callable["effect"])
		}
		for _, ref := range []string{"inputSchemaRef", "outputSchemaRef"} {
			value, _ := callable[ref].(string)
			if _, ok := schemas[value]; !ok {
				t.Fatalf("Callable %q %s %q does not resolve to a Schema export", id, ref, value)
			}
		}
	}
	for id, schema := range schemas {
		if schema["dialect"] != SchemaDialectG4 {
			t.Fatalf("Schema %q dialect = %v, want g4", id, schema["dialect"])
		}
		declaredPath, _ := schema["path"].(string)
		if !declared[declaredPath] {
			t.Fatalf("Schema %q path %q is not declared in files[]", id, declaredPath)
		}
		if _, ok := schema["callables"]; ok {
			t.Fatalf("Schema %q carries capability fields", id)
		}
	}

	// The exported Schema identities are stable identities, not catalog file
	// paths: every schema id is the declared $id of the exported file.
	for _, file := range first.Files {
		if file.Path == PackageManifestName {
			continue
		}
		var document map[string]any
		if err := json.Unmarshal(file.Bytes, &document); err != nil {
			t.Fatalf("decode exported Schema %s: %v", file.Path, err)
		}
		id, _ := document["$id"].(string)
		export, ok := schemas[id]
		if !ok {
			t.Fatalf("exported Schema %s $id %q has no Schema export", file.Path, id)
		}
		if export["path"] != file.Path {
			t.Fatalf("Schema %q path = %v, want %s", id, export["path"], file.Path)
		}
	}

	// provider.yaml remains the Host runtime binding, not a `/2` package field,
	// and it must reference the Owner-contract v1 sidecar plus its Schema closure.
	if len(first.BackendCatalogDigest) != len("sha256:")+64 {
		t.Fatalf("backend catalog digest = %q", first.BackendCatalogDigest)
	}
	var provider providerManifest
	if err := yaml.Unmarshal(first.ProviderManifest, &provider); err != nil {
		t.Fatalf("decode provider.yaml: %v", err)
	}
	if provider.RuntimeBindingsPath != "runtime-bindings.yaml" {
		t.Fatalf("runtimeBindingsPath = %q", provider.RuntimeBindingsPath)
	}
	if provider.RuntimeBindingsDigest != first.RuntimeBindingsDigest ||
		first.RuntimeBindingsDigest != sha256Digest(first.RuntimeBindingsManifest) {
		t.Fatalf("runtime bindings digest is not the exact sidecar digest: %q / %q",
			provider.RuntimeBindingsDigest, first.RuntimeBindingsDigest)
	}
	runtimeFiles := make(map[string][]byte, len(first.RuntimeBindingsFiles))
	for _, file := range first.RuntimeBindingsFiles {
		runtimeFiles[file.Path] = file.Bytes
	}
	if string(runtimeFiles["runtime-bindings.yaml"]) != string(first.RuntimeBindingsManifest) {
		t.Fatal("staged runtime-bindings.yaml differs from the provider manifest sidecar")
	}
	var sidecar struct {
		APIVersion string `yaml:"apiVersion"`
		Files      []struct {
			Path   string `yaml:"path"`
			SHA256 string `yaml:"sha256"`
		} `yaml:"files"`
		Bindings []struct {
			Effect string `yaml:"effect"`
		} `yaml:"bindings"`
	}
	if err := yaml.Unmarshal(first.RuntimeBindingsManifest, &sidecar); err != nil {
		t.Fatalf("decode runtime-bindings.yaml: %v", err)
	}
	if sidecar.APIVersion != "ca.tool-provider-runtime-bindings/v1" {
		t.Fatalf("runtime sidecar apiVersion = %q, want the Host v1 contract", sidecar.APIVersion)
	}
	mutations := 0
	for _, binding := range sidecar.Bindings {
		if binding.Effect == "MUTATION" {
			mutations++
		}
	}
	if mutations != 21 {
		t.Fatalf("runtime sidecar MUTATION bindings = %d, want 21 Owner 1.6.0 mutations", mutations)
	}
	if len(sidecar.Files) == 0 {
		t.Fatal("runtime sidecar declares no Schema file digests")
	}
	for _, digest := range sidecar.Files {
		payload, ok := runtimeFiles[digest.Path]
		if !ok {
			t.Fatalf("runtime sidecar references an unstaged file %s", digest.Path)
		}
		if sha256Digest(payload) != digest.SHA256 {
			t.Fatalf("runtime Schema digest differs for %s", digest.Path)
		}
	}
	for path := range runtimeFiles {
		if path == "runtime-bindings.yaml" {
			continue
		}
		if !strings.HasPrefix(path, "runtime/schemas/") {
			t.Fatalf("runtime file %s is outside the private Schema closure", path)
		}
	}
}

// TestGenerateRejectsLegacyV1Alpha1Catalog proves the legacy v1alpha1 emission
// path was removed, not left as a silent dual-track mode.
func TestGenerateRejectsLegacyV1Alpha1Catalog(t *testing.T) {
	_, err := Generate(Options{
		CatalogPath:     filepath.Join(repoRoot(t), CatalogPath),
		PackageVersion:  "1.1.0",
		ProviderVersion: "1.1.0",
	})
	if err == nil {
		t.Fatal("Generate accepted the frozen v2 Catalog")
	}
	for _, want := range []string{"v1alpha1", "interface-package/2", catalog.APIVersionV3} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
}

func TestBuildExportsRejectsGoldenRuleViolations(t *testing.T) {
	identity := &catalog.InterfaceIdentity{
		PackageID:     "urn:wtlab:test:package",
		PublisherID:   "urn:wtlab:test",
		PublisherKind: catalog.PublisherKindProvider,
		Owner:         "test-owner",
	}
	schemas := map[string]GeneratedFile{
		"urn:test:in":  {Path: "schemas/in.schema.json"},
		"urn:test:out": {Path: "schemas/out.schema.json"},
	}
	observation := func(capabilities ...string) catalog.Tool {
		return catalog.Tool{
			CallableID:           "test.callable",
			BackendOperationID:   "test.backend",
			Kind:                 "observation",
			Effect:               catalog.EffectRead,
			Capabilities:         capabilities,
			QueryContextSchemaID: "urn:test:in",
			OutputSchemaID:       "urn:test:out",
		}
	}
	cases := []struct {
		name    string
		tools   []catalog.Tool
		wantSub string
	}{
		{
			name:    "two capabilities on one callable",
			tools:   []catalog.Tool{observation("cap.a", "cap.b")},
			wantSub: "exactly one Capability per Callable",
		},
		{
			name:    "one capability claimed twice",
			tools:   []catalog.Tool{observation("cap.a"), observation("cap.a")},
			wantSub: "exactly one Callable per Capability",
		},
		{
			name: "observation with mutation",
			tools: []catalog.Tool{func() catalog.Tool {
				tool := observation("cap.a")
				tool.Effect = catalog.EffectMutation
				return tool
			}()},
			wantSub: "observation",
		},
		{
			name: "missing output schema reference",
			tools: []catalog.Tool{func() catalog.Tool {
				tool := observation("cap.a")
				tool.OutputSchemaID = "urn:test:missing"
				return tool
			}()},
			wantSub: "is not exported",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			loaded := &catalog.Catalog{APIVersion: catalog.APIVersionV3, Interface: identity, Tools: testCase.tools}
			_, err := buildExports(loaded, schemas)
			if err == nil {
				t.Fatalf("buildExports accepted an invalid Tool closure")
			}
			if !strings.Contains(err.Error(), testCase.wantSub) {
				t.Fatalf("buildExports error = %q, want it to mention %q", err, testCase.wantSub)
			}
		})
	}
}

func TestGenerateRejectsV3CatalogWithoutPublisherIdentity(t *testing.T) {
	catalogDir := copyCatalogV3(t)
	catalogPath := filepath.Join(catalogDir, "provider-bindings.yaml")
	replaceOnceInFile(t, catalogPath, "    publisherId: urn:wtlab:ca-client-tools\n", "")
	_, err := Generate(Options{
		CatalogPath:     catalogPath,
		PackageVersion:  testPackageVersion,
		ProviderVersion: testPackageVersion,
	})
	if err == nil || !strings.Contains(err.Error(), "publisherId") {
		t.Fatalf("Generate error = %v, want a publisherId failure", err)
	}
}

func TestSnapshotDigestGoldenVector(t *testing.T) {
	// Frozen vector from ca-skill-compiler
	// contracts/v1alpha5/dependency-snapshot-digest-vectors.json: two files in
	// either input order must produce the same digest.
	files := []GeneratedFile{
		{Path: "tools/catalog.yaml", Bytes: []byte("apiVersion: v1\n")},
		{Path: "schemas/a.json", Bytes: []byte("{\"type\":\"string\"}\n")},
	}
	want := "sha256:f9a26e8cceb4db7d36eb7e3905c73b1b166ff03bcb96a77297571e715020bfbc"
	if got := SnapshotDigest(files); got != want {
		t.Fatalf("SnapshotDigest = %s, want %s", got, want)
	}
	reversed := []GeneratedFile{files[1], files[0]}
	if got := SnapshotDigest(reversed); got != want {
		t.Fatalf("SnapshotDigest(reversed) = %s, want %s", got, want)
	}
	changed := []GeneratedFile{files[0], {Path: "schemas/a.json", Bytes: []byte("{}")}}
	if SnapshotDigest(changed) == want {
		t.Fatal("SnapshotDigest ignores file bytes")
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	result := generateV3ForTest(t, testPackageVersion)
	staging := t.TempDir()
	if err := result.Write(staging); err != nil {
		t.Fatalf("Write: %v", err)
	}
	options := Options{
		CatalogPath:     filepath.Join(repoRoot(t), CatalogPathV3),
		PackageVersion:  testPackageVersion,
		ProviderVersion: testPackageVersion,
	}
	if _, err := Verify(staging, options); err != nil {
		t.Fatalf("Verify(clean package) error: %v", err)
	}

	// Tampered interface file.
	target := filepath.Join(staging, InterfacePackagePath, "schemas", "metrics-page.schema.json")
	if err := os.WriteFile(target, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(staging, options); err == nil {
		t.Fatal("Verify accepted a tampered interface file")
	}
	if err := result.Write(staging); err != nil {
		t.Fatal(err)
	}

	// Unexpected extra file.
	extra := filepath.Join(staging, InterfacePackagePath, "schemas", "extra.schema.json")
	if err := os.WriteFile(extra, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(staging, options); err == nil {
		t.Fatal("Verify accepted an unexpected interface file")
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}

	// Tampered provider.yaml.
	provider := filepath.Join(staging, ProviderManifestName)
	if err := os.WriteFile(provider, []byte("apiVersion: ca.tool-provider-runtime-binding/v0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(staging, options); err == nil {
		t.Fatal("Verify accepted a tampered provider.yaml")
	}
	if err := result.Write(staging); err != nil {
		t.Fatal(err)
	}

	// Tampered private Runtime Bindings Schema export.
	runtimeSchema := filepath.Join(staging, "runtime", "schemas", "mutation-receipt.schema.json")
	if err := os.WriteFile(runtimeSchema, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(staging, options); err == nil {
		t.Fatal("Verify accepted a tampered runtime binding Schema")
	}
}

// copyCatalogV3 stages a mutable copy of the Provider 2.0.0 Catalog and its
// Schema sources so negative cases can be authored without touching the
// repository.
func copyCatalogV3(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	source := filepath.Join(root, filepath.FromSlash(CatalogPathV3))
	target := filepath.Join(t.TempDir(), "provider-bindings-v3")
	if err := copyTree(filepath.Dir(source), target); err != nil {
		t.Fatalf("copy Catalog v3: %v", err)
	}
	return target
}

func copyTree(source, target string) error {
	return filepath.Walk(source, func(current string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, current)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if info.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		raw, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		return os.WriteFile(destination, raw, 0o644)
	})
}

func replaceOnceInFile(t *testing.T, path, old, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("expected exactly one occurrence of %q in %s, found %d", old, path, strings.Count(string(raw), old))
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
