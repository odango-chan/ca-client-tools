package interfacepkg

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The Compiler `/2` link gate exercises a real ca-skill-compiler 3.0.0
// `skillc2` binary. It is skipped when CA_SKILLC2 is unset so ordinary
// `go test ./...` stays hermetic; the release workflow sets it once the
// Compiler 3.0.0 release exists. A package that passes `skillc2 check` is
// consumable, not Provider 2.0.0 accepted: G0-06 stays MISSING.
const compiler2Env = "CA_SKILLC2"

func repoRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("could not locate the repository root")
		}
		directory = parent
	}
}

func compiler2Path(t *testing.T) string {
	t.Helper()
	binary := os.Getenv(compiler2Env)
	if binary == "" {
		t.Skip("CA_SKILLC2 is not set: skipping the real Compiler /2 link gate")
	}
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("CA_SKILLC2 does not name an executable: %v", err)
	}
	return binary
}

// requestFile is one base64-encoded snapshot/source file. []byte marshals as a
// base64 JSON string, matching the /2 BuildRequest wire.
type requestFile struct {
	Path  string `json:"path"`
	Bytes []byte `json:"bytes"`
}

type buildPublisher struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type resolvedDependency2 struct {
	DependencyID         string         `json:"dependencyId"`
	Kind                 string         `json:"kind"`
	StablePackageID      string         `json:"stablePackageId"`
	Version              string         `json:"version"`
	Publisher            buildPublisher `json:"publisher"`
	LanguageTarget       string         `json:"languageTarget"`
	InterfacePackagePath string         `json:"interfacePackagePath"`
	Files                []requestFile  `json:"files"`
}

type buildRequest2 struct {
	APIVersion           string                `json:"apiVersion"`
	LanguageTarget       string                `json:"languageTarget"`
	Files                []requestFile         `json:"files"`
	ResolvedDependencies []resolvedDependency2 `json:"resolvedDependencies"`
}

type compiler2Diagnostic struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

type compiler2Result struct {
	APIVersion  string                `json:"apiVersion"`
	Success     bool                  `json:"success"`
	Diagnostics []compiler2Diagnostic `json:"diagnostics"`
}

// exampleSkillDir is the CA-SL 1.6.0 consumer fixture exercised by the /2 gate.
const (
	exampleSkillRoot    = "examples/interface-package-2-skill"
	exampleCapabilityID = "openamsm.nf.metrics.read"
)

// packageCapabilityIDs returns the Capability export identities of a generated
// package in manifest order.
func packageCapabilityIDs(t *testing.T, result *Result) []string {
	t.Helper()
	var manifest packageManifest
	if err := json.Unmarshal(manifestBytes(t, result), &manifest); err != nil {
		t.Fatalf("decode package.json: %v", err)
	}
	ids := make([]string, 0, len(manifest.Exports))
	for _, export := range manifest.Exports {
		if export.Kind == "capability" {
			ids = append(ids, export.ID)
		}
	}
	if len(ids) == 0 {
		t.Fatal("generated package exports no Capability")
	}
	return ids
}

// skillFilesFromExample reads the CA-SL 1.6.0 example skill package that links
// the generated Interface Package through exampleCapabilityID.
func skillFilesFromExample(t *testing.T) []requestFile {
	t.Helper()
	root := filepath.Join(repoRoot(t), filepath.FromSlash(exampleSkillRoot))
	files := make([]requestFile, 0, 4)
	err := filepath.Walk(root, func(current string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		// Only the skills/ subtree is Skill source; README.md is not.
		relative, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if !strings.HasPrefix(relative, "skills/") {
			return nil
		}
		raw, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		files = append(files, requestFile{Path: relative, Bytes: raw})
		return nil
	})
	if err != nil {
		t.Fatalf("read example /2 skill: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("example /2 skill is empty")
	}
	return files
}

// buildRequest2For packages the generated /2 Interface Package as one resolved
// dependency snapshot plus the Skill source files.
func buildRequest2For(t *testing.T, result *Result, snapshotFiles []GeneratedFile) buildRequest2 {
	t.Helper()
	files := make([]requestFile, 0, len(snapshotFiles))
	for _, file := range snapshotFiles {
		files = append(files, requestFile{Path: file.Path, Bytes: file.Bytes})
	}
	var manifest packageManifest
	if err := json.Unmarshal(manifestBytes(t, result), &manifest); err != nil {
		t.Fatalf("decode package.json: %v", err)
	}
	return buildRequest2{
		APIVersion:     "connectionagent.io/compiler-build-request/2",
		LanguageTarget: LanguageTarget,
		Files:          skillFilesFromExample(t),
		ResolvedDependencies: []resolvedDependency2{{
			DependencyID:    "ca",
			Kind:            "interface-package",
			StablePackageID: result.PackageID,
			Version:         result.PackageVersion,
			Publisher: buildPublisher{
				ID:   manifest.Publisher.ID,
				Kind: manifest.Publisher.Kind,
			},
			LanguageTarget:       manifest.LanguageTarget,
			InterfacePackagePath: PackageManifestName,
			Files:                files,
		}},
	}
}

// runCompiler2 writes and executes one skillc2 check/build/verify, returning the
// parsed result and the combined diagnostics text.
func runCompiler2(t *testing.T, binary, command string, request buildRequest2) (compiler2Result, string) {
	t.Helper()
	return runCompiler2In(t, binary, command, request, t.TempDir())
}

func runCompiler2In(t *testing.T, binary, command string, request buildRequest2, dir string) (compiler2Result, string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create compiler working directory: %v", err)
	}
	encoded, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		t.Fatalf("encode build request: %v", err)
	}
	requestPath := filepath.Join(dir, "request.json")
	if err := os.WriteFile(requestPath, encoded, 0o644); err != nil {
		t.Fatalf("write build request: %v", err)
	}
	arguments := []string{command, "--request", requestPath}
	out := filepath.Join(dir, "out")
	switch command {
	case "build":
		arguments = append(arguments, "--out", out)
	case "verify":
		arguments = append(arguments, "--artifact", out)
	}
	run := exec.Command(binary, arguments...)
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	runErr := run.Run()
	diagnostics := stdout.String() + stderr.String()
	var parsed compiler2Result
	if trimmed := strings.TrimSpace(stdout.String()); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
			t.Fatalf("decode compiler result: %v\n%s", err, diagnostics)
		}
	}
	if runErr != nil && parsed.Success {
		t.Fatalf("compiler exited non-zero but reported success:\n%s", diagnostics)
	}
	return parsed, diagnostics
}

// TestCompiler2CheckAcceptsGeneratedInterfacePackage is the /2 link gate: the
// real Compiler 3.0.0 must accept the generated Interface Package snapshot,
// link a CA-SL 1.6.0 Skill against its Capability, build the deterministic
// artifact and verify that same artifact. A pass here means the package is
// consumable, not that Provider 2.0.0 is accepted: G0-06 stays MISSING.
func TestCompiler2CheckAcceptsGeneratedInterfacePackage(t *testing.T) {
	binary := compiler2Path(t)
	result := generateV3ForTest(t, testPackageVersion)
	if ids := packageCapabilityIDs(t, result); !slices.Contains(ids, exampleCapabilityID) {
		t.Fatalf("generated package does not export the example Capability %q: %v", exampleCapabilityID, ids)
	}
	request := buildRequest2For(t, result, result.Files)

	parsed, diagnostics := runCompiler2(t, binary, "check", request)
	if !parsed.Success || len(parsed.Diagnostics) != 0 {
		t.Fatalf("Compiler /2 did not accept the generated Interface Package:\n%s", diagnostics)
	}

	workdir := t.TempDir()
	built, buildDiagnostics := runCompiler2In(t, binary, "build", request, workdir)
	if !built.Success {
		t.Fatalf("Compiler /2 did not build an artifact:\n%s", buildDiagnostics)
	}
	procedure := filepath.Join(workdir, "out", "skills", "inspect-nf-metrics", "compiled", "procedure.json")
	if _, err := os.Stat(procedure); err != nil {
		t.Fatalf("Compiler /2 reported BUILD without the compiled procedure: %v", err)
	}
	verified, verifyDiagnostics := runCompiler2In(t, binary, "verify", request, workdir)
	if !verified.Success {
		t.Fatalf("Compiler /2 did not verify the built artifact:\n%s", verifyDiagnostics)
	}
}

// TestCompiler2RejectsLegacyV1Alpha1Manifest proves the same snapshot fails
// closed as soon as the manifest claims the removed v1alpha1 wire. The Compiler
// has no compatibility path for it.
func TestCompiler2RejectsLegacyV1Alpha1Manifest(t *testing.T) {
	binary := compiler2Path(t)
	result := generateV3ForTest(t, testPackageVersion)
	legacyFiles := make([]GeneratedFile, len(result.Files))
	copy(legacyFiles, result.Files)
	patched := false
	for index, file := range legacyFiles {
		if file.Path != PackageManifestName {
			continue
		}
		updated := strings.Replace(string(file.Bytes),
			`"apiVersion": "`+InterfacePackageAPIVersion+`"`,
			`"apiVersion": "connectionagent.io/interface-package/v1alpha1"`, 1)
		if updated == string(file.Bytes) {
			t.Fatal("package.json does not declare the /2 apiVersion")
		}
		legacyFiles[index].Bytes = []byte(updated)
		patched = true
	}
	if !patched {
		t.Fatal("package.json missing from the generated package")
	}
	request := buildRequest2For(t, result, legacyFiles)

	parsed, diagnostics := runCompiler2(t, binary, "check", request)
	if parsed.Success {
		t.Fatalf("Compiler /2 accepted a legacy v1alpha1 manifest:\n%s", diagnostics)
	}
	found := false
	for _, diagnostic := range parsed.Diagnostics {
		if diagnostic.Code == "API_VERSION_MISMATCH" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected API_VERSION_MISMATCH, got:\n%s", diagnostics)
	}
}
