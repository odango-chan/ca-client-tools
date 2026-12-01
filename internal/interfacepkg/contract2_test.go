package interfacepkg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The pinned frozen Compiler `/2` Interface Package contract. The copy is
// byte-for-byte identical to ca-skill-compiler contracts/2 at commit 0edefe7;
// see contracts/interface-package-2.SOURCE.md.
const (
	pinnedContractSchemaPath   = "contracts/interface-package-2.schema.json"
	pinnedContractSchemaSHA256 = "2534bf6eaea7c6160747ad93ec59dd067d0209d179201167e05dfcb638239264"
)

// pinnedContractSchema loads and compiles the frozen `/2` schema.
func pinnedContractSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(pinnedContractSchemaPath)))
	if err != nil {
		t.Fatalf("read pinned /2 contract schema: %v", err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != pinnedContractSchemaSHA256 {
		t.Fatalf("pinned /2 contract schema SHA-256 = %s, want %s", got, pinnedContractSchemaSHA256)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode pinned /2 contract schema: %v", err)
	}
	const schemaURL = "urn:connectionagent:ca-skill-compiler:compiler-api:interface-package:2"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(schemaURL, document); err != nil {
		t.Fatalf("register pinned /2 contract schema: %v", err)
	}
	compiled, err := compiler.Compile(schemaURL)
	if err != nil {
		t.Fatalf("compile pinned /2 contract schema: %v", err)
	}
	return compiled
}

func validateAgainstPinnedSchema(t *testing.T, schema *jsonschema.Schema, raw []byte) error {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode instance for schema validation: %v", err)
	}
	return schema.Validate(instance)
}

func validateManifestMap(t *testing.T, schema *jsonschema.Schema, manifest map[string]any) error {
	t.Helper()
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("encode synthetic manifest: %v", err)
	}
	return validateAgainstPinnedSchema(t, schema, raw)
}

// validSchemaOnlyManifest is a legal Schema-only `/2` package (no Capability and
// no Callable export), used to exercise the Schema-only rules.
func validSchemaOnlyManifest() map[string]any {
	return map[string]any{
		"apiVersion":     InterfacePackageAPIVersion,
		"packageId":      "urn:test:host-context",
		"version":        "1.6.0",
		"languageTarget": LanguageTarget,
		"publisher":      map[string]any{"id": "urn:test:host", "kind": "host-context"},
		"dependencies":   []any{},
		"exports": []any{
			map[string]any{
				"kind": "schema", "id": "urn:test:context:subject:v1", "owner": "host-context",
				"dialect": "g4", "path": "schemas/subject.schema.json",
			},
		},
		"files": []any{map[string]any{"path": "schemas/subject.schema.json"}},
	}
}

// TestGeneratedPackageMatchesFrozenContractSchema validates a generated package
// manifest against the frozen Compiler `/2` schema byte-for-byte copy.
func TestGeneratedPackageMatchesFrozenContractSchema(t *testing.T) {
	schema := pinnedContractSchema(t)
	result := generateV3ForTest(t, testPackageVersion)
	if err := validateAgainstPinnedSchema(t, schema, manifestBytes(t, result)); err != nil {
		t.Fatalf("generated /2 package does not satisfy the frozen schema: %v", err)
	}
}

// TestFrozenContractSchemaRejectsDigestFields proves a Publisher-invented digest
// field is rejected, never ignored.
func TestFrozenContractSchemaRejectsDigestFields(t *testing.T) {
	schema := pinnedContractSchema(t)
	cases := []struct {
		name   string
		mutate func(manifest map[string]any)
	}{
		{
			name: "file sha256",
			mutate: func(manifest map[string]any) {
				manifest["files"] = []any{map[string]any{
					"path":   "schemas/subject.schema.json",
					"sha256": "sha256:0000000000000000000000000000000000000000000000000000000000000000",
				}}
			},
		},
		{
			name: "top level packageDigest",
			mutate: func(manifest map[string]any) {
				manifest["packageDigest"] = "sha256:0000"
			},
		},
		{
			name: "file digest",
			mutate: func(manifest map[string]any) {
				manifest["files"] = []any{map[string]any{
					"path":   "schemas/subject.schema.json",
					"digest": "sha256:0000",
				}}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manifest := validSchemaOnlyManifest()
			testCase.mutate(manifest)
			if err := validateManifestMap(t, schema, manifest); err == nil {
				t.Fatalf("frozen /2 schema accepted a digest/sha256 field")
			}
		})
	}
}

// TestFrozenContractSchemaRejectsGoldenRuleCardinality proves the frozen schema
// fixes exactly one Callable per Capability and one Callable claim each.
func TestFrozenContractSchemaRejectsGoldenRuleCardinality(t *testing.T) {
	schema := pinnedContractSchema(t)
	newManifest := func(callables []any) map[string]any {
		return map[string]any{
			"apiVersion":     InterfacePackageAPIVersion,
			"packageId":      "urn:test:package",
			"version":        "1.6.0",
			"languageTarget": LanguageTarget,
			"publisher":      map[string]any{"id": "urn:test:publisher", "kind": "provider"},
			"dependencies":   []any{},
			"exports": []any{
				map[string]any{"kind": "capability", "id": "test.capability", "owner": "o", "callables": callables},
				map[string]any{
					"kind": "callable", "id": "test.callable", "owner": "o",
					"callableKind": "observation", "effect": "READ",
					"inputSchemaRef": "urn:test:in", "outputSchemaRef": "urn:test:out",
				},
				map[string]any{"kind": "schema", "id": "urn:test:in", "owner": "o", "dialect": "g4", "path": "schemas/in.schema.json"},
				map[string]any{"kind": "schema", "id": "urn:test:out", "owner": "o", "dialect": "g4", "path": "schemas/out.schema.json"},
			},
			"files": []any{
				map[string]any{"path": "schemas/in.schema.json"},
				map[string]any{"path": "schemas/out.schema.json"},
			},
		}
	}
	cases := []struct {
		name      string
		callables []any
	}{
		{name: "zero callables", callables: []any{}},
		{name: "two callables", callables: []any{"test.callable", "test.other"}},
		{name: "duplicate callable", callables: []any{"test.callable", "test.callable"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateManifestMap(t, schema, newManifest(testCase.callables)); err == nil {
				t.Fatalf("frozen /2 schema accepted a Capability with %d Callables", len(testCase.callables))
			}
		})
	}
	// The same manifest with exactly one Callable is legal.
	if err := validateManifestMap(t, schema, newManifest([]any{"test.callable"})); err != nil {
		t.Fatalf("frozen /2 schema rejected a one-to-one Capability/Callable package: %v", err)
	}
}

// TestFrozenContractSchemaSchemaOnlyRules proves the Schema-only package rules:
// schema-only is legal; empty, evidence-only and schema+evidence are not.
func TestFrozenContractSchemaSchemaOnlyRules(t *testing.T) {
	schema := pinnedContractSchema(t)
	if err := validateManifestMap(t, schema, validSchemaOnlyManifest()); err != nil {
		t.Fatalf("frozen /2 schema rejected a legal Schema-only package: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(manifest map[string]any)
	}{
		{
			name: "empty exports",
			mutate: func(manifest map[string]any) {
				manifest["exports"] = []any{}
			},
		},
		{
			name: "evidence only",
			mutate: func(manifest map[string]any) {
				manifest["exports"] = []any{map[string]any{
					"kind": "evidenceGuarantee", "id": "urn:test:evidence", "owner": "o",
					"path": "evidence/guarantee.json",
				}}
				manifest["files"] = []any{map[string]any{"path": "evidence/guarantee.json"}}
			},
		},
		{
			name: "schema plus evidence",
			mutate: func(manifest map[string]any) {
				manifest["exports"] = append(manifest["exports"].([]any), map[string]any{
					"kind": "evidenceGuarantee", "id": "urn:test:evidence", "owner": "o",
					"path": "evidence/guarantee.json",
				})
				manifest["files"] = append(manifest["files"].([]any), map[string]any{"path": "evidence/guarantee.json"})
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manifest := validSchemaOnlyManifest()
			testCase.mutate(manifest)
			if err := validateManifestMap(t, schema, manifest); err == nil {
				t.Fatalf("frozen /2 schema accepted an invalid Schema-only package: %s", testCase.name)
			}
		})
	}
}

// TestValidateManifestObservationEffectAndMembership proves the generator's own
// fail-closed golden rules that the JSON Schema alone cannot express.
func TestValidateManifestObservationEffectAndMembership(t *testing.T) {
	base := func() packageManifest {
		return packageManifest{
			APIVersion:     InterfacePackageAPIVersion,
			PackageID:      "urn:test:package",
			Version:        "1.6.0",
			LanguageTarget: LanguageTarget,
			Publisher:      packagePublisher{ID: "urn:test:publisher", Kind: "provider"},
			Dependencies:   []packageDependency{},
			Exports: []packageExport{
				{Kind: "capability", ID: "test.capability", Owner: "o", Callables: []string{"test.callable"}},
				{
					Kind: "callable", ID: "test.callable", Owner: "o",
					CallableKind: "observation", Effect: "READ",
					InputSchemaRef: "urn:test:in", OutputSchemaRef: "urn:test:out",
				},
				{Kind: "schema", ID: "urn:test:in", Owner: "o", Dialect: SchemaDialectG4, Path: "schemas/in.schema.json"},
				{Kind: "schema", ID: "urn:test:out", Owner: "o", Dialect: SchemaDialectG4, Path: "schemas/out.schema.json"},
			},
			Files: []packageFile{
				{Path: "schemas/in.schema.json"},
				{Path: "schemas/out.schema.json"},
			},
		}
	}
	if manifest := base(); validateManifest(&manifest) != nil {
		t.Fatalf("baseline manifest rejected: %v", validateManifest(&manifest))
	}

	cases := []struct {
		name    string
		mutate  func(manifest *packageManifest)
		wantSub string
	}{
		{
			name: "observation with MUTATION",
			mutate: func(manifest *packageManifest) {
				manifest.Exports[1].Effect = "MUTATION"
			},
			wantSub: "observation",
		},
		{
			name: "callable not claimed by a capability",
			mutate: func(manifest *packageManifest) {
				manifest.Exports[0].Callables = []string{}
			},
			wantSub: "exactly one Callable membership",
		},
		{
			name: "capability claims unknown callable",
			mutate: func(manifest *packageManifest) {
				manifest.Exports[0].Callables = []string{"test.missing"}
			},
			wantSub: "does not resolve to a Callable",
		},
		{
			name: "callable claims two capabilities",
			mutate: func(manifest *packageManifest) {
				manifest.Exports = append(manifest.Exports, packageExport{
					Kind: "capability", ID: "test.other", Owner: "o", Callables: []string{"test.callable"},
				})
			},
			wantSub: "more than one Capability",
		},
		{
			name: "unresolvable input Schema reference",
			mutate: func(manifest *packageManifest) {
				manifest.Exports[1].InputSchemaRef = "urn:test:missing"
			},
			wantSub: "not exported",
		},
		{
			name: "schema path not declared in files",
			mutate: func(manifest *packageManifest) {
				manifest.Exports[2].Path = "schemas/undeclared.schema.json"
			},
			wantSub: "not declared in files",
		},
		{
			name: "invalid publisher kind",
			mutate: func(manifest *packageManifest) {
				manifest.Publisher.Kind = "vendor"
			},
			wantSub: "Publisher kind",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manifest := base()
			testCase.mutate(&manifest)
			err := validateManifest(&manifest)
			if err == nil {
				t.Fatalf("validateManifest accepted %s", testCase.name)
			}
			if !contains(err.Error(), testCase.wantSub) {
				t.Fatalf("validateManifest error = %q, want it to mention %q", err, testCase.wantSub)
			}
		})
	}
}

func contains(value, substring string) bool {
	return bytes.Contains([]byte(value), []byte(substring))
}
