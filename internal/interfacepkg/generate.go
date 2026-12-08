// Package interfacepkg deterministically generates the Compiler Interface
// Package and the Provider runtime manifest from the single canonical Tool
// definition source: contracts/provider-bindings/v3/provider-bindings.yaml and
// its standalone Schema source files.
//
// The generated Interface Package is natively
// connectionagent.io/interface-package/2 with
// languageTarget=connectionagent.io/v1.6.0. There is no compatibility path:
// the Compiler rejects the legacy connectionagent.io/interface-package/v1alpha1
// wire with API_VERSION_MISMATCH, and this generator no longer emits it. The
// legacy v1alpha1 generation branch and its ToolCatalog/CapabilityCatalog wire
// files were removed rather than kept as a dual track.
//
// Nothing in this package authors public Tool data. Every callable identity,
// Schema reference, Effect, Callable kind, Capability membership and private
// backend binding is read from the catalog; the generator only formats the two
// frozen views (Compiler Interface Package and Host runtime binding).
package interfacepkg

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	yaml "gopkg.in/yaml.v3"

	"github.com/odango-chan/ca-client-tools/internal/catalog"
	"github.com/odango-chan/ca-client-tools/internal/runtimebindings"
)

// Frozen interface identities. The generated package must use exactly these;
// changing them requires a new Compiler contract, not a generator tweak.
const (
	// InterfacePackageAPIVersion is the only Interface Package API this
	// generator emits. It is the frozen Compiler `/2` contract.
	InterfacePackageAPIVersion = "connectionagent.io/interface-package/2"
	// LanguageTarget is the only CA-SL language target of the `/2` surface.
	LanguageTarget = "connectionagent.io/v1.6.0"
	// RuntimeBindingAPIVersionV2 is the provider.yaml Host runtime-binding
	// identity. It is a separate document from the Runtime Bindings sidecar that
	// runtimeBindingsPath points at (ca.tool-provider-runtime-bindings/v1).
	RuntimeBindingAPIVersionV2 = "ca.tool-provider-runtime-binding/v2"
	ProviderProtocol           = "ca-client-tools.provider/v2"
	InterfacePackagePath       = "interface"
	ProviderManifestName       = "provider.yaml"
	PackageManifestName        = "package.json"
	snapshotDigestDomain       = "CA-SKILL-DEPENDENCY-SNAPSHOT\x00v1\x00"
)

// CatalogPath is the frozen v1.2.0 canonical Tool definition. It is the legacy
// v1alpha1 Catalog; the `/2` generator rejects it explicitly.
const CatalogPath = "contracts/provider-bindings/v2/provider-bindings.yaml"

// CatalogPathV3 is the Provider 2.0.0 canonical Tool definition. It is the only
// Catalog the `/2` generator accepts.
const CatalogPathV3 = "contracts/provider-bindings/v3/provider-bindings.yaml"

// Compiler `/2` Schema dialects accepted by this generator.
const (
	SchemaDialectG4        = "g4"
	SchemaDialectOpenAPI30 = "openapi-3.0"
)

// Options are the exact inputs of one deterministic generation.
type Options struct {
	// CatalogPath is the canonical catalog file path.
	CatalogPath string
	// PackageVersion is the Interface Package version (release tag without v).
	PackageVersion string
	// ProviderVersion is the Provider binary identity reported by initialize.
	ProviderVersion string
	// OwnerDir is the pinned Owner publication the Runtime Bindings sidecar is
	// generated from. When empty it is resolved from CatalogPath, so the default
	// is the repository-pinned Owner contract and never the process working
	// directory.
	OwnerDir string
}

// Result is the generated package plus the identities the release must publish.
type Result struct {
	PackageID               string
	PackageVersion          string
	ProviderVersion         string
	BackendCatalogDigest    string
	InterfaceSnapshotDigest string
	Files                   []GeneratedFile
	ProviderManifest        []byte
	RuntimeBindingsManifest []byte
	RuntimeBindingsDigest   string
	RuntimeBindingsFiles    []GeneratedFile
}

// GeneratedFile is one deterministic interface file (path is package-relative).
type GeneratedFile struct {
	Path  string
	Bytes []byte
}

// Generate produces the Interface Package and provider.yaml in memory.
func Generate(options Options) (*Result, error) {
	if options.CatalogPath == "" {
		return nil, fmt.Errorf("interfacepkg: catalog path is required")
	}
	if !validVersion(options.PackageVersion) {
		return nil, fmt.Errorf("interfacepkg: package version %q must be exact SemVer", options.PackageVersion)
	}
	if !validVersion(options.ProviderVersion) {
		return nil, fmt.Errorf("interfacepkg: provider version %q must be exact SemVer", options.ProviderVersion)
	}
	raw, err := os.ReadFile(options.CatalogPath)
	if err != nil {
		return nil, fmt.Errorf("interfacepkg: read catalog: %w", err)
	}
	loaded, err := catalog.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("interfacepkg: %w", err)
	}
	if loaded.APIVersion != catalog.APIVersionV3 {
		return nil, fmt.Errorf(
			"interfacepkg: catalog %q is not the Provider 2.0.0 catalog %q; the legacy connectionagent.io/interface-package/v1alpha1 emission was removed and only connectionagent.io/interface-package/2 is emitted",
			loaded.APIVersion, catalog.APIVersionV3)
	}
	if loaded.Interface == nil {
		return nil, fmt.Errorf("interfacepkg: catalog does not declare a public interface identity")
	}
	if len(loaded.Tools) == 0 {
		return nil, fmt.Errorf("interfacepkg: catalog does not declare any public Tool")
	}
	contractDir := filepath.Dir(options.CatalogPath)

	schemaFiles, schemaByID, err := loadSchemaSources(contractDir, loaded)
	if err != nil {
		return nil, err
	}
	exports, err := buildExports(loaded, schemaByID)
	if err != nil {
		return nil, err
	}

	declaredFiles := make([]packageFile, 0, len(schemaFiles))
	for _, file := range schemaFiles {
		declaredFiles = append(declaredFiles, packageFile{Path: file.Path})
	}
	manifest := packageManifest{
		APIVersion:     InterfacePackageAPIVersion,
		PackageID:      loaded.Interface.PackageID,
		Version:        options.PackageVersion,
		LanguageTarget: LanguageTarget,
		Publisher: packagePublisher{
			ID:   loaded.Interface.PublisherID,
			Kind: loaded.Interface.PublisherKind,
		},
		Dependencies: []packageDependency{},
		Exports:      exports,
		Files:        declaredFiles,
	}
	if err := validateManifest(&manifest); err != nil {
		return nil, fmt.Errorf("interfacepkg: generated Interface Package is not a valid /2 contract: %w", err)
	}
	manifestBytes, err := encodeJSON(manifest)
	if err != nil {
		return nil, err
	}
	all := append([]GeneratedFile{{Path: PackageManifestName, Bytes: manifestBytes}}, schemaFiles...)
	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	snapshotDigest := SnapshotDigest(all)

	// The Host compares the manifest digest with the running Provider. The
	// Provider reports the base artifact digest extended by the fixed typed MAS
	// closure, exactly as newRuntime computes it at startup. This digest is a
	// Host runtime-binding value; it is never part of the `/2` package manifest.
	if err := catalog.InstallTypedMASBindings(loaded); err != nil {
		return nil, fmt.Errorf("interfacepkg: typed MAS closure: %w", err)
	}
	bindings := make([]runtimeBinding, 0, len(loaded.Tools))
	for _, tool := range loaded.Tools {
		bindings = append(bindings, runtimeBinding{
			PublicCallableID:   tool.CallableID,
			BackendOperationID: tool.BackendOperationID,
		})
	}
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].PublicCallableID < bindings[j].PublicCallableID })
	// The Host consumes the Owner-contract Runtime Bindings sidecar
	// (apiVersion ca.tool-provider-runtime-bindings/v1): it is the only sidecar
	// shape that carries the Owner identity, hostInvocation, commitProof and
	// reconcile metadata a real Host mutation needs. It is generated from the
	// pinned Owner publication, never derived from the public READ catalog, so
	// the 21 Owner MUTATION bindings stay private execution metadata and no
	// public MUTATION Tool is added.
	ownerDir := options.OwnerDir
	if ownerDir == "" {
		// The canonical catalog lives at <root>/contracts/provider-bindings/v3,
		// so the repository root is three levels above its directory. Deriving the
		// pinned Owner publication from the catalog path keeps generation
		// independent of the process working directory.
		ownerDir = filepath.Join(
			filepath.Dir(options.CatalogPath),
			"..", "..", "..",
			filepath.FromSlash(runtimebindings.OwnerDirectory),
		)
	}
	runtimePackage, err := runtimebindings.Generate(runtimebindings.Options{
		OwnerDir:        ownerDir,
		ProviderVersion: options.ProviderVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("interfacepkg: %w", err)
	}
	provider := providerManifest{
		APIVersion:              RuntimeBindingAPIVersionV2,
		ProviderID:              "ca-client-tools.sbi",
		ProviderVersion:         options.ProviderVersion,
		Protocol:                ProviderProtocol,
		BackendCatalogDigest:    loaded.Digest,
		Transport:               transportBinding{Type: "stdio", Argv: []string{"./ca-client-tools", "provider", "serve"}},
		InterfacePackagePath:    InterfacePackagePath,
		InterfaceSnapshotDigest: snapshotDigest,
		RuntimeBindingsPath:     runtimebindings.SidecarName,
		RuntimeBindingsDigest:   sha256Digest(runtimePackage.Sidecar),
		Bindings:                bindings,
	}
	providerBytes, err := encodeYAML(provider)
	if err != nil {
		return nil, err
	}
	runtimeFiles := make([]GeneratedFile, 0, len(runtimePackage.Files))
	for _, file := range runtimePackage.Files {
		runtimeFiles = append(runtimeFiles, GeneratedFile{Path: file.Path, Bytes: file.Bytes})
	}
	return &Result{
		PackageID:               loaded.Interface.PackageID,
		PackageVersion:          options.PackageVersion,
		ProviderVersion:         options.ProviderVersion,
		BackendCatalogDigest:    loaded.Digest,
		InterfaceSnapshotDigest: snapshotDigest,
		Files:                   all,
		ProviderManifest:        providerBytes,
		RuntimeBindingsManifest: runtimePackage.Sidecar,
		RuntimeBindingsDigest:   sha256Digest(runtimePackage.Sidecar),
		RuntimeBindingsFiles:    runtimeFiles,
	}, nil
}

// buildExports formats the `/2` export set from the canonical Tool/Schema
// source. It fails closed on anything the Compiler `/2` golden rules cannot
// express: exactly one Callable per Capability, exactly one Capability claim per
// Callable, observation => READ, and resolvable input/output Schema references.
func buildExports(loaded *catalog.Catalog, schemaByID map[string]GeneratedFile) ([]packageExport, error) {
	owner := loaded.Interface.Owner
	exports := make([]packageExport, 0, 2*len(loaded.Tools)+len(schemaByID))
	claimed := make(map[string]string, len(loaded.Tools))
	callableIDs := make(map[string]bool, len(loaded.Tools))
	for _, tool := range loaded.Tools {
		if len(tool.Capabilities) != 1 {
			return nil, fmt.Errorf(
				"interfacepkg: Tool %q declares %d Capabilities; Compiler /2 requires exactly one Capability per Callable",
				tool.CallableID, len(tool.Capabilities))
		}
		capabilityID := tool.Capabilities[0]
		if previous, duplicate := claimed[capabilityID]; duplicate {
			return nil, fmt.Errorf(
				"interfacepkg: Capability %q is claimed by Callable %q and Callable %q; Compiler /2 requires exactly one Callable per Capability",
				capabilityID, previous, tool.CallableID)
		}
		claimed[capabilityID] = tool.CallableID
		if callableIDs[tool.CallableID] {
			return nil, fmt.Errorf("interfacepkg: duplicate Callable identity %q", tool.CallableID)
		}
		callableIDs[tool.CallableID] = true
		if tool.Kind != "operation" && tool.Kind != "observation" {
			return nil, fmt.Errorf("interfacepkg: Tool %q declares callableKind %q; /2 accepts operation or observation", tool.CallableID, tool.Kind)
		}
		if tool.Effect != catalog.EffectRead && tool.Effect != catalog.EffectMutation {
			return nil, fmt.Errorf("interfacepkg: Tool %q declares effect %q; /2 accepts READ or MUTATION", tool.CallableID, tool.Effect)
		}
		if tool.Kind == "observation" && tool.Effect != catalog.EffectRead {
			return nil, fmt.Errorf("interfacepkg: observation Tool %q must have Effect=READ", tool.CallableID)
		}
		inputRef := tool.InputSchemaID
		if tool.Kind == "observation" {
			// An observation's Compiler callable input is its query-context
			// Schema; the catalog rejects an observation that declares
			// inputSchema instead.
			inputRef = tool.QueryContextSchemaID
		}
		if inputRef == "" {
			return nil, fmt.Errorf("interfacepkg: Tool %q does not declare an input Schema", tool.CallableID)
		}
		if _, declared := schemaByID[inputRef]; !declared {
			return nil, fmt.Errorf("interfacepkg: Tool %q input Schema %q is not exported", tool.CallableID, inputRef)
		}
		if _, declared := schemaByID[tool.OutputSchemaID]; !declared {
			return nil, fmt.Errorf("interfacepkg: Tool %q output Schema %q is not exported", tool.CallableID, tool.OutputSchemaID)
		}
		exports = append(exports,
			packageExport{Kind: "capability", ID: capabilityID, Owner: owner, Callables: []string{tool.CallableID}},
			packageExport{
				Kind:            "callable",
				ID:              tool.CallableID,
				Owner:           owner,
				CallableKind:    tool.Kind,
				Effect:          string(tool.Effect),
				InputSchemaRef:  inputRef,
				OutputSchemaRef: tool.OutputSchemaID,
			},
		)
	}
	schemaIDs := make([]string, 0, len(schemaByID))
	for id := range schemaByID {
		schemaIDs = append(schemaIDs, id)
	}
	sort.Strings(schemaIDs)
	for _, id := range schemaIDs {
		exports = append(exports, packageExport{
			Kind:    "schema",
			ID:      id,
			Owner:   owner,
			Dialect: SchemaDialectG4,
			Path:    schemaByID[id].Path,
		})
	}
	sort.Slice(exports, func(i, j int) bool {
		if exports[i].Kind != exports[j].Kind {
			return exports[i].Kind < exports[j].Kind
		}
		return exports[i].ID < exports[j].ID
	})
	return exports, nil
}

// Write stages one generated package: <out>/interface/* and <out>/provider.yaml.
func (result *Result) Write(out string) error {
	interfaceDir := filepath.Join(out, InterfacePackagePath)
	if err := os.MkdirAll(interfaceDir, 0o755); err != nil {
		return err
	}
	for _, file := range result.Files {
		target := filepath.Join(interfaceDir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, file.Bytes, 0o644); err != nil {
			return err
		}
	}
	for _, file := range result.RuntimeBindingsFiles {
		target := filepath.Join(out, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, file.Bytes, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(out, ProviderManifestName), result.ProviderManifest, 0o644)
}

// Verify checks an already staged package against a fresh generation from the
// same canonical catalog. Any difference is a hard failure.
func Verify(out string, options Options) (*Result, error) {
	expected, err := Generate(options)
	if err != nil {
		return nil, err
	}
	interfaceDir := filepath.Join(out, InterfacePackagePath)
	for _, file := range expected.Files {
		actual, err := os.ReadFile(filepath.Join(interfaceDir, filepath.FromSlash(file.Path)))
		if err != nil {
			return nil, fmt.Errorf("interfacepkg: staged package is missing %s: %w", file.Path, err)
		}
		if !bytes.Equal(actual, file.Bytes) {
			return nil, fmt.Errorf("interfacepkg: staged %s differs from the canonical generation", file.Path)
		}
	}
	expectedPaths := make(map[string]bool, len(expected.Files))
	for _, file := range expected.Files {
		expectedPaths[file.Path] = true
	}
	actualPaths := make([]string, 0)
	var walk func(string, string) error
	walk = func(root, relative string) error {
		children, err := os.ReadDir(filepath.Join(root, relative))
		if err != nil {
			return err
		}
		for _, child := range children {
			childRelative := path.Join(relative, child.Name())
			if child.IsDir() {
				if err := walk(root, childRelative); err != nil {
					return err
				}
				continue
			}
			actualPaths = append(actualPaths, childRelative)
		}
		return nil
	}
	if err := walk(interfaceDir, ""); err != nil {
		return nil, err
	}
	for _, actual := range actualPaths {
		if !expectedPaths[actual] {
			return nil, fmt.Errorf("interfacepkg: staged package contains an unexpected file %s", actual)
		}
	}
	provider, err := os.ReadFile(filepath.Join(out, ProviderManifestName))
	if err != nil {
		return nil, fmt.Errorf("interfacepkg: staged package is missing %s: %w", ProviderManifestName, err)
	}
	if !bytes.Equal(provider, expected.ProviderManifest) {
		return nil, fmt.Errorf("interfacepkg: staged %s differs from the canonical generation", ProviderManifestName)
	}
	for _, file := range expected.RuntimeBindingsFiles {
		actual, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(file.Path)))
		if err != nil {
			return nil, fmt.Errorf("interfacepkg: staged runtime file is missing %s: %w", file.Path, err)
		}
		if !bytes.Equal(actual, file.Bytes) {
			return nil, fmt.Errorf("interfacepkg: staged runtime file %s differs from the canonical generation", file.Path)
		}
	}
	return expected, nil
}

// SnapshotDigest computes the frozen CA-SKILL-DEPENDENCY-SNAPSHOT v1 digest.
// Paths are sorted by their raw bytes; every file, including package.json, is
// covered. Input order is not significant.
//
// The digest is a Host runtime-binding value, not a `/2` package field: the
// Interface Package contract deliberately defines no digest and the manifest
// must not carry one.
func SnapshotDigest(files []GeneratedFile) string {
	ordered := append([]GeneratedFile(nil), files...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	hash := sha256.New()
	_, _ = hash.Write([]byte(snapshotDigestDomain))
	var u32 [4]byte
	var u64 [8]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(ordered)))
	_, _ = hash.Write(u32[:])
	for _, file := range ordered {
		pathBytes := []byte(file.Path)
		binary.BigEndian.PutUint32(u32[:], uint32(len(pathBytes)))
		_, _ = hash.Write(u32[:])
		_, _ = hash.Write(pathBytes)
		binary.BigEndian.PutUint64(u64[:], uint64(len(file.Bytes)))
		_, _ = hash.Write(u64[:])
		_, _ = hash.Write(file.Bytes)
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// packageManifest is the closed connectionagent.io/interface-package/2 wire
// shape. Every object is emitted without unknown or optional-absent fields, so
// the serialized manifest satisfies the frozen additionalProperties:false
// schema.
type packageManifest struct {
	APIVersion     string              `json:"apiVersion"`
	PackageID      string              `json:"packageId"`
	Version        string              `json:"version"`
	LanguageTarget string              `json:"languageTarget"`
	Publisher      packagePublisher    `json:"publisher"`
	Dependencies   []packageDependency `json:"dependencies"`
	Exports        []packageExport     `json:"exports"`
	Files          []packageFile       `json:"files"`
}

type packagePublisher struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type packageDependency struct {
	Alias     string `json:"alias"`
	PackageID string `json:"packageId"`
	Version   string `json:"version"`
}

// packageExport is the union of the four `/2` export kinds. Kind selects which
// optional fields are emitted; a zero field is omitted so that a capability
// export never serializes callable fields and vice versa.
type packageExport struct {
	Kind            string   `json:"kind"`
	ID              string   `json:"id"`
	Owner           string   `json:"owner"`
	Callables       []string `json:"callables,omitempty"`
	CallableKind    string   `json:"callableKind,omitempty"`
	Effect          string   `json:"effect,omitempty"`
	InputSchemaRef  string   `json:"inputSchemaRef,omitempty"`
	OutputSchemaRef string   `json:"outputSchemaRef,omitempty"`
	ScopePolicyRef  string   `json:"scopePolicyRef,omitempty"`
	Dialect         string   `json:"dialect,omitempty"`
	Path            string   `json:"path,omitempty"`
	Pointer         string   `json:"pointer,omitempty"`
}

type packageFile struct {
	Path string `json:"path"`
}

var (
	packageIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	posixPathPattern = regexp.MustCompile(`^[^/\\:][^/\\:]*(?:/[^/\\:]+)*$`)
	pointerPattern   = regexp.MustCompile(`^(#|#/.*)$`)
)

// validateManifest enforces the `/2` rules the JSON Schema cannot express plus
// the closed shape this generator emits. It is deliberately independent of the
// pinned Schema file so it can be unit-tested with synthetic manifests.
func validateManifest(manifest *packageManifest) error {
	if manifest.APIVersion != InterfacePackageAPIVersion {
		return fmt.Errorf("apiVersion must be %s", InterfacePackageAPIVersion)
	}
	if manifest.LanguageTarget != LanguageTarget {
		return fmt.Errorf("languageTarget must be %s", LanguageTarget)
	}
	if !packageIDPattern.MatchString(manifest.PackageID) || len(manifest.PackageID) > 512 {
		return fmt.Errorf("packageId %q is not a stable package identity", manifest.PackageID)
	}
	if manifest.Version == "" || len(manifest.Version) > 80 {
		return fmt.Errorf("version must be non-empty and at most 80 characters")
	}
	if manifest.Publisher.ID == "" || len(manifest.Publisher.ID) > 240 {
		return fmt.Errorf("publisher.id must be non-empty and at most 240 characters")
	}
	switch manifest.Publisher.Kind {
	case catalog.PublisherKindOwner, catalog.PublisherKindProvider,
		catalog.PublisherKindHostContext, catalog.PublisherKind3GPPCommon:
	default:
		return fmt.Errorf("publisher.kind %q is not a /2 Publisher kind", manifest.Publisher.Kind)
	}
	if manifest.Dependencies == nil {
		return fmt.Errorf("dependencies must be an explicit array (possibly empty)")
	}
	if manifest.Exports == nil || len(manifest.Exports) == 0 {
		return fmt.Errorf("exports must contain at least one export")
	}
	if manifest.Files == nil || len(manifest.Files) == 0 {
		return fmt.Errorf("files must contain at least one file")
	}
	aliases := make(map[string]bool, len(manifest.Dependencies))
	for _, dependency := range manifest.Dependencies {
		if dependency.Alias == "" || len(dependency.Alias) > 128 {
			return fmt.Errorf("dependency alias must be non-empty and at most 128 characters")
		}
		if aliases[dependency.Alias] {
			return fmt.Errorf("duplicate dependency alias %q", dependency.Alias)
		}
		aliases[dependency.Alias] = true
		if !packageIDPattern.MatchString(dependency.PackageID) || dependency.Version == "" {
			return fmt.Errorf("dependency %q identity is incomplete", dependency.Alias)
		}
	}
	files := make(map[string]bool, len(manifest.Files))
	for _, file := range manifest.Files {
		if !posixPathPattern.MatchString(file.Path) || len(file.Path) > 240 {
			return fmt.Errorf("file path %q is not a normalized POSIX package path", file.Path)
		}
		if files[file.Path] {
			return fmt.Errorf("duplicate file path %q", file.Path)
		}
		files[file.Path] = true
	}
	callables := make(map[string]packageExport, len(manifest.Exports))
	schemas := make(map[string]packageExport, len(manifest.Exports))
	claimed := make(map[string]string, len(manifest.Exports))
	seen := make(map[string]bool, len(manifest.Exports))
	capabilityCount, callableCount, schemaCount, evidenceCount := 0, 0, 0, 0
	for _, export := range manifest.Exports {
		if export.ID == "" || export.Owner == "" {
			return fmt.Errorf("export id and owner are required")
		}
		key := export.Kind + "\x00" + export.ID
		if seen[key] {
			return fmt.Errorf("duplicate %s export %q", export.Kind, export.ID)
		}
		seen[key] = true
		switch export.Kind {
		case "capability":
			capabilityCount++
			if len(export.Callables) != 1 {
				return fmt.Errorf("Capability %q must have exactly one Callable membership", export.ID)
			}
			if export.CallableKind != "" || export.Effect != "" || export.InputSchemaRef != "" ||
				export.OutputSchemaRef != "" || export.ScopePolicyRef != "" || export.Dialect != "" ||
				export.Path != "" || export.Pointer != "" {
				return fmt.Errorf("Capability %q carries fields of another export kind", export.ID)
			}
			callableID := export.Callables[0]
			if previous, duplicate := claimed[callableID]; duplicate && previous != export.ID {
				return fmt.Errorf("Callable %q belongs to more than one Capability", callableID)
			}
			claimed[callableID] = export.ID
		case "callable":
			callableCount++
			if export.CallableKind != "operation" && export.CallableKind != "observation" {
				return fmt.Errorf("Callable %q callableKind must be operation or observation", export.ID)
			}
			if export.Effect != "READ" && export.Effect != "MUTATION" {
				return fmt.Errorf("Callable %q effect must be READ or MUTATION", export.ID)
			}
			if export.CallableKind == "observation" && export.Effect != "READ" {
				return fmt.Errorf("observation Callable %q must have Effect=READ", export.ID)
			}
			if export.InputSchemaRef == "" || export.OutputSchemaRef == "" {
				return fmt.Errorf("Callable %q input/output Schema references are required", export.ID)
			}
			if len(export.Callables) != 0 || export.Dialect != "" || export.Path != "" || export.Pointer != "" {
				return fmt.Errorf("Callable %q carries fields of another export kind", export.ID)
			}
			callables[export.ID] = export
		case "schema":
			schemaCount++
			if export.Dialect != SchemaDialectG4 && export.Dialect != SchemaDialectOpenAPI30 {
				return fmt.Errorf("Schema %q dialect must be g4 or openapi-3.0", export.ID)
			}
			if export.Path == "" || !files[export.Path] {
				return fmt.Errorf("Schema %q path is not declared in files", export.ID)
			}
			if export.Pointer != "" && !pointerPattern.MatchString(export.Pointer) {
				return fmt.Errorf("Schema %q pointer is not an RFC 6901 fragment", export.ID)
			}
			if len(export.Callables) != 0 || export.CallableKind != "" || export.Effect != "" ||
				export.InputSchemaRef != "" || export.OutputSchemaRef != "" {
				return fmt.Errorf("Schema %q carries fields of another export kind", export.ID)
			}
			schemas[export.ID] = export
		case "evidenceGuarantee":
			evidenceCount++
			if export.Path == "" || !files[export.Path] {
				return fmt.Errorf("evidenceGuarantee %q path is not declared in files", export.ID)
			}
			if len(export.Callables) != 0 || export.CallableKind != "" || export.Effect != "" ||
				export.InputSchemaRef != "" || export.OutputSchemaRef != "" ||
				export.Dialect != "" || export.Pointer != "" {
				return fmt.Errorf("evidenceGuarantee %q carries fields of another export kind", export.ID)
			}
		default:
			return fmt.Errorf("unknown export kind %q", export.Kind)
		}
	}
	for _, capability := range manifest.Exports {
		if capability.Kind != "capability" || len(capability.Callables) != 1 {
			continue
		}
		if _, ok := callables[capability.Callables[0]]; !ok {
			return fmt.Errorf("Capability %q membership does not resolve to a Callable", capability.ID)
		}
	}
	for _, callable := range callables {
		if _, resolved := claimed[callable.ID]; !resolved {
			return fmt.Errorf("Callable %q is not claimed by exactly one Capability", callable.ID)
		}
		if _, ok := schemas[callable.InputSchemaRef]; !ok {
			return fmt.Errorf("Callable %q input Schema %q is not exported", callable.ID, callable.InputSchemaRef)
		}
		if _, ok := schemas[callable.OutputSchemaRef]; !ok {
			return fmt.Errorf("Callable %q output Schema %q is not exported", callable.ID, callable.OutputSchemaRef)
		}
	}
	// Schema-only package rules: zero Capability and zero Callable is legal, but
	// then at least one Schema must be exported and no evidenceGuarantee may be
	// present. An empty or evidence-only package is not schema-only.
	if capabilityCount == 0 && callableCount == 0 {
		if schemaCount == 0 {
			return fmt.Errorf("Schema-only Interface Package must export at least one Schema")
		}
		if evidenceCount > 0 {
			return fmt.Errorf("Schema-only Interface Package must not export evidenceGuarantee")
		}
	}
	return nil
}

type providerManifest struct {
	APIVersion              string           `yaml:"apiVersion"`
	ProviderID              string           `yaml:"providerId"`
	ProviderVersion         string           `yaml:"providerVersion"`
	Protocol                string           `yaml:"protocol"`
	BackendCatalogDigest    string           `yaml:"backendCatalogDigest"`
	Transport               transportBinding `yaml:"transport"`
	InterfacePackagePath    string           `yaml:"interfacePackagePath"`
	InterfaceSnapshotDigest string           `yaml:"interfaceSnapshotDigest"`
	RuntimeBindingsPath     string           `yaml:"runtimeBindingsPath"`
	RuntimeBindingsDigest   string           `yaml:"runtimeBindingsDigest"`
	Bindings                []runtimeBinding `yaml:"bindings"`
}

type transportBinding struct {
	Type string   `yaml:"type"`
	Argv []string `yaml:"argv"`
}

type runtimeBinding struct {
	PublicCallableID   string `yaml:"publicCallableId"`
	BackendOperationID string `yaml:"backendOperationId"`
}

// loadSchemaSources reads every declared standalone Schema source, converts it
// to canonical JSON and proves its $id matches the declared identity.
func loadSchemaSources(contractDir string, loaded *catalog.Catalog) ([]GeneratedFile, map[string]GeneratedFile, error) {
	byID := make(map[string]GeneratedFile, len(loaded.SchemaFiles))
	files := make([]GeneratedFile, 0, len(loaded.SchemaFiles))
	for _, source := range loaded.SchemaFiles {
		raw, err := os.ReadFile(filepath.Join(contractDir, filepath.FromSlash(source.Path)))
		if err != nil {
			return nil, nil, fmt.Errorf("interfacepkg: read Schema source %s: %w", source.Path, err)
		}
		if strings.HasSuffix(strings.ToLower(source.Path), ".json") {
			// A normative JSON Schema is exported byte-for-byte. The design
			// requires the Codec Output Schema to be copied verbatim, not
			// re-encoded through the YAML canonicalization path.
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil || decoded == nil {
				return nil, nil, fmt.Errorf("interfacepkg: Schema source %s is not a JSON object", source.Path)
			}
			if decoded["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
				return nil, nil, fmt.Errorf("interfacepkg: Schema source %s must declare the Draft 2020-12 $schema", source.Path)
			}
			if decoded["$id"] != source.ID {
				return nil, nil, fmt.Errorf("interfacepkg: Schema source %s $id does not match the declared identity %s", source.Path, source.ID)
			}
			outPath := source.Path
			if !strings.HasPrefix(outPath, "schemas/") || !strings.HasSuffix(outPath, ".schema.json") {
				return nil, nil, fmt.Errorf("interfacepkg: Schema source %s must map to schemas/*.schema.json", source.Path)
			}
			file := GeneratedFile{Path: outPath, Bytes: raw}
			if _, duplicate := byID[source.ID]; duplicate {
				return nil, nil, fmt.Errorf("interfacepkg: duplicate Schema identity %s", source.ID)
			}
			byID[source.ID] = file
			files = append(files, file)
			continue
		}
		var document any
		if err := yaml.Unmarshal(raw, &document); err != nil {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s is not valid YAML: %w", source.Path, err)
		}
		encoded, err := encodeJSON(document)
		if err != nil {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s: %w", source.Path, err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded == nil {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s is not a JSON object", source.Path)
		}
		if decoded["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s must declare the Draft 2020-12 $schema", source.Path)
		}
		if decoded["$id"] != source.ID {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s $id does not match the declared identity %s", source.Path, source.ID)
		}
		outPath := strings.TrimSuffix(source.Path, path.Ext(source.Path)) + ".json"
		if !strings.HasPrefix(outPath, "schemas/") || !strings.HasSuffix(outPath, ".schema.json") {
			return nil, nil, fmt.Errorf("interfacepkg: Schema source %s must map to schemas/*.schema.json", source.Path)
		}
		file := GeneratedFile{Path: outPath, Bytes: encoded}
		if _, duplicate := byID[source.ID]; duplicate {
			return nil, nil, fmt.Errorf("interfacepkg: duplicate Schema identity %s", source.ID)
		}
		byID[source.ID] = file
		files = append(files, file)
	}
	for _, tool := range loaded.Tools {
		for _, id := range []string{tool.InputSchemaID, tool.QueryContextSchemaID, tool.OutputSchemaID, tool.ReceiptSchemaID} {
			if id == "" {
				continue
			}
			if _, exists := byID[id]; !exists {
				return nil, nil, fmt.Errorf("interfacepkg: Tool %s references an undeclared Schema %s", tool.CallableID, id)
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, byID, nil
}

// encodeJSON is the single deterministic JSON encoding: sorted object keys,
// two-space indentation and exactly one trailing newline.
func encodeJSON(value any) ([]byte, error) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

func encodeYAML(value any) ([]byte, error) {
	encoded, err := yaml.Marshal(value)
	if err != nil {
		return nil, err
	}
	if !bytes.HasSuffix(encoded, []byte("\n")) {
		encoded = append(encoded, '\n')
	}
	return encoded, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sha256Digest(data []byte) string {
	return "sha256:" + sha256Hex(data)
}

// validVersion accepts only exact SemVer without build metadata or ranges.
func validVersion(value string) bool {
	if value == "" || len(value) > 128 || strings.ContainsAny(value, "*^~<>=|, +") {
		return false
	}
	core := value
	if index := strings.IndexByte(core, '-'); index >= 0 {
		if index == 0 || index == len(core)-1 {
			return false
		}
		core = core[:index]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return false
		}
		for index := 0; index < len(part); index++ {
			if part[index] < '0' || part[index] > '9' {
				return false
			}
		}
	}
	return true
}
