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

// The /2 Interface Package declares dialect "g4" for every Schema export, and
// the CA-SL G.4 keyword allowlist is owned by the pinned Compiler
// (ca-skill-compiler @ 996b536, internal/compiler/schema_g4.go).
//
// The Compiler only walks the Schema closure a Skill actually references, so an
// exported Schema that uses a keyword outside the allowlist can pass the /2 link
// gate and still be unusable for any consumer that links it later. This guard
// keeps every exported Schema inside the frozen dialect, which is what makes the
// published constraints real for a G.4 consumer.
var g4Keywords = map[string]bool{
	"$schema": true, "$id": true, "title": true, "description": true,
	"default": true, "examples": true, "$ref": true,
	"type": true, "properties": true, "required": true, "additionalProperties": true,
	"items": true, "minItems": true, "maxItems": true,
	"minLength": true, "maxLength": true,
	"minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true,
	"enum": true, "const": true,
}

var g4Types = map[string]bool{
	"string": true, "integer": true, "number": true, "boolean": true,
	"object": true, "array": true, "null": true,
}

// TestExportedSchemasStayInsideFrozenG4Dialect is the dialect guard for the
// published package.
func TestExportedSchemasStayInsideFrozenG4Dialect(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(CatalogPathV3)))
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	loaded, err := catalog.Parse(raw)
	if err != nil {
		t.Fatalf("parse catalog: %v", err)
	}
	if len(loaded.SchemaFiles) == 0 {
		t.Fatal("catalog declares no Schema export")
	}
	contractDir := filepath.Dir(filepath.Join(root, filepath.FromSlash(CatalogPathV3)))
	codecOutputs := 0
	for _, source := range loaded.SchemaFiles {
		source := source
		t.Run(source.ID, func(t *testing.T) {
			document := readSchemaDocument(t, filepath.Join(contractDir, filepath.FromSlash(source.Path)), source.Path)
			if reported, _ := document["$id"].(string); reported != source.ID {
				t.Fatalf("$id = %q, want the declared identity %q", reported, source.ID)
			}
			walkG4Schema(t, document, source.Path)
			if strings.HasPrefix(source.Path, "schemas/codec/") {
				codecOutputs++
			}
		})
	}
	if codecOutputs != 2 {
		t.Fatalf("expected the two family-level Codec Output Schemas among the exports, found %d", codecOutputs)
	}
}

func readSchemaDocument(t *testing.T, path, display string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", display, err)
	}
	var document map[string]any
	if filepath.Ext(path) == ".json" {
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatalf("decode %s: %v", display, err)
		}
		return document
	}
	var decoded any
	if err := yaml.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode %s: %v", display, err)
	}
	normalized, err := encodeJSON(decoded)
	if err != nil {
		t.Fatalf("normalize %s: %v", display, err)
	}
	if err := json.Unmarshal(normalized, &document); err != nil {
		t.Fatalf("decode normalized %s: %v", display, err)
	}
	return document
}

// walkG4Schema applies the allowlist and the structural rules of the pinned
// Compiler to one Schema node.
func walkG4Schema(t *testing.T, node map[string]any, path string) {
	t.Helper()
	declared := declaredG4Types(t, node, path)
	declaredProperties := map[string]bool{}
	// `required` may be visited before `properties`, so the declared property
	// names are collected first.
	if properties, ok := node["properties"].(map[string]any); ok {
		for name := range properties {
			declaredProperties[name] = true
		}
	}
	for keyword, value := range node {
		if !g4Keywords[keyword] {
			t.Errorf("%s: keyword %q is outside the frozen G.4 allowlist", path, keyword)
			continue
		}
		switch keyword {
		case "type":
			// Validated by declaredG4Types.
		case "properties":
			properties, ok := value.(map[string]any)
			if !ok {
				t.Errorf("%s: properties must be a mapping", path)
				continue
			}
			if declared != nil && !declared["object"] {
				t.Errorf("%s: properties require type object", path)
			}
			for name, child := range properties {
				declaredProperties[name] = true
				childNode, ok := child.(map[string]any)
				if !ok {
					t.Errorf("%s: property %q must be a Schema", path, name)
					continue
				}
				walkG4Schema(t, childNode, path+".properties."+name)
			}
		case "required":
			entries, ok := value.([]any)
			if !ok || len(entries) == 0 {
				t.Errorf("%s: required must be a non-empty sequence", path)
			}
			for _, entry := range entries {
				name, ok := entry.(string)
				if !ok || name == "" {
					t.Errorf("%s: required entries must be non-empty strings", path)
					continue
				}
				if !declaredProperties[name] {
					t.Errorf("%s: required %q is not a declared property", path, name)
				}
			}
		case "items":
			childNode, ok := value.(map[string]any)
			if !ok {
				t.Errorf("%s: items must be one Schema", path)
				continue
			}
			if declared != nil && !declared["array"] {
				t.Errorf("%s: items requires type array", path)
			}
			walkG4Schema(t, childNode, path+".items")
		case "additionalProperties":
			if _, ok := value.(bool); !ok {
				t.Errorf("%s: additionalProperties must be a boolean", path)
			}
		case "enum":
			entries, ok := value.([]any)
			if !ok || len(entries) == 0 {
				t.Errorf("%s: enum must be a non-empty sequence", path)
			}
		case "$ref":
			reference, ok := value.(string)
			if !ok {
				t.Errorf("%s: $ref must be a string", path)
				continue
			}
			if reference == "" || containsFragment(reference) {
				t.Errorf("%s: $ref must be an absolute Schema identity without a fragment", path)
			}
		case "minItems", "maxItems", "minLength", "maxLength", "minimum", "maximum":
			if _, ok := value.(float64); !ok {
				t.Errorf("%s: %s must be a number", path, keyword)
			}
		}
	}
	if minLength, ok := node["minLength"].(float64); ok {
		if maxLength, ok := node["maxLength"].(float64); ok && minLength > maxLength {
			t.Errorf("%s: minLength must not exceed maxLength", path)
		}
	}
}

func declaredG4Types(t *testing.T, node map[string]any, path string) map[string]bool {
	t.Helper()
	value, present := node["type"]
	if !present {
		return nil
	}
	names := make([]string, 0, 2)
	switch typed := value.(type) {
	case string:
		names = append(names, typed)
	case []any:
		for _, entry := range typed {
			name, ok := entry.(string)
			if !ok {
				t.Errorf("%s: type entries must be strings", path)
				continue
			}
			names = append(names, name)
		}
	default:
		t.Errorf("%s: type must be a string or an array of strings", path)
		return nil
	}
	declared := make(map[string]bool, len(names))
	for _, name := range names {
		if !g4Types[name] {
			t.Errorf("%s: type %q is not a G.4 type", path, name)
			continue
		}
		declared[name] = true
	}
	return declared
}

func containsFragment(reference string) bool {
	for index := 0; index < len(reference); index++ {
		if reference[index] == '#' {
			return true
		}
	}
	return false
}
