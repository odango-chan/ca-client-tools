package codec

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	providerbindings "github.com/odango-chan/ca-client-tools/contracts/provider-bindings"
)

// This file is O-01 of the D-026-P12 contract: a published-contract consistency
// guard for the normative projection whitelist that both family Output Schemas
// carry in their projection description.
//
// The guard reads the Schema bytes the candidate Interface Package actually
// exports, parses the whitelist block with the rules the central design fixes,
// and compares the result with the Producer execution tables. It is a guard, not
// a consumer: Host/T2 production parsing and consumption stay in the later
// consumption phase.

// Normative block delimiters and empty-set token of the whitelist carrier. They
// are part of the published contract: changing them requires a contract change,
// not a code tweak.
const (
	projectionBlockOpen      = "[[profile-field-ownership]]"
	projectionBlockClose     = "[[/profile-field-ownership]]"
	projectionEmptySet       = "none"
	projectionUnknownProfile = "UNKNOWN"
)

var (
	projectionProfilePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	projectionFieldPattern   = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
)

// parseProjectionWhitelist parses the single normative whitelist block of one
// published projection description.
//
// Parsing rules (SR-026 §3.3, D-026-P12):
//   - R-1: exactly one open marker and one close marker, in that order, with no
//     nesting. A missing, duplicated, reversed or nested marker is an error.
//   - R-2: everything outside the markers is illustrative text and is never
//     parsed. A declaration written outside the block is ignored, not honoured.
//   - R-3: the block holds `profile = fields ;` rows. Whitespace (space, tab, CR,
//     LF) is allowed around `=`, `|` and `;` and between rows, not inside a
//     token. A row without a terminating `;` is an error.
//   - R-4: `none` is the empty set and must be the only token on the right-hand
//     side. An empty right-hand side is an error, not an empty set.
//   - R-5: a profile may be declared once. A duplicate declaration is an error.
//   - R-6: a field may appear once per profile. A duplicate field is an error.
func parseProjectionWhitelist(description string) (map[string][]string, error) {
	opener := strings.Index(description, projectionBlockOpen)
	closer := strings.Index(description, projectionBlockClose)
	switch {
	case opener < 0 && closer < 0:
		return nil, fmt.Errorf("whitelist block is missing: neither %q nor %q is present", projectionBlockOpen, projectionBlockClose)
	case opener < 0:
		return nil, fmt.Errorf("whitelist block is missing its opener %q", projectionBlockOpen)
	case closer < 0:
		return nil, fmt.Errorf("whitelist block is missing its closer %q", projectionBlockClose)
	case closer < opener:
		return nil, fmt.Errorf("whitelist block closer %q precedes its opener", projectionBlockClose)
	}
	body := description[opener+len(projectionBlockOpen) : closer]
	trailing := description[closer+len(projectionBlockClose):]
	if strings.Contains(body, projectionBlockOpen) || strings.Contains(trailing, projectionBlockOpen) {
		return nil, fmt.Errorf("whitelist block opener %q appears more than once", projectionBlockOpen)
	}
	if strings.Contains(trailing, projectionBlockClose) {
		return nil, fmt.Errorf("whitelist block closer %q appears more than once", projectionBlockClose)
	}

	whitelist := map[string][]string{}
	segments := strings.Split(body, ";")
	// Everything after the last ';' must be whitespace: a row without a
	// terminating ';' would otherwise be silently dropped.
	if tail := segments[len(segments)-1]; strings.TrimSpace(tail) != "" {
		return nil, fmt.Errorf("whitelist row %q is not terminated by ';'", truncateForMessage(tail))
	}
	for _, segment := range segments[:len(segments)-1] {
		row := strings.TrimSpace(segment)
		if row == "" {
			continue
		}
		profile, fields, err := parseProjectionRow(row)
		if err != nil {
			return nil, err
		}
		if _, duplicate := whitelist[profile]; duplicate {
			return nil, fmt.Errorf("profile %q is declared more than once", profile)
		}
		whitelist[profile] = fields
	}
	if len(whitelist) == 0 {
		return nil, errors.New("whitelist block declares no profile")
	}
	return whitelist, nil
}

func parseProjectionRow(row string) (string, []string, error) {
	parts := strings.Split(row, "=")
	if len(parts) != 2 {
		return "", nil, fmt.Errorf("whitelist row %q must be exactly one `profile = fields` assignment", truncateForMessage(row))
	}
	profile := strings.TrimSpace(parts[0])
	if !projectionProfilePattern.MatchString(profile) {
		return "", nil, fmt.Errorf("whitelist row %q has an invalid profile identifier", truncateForMessage(row))
	}
	raw := strings.TrimSpace(parts[1])
	if raw == "" {
		return "", nil, fmt.Errorf("profile %q declares an empty field list; write %q for the empty set", profile, projectionEmptySet)
	}
	if raw == projectionEmptySet {
		return profile, nil, nil
	}
	seen := map[string]bool{}
	fields := make([]string, 0, 4)
	for _, token := range strings.Split(raw, "|") {
		field := strings.TrimSpace(token)
		if field == projectionEmptySet {
			return "", nil, fmt.Errorf("profile %q combines %q with fields", profile, projectionEmptySet)
		}
		if !projectionFieldPattern.MatchString(field) {
			return "", nil, fmt.Errorf("profile %q declares the invalid field token %q", profile, token)
		}
		if seen[field] {
			return "", nil, fmt.Errorf("profile %q declares field %q more than once", profile, field)
		}
		seen[field] = true
		fields = append(fields, field)
	}
	return profile, fields, nil
}

// validateProjectionWhitelist enforces the whole contract for one published
// Output Schema document:
//
//	R-7: the declared profile set is exactly the expected profile set.
//	R-8: every declared field set equals the Producer execution table entry.
//	R-9: every declared field exists in the Schema's projection.properties.
//	R-10: UNKNOWN is declared and empty, because an unknown profile never
//	      projects a field.
func validateProjectionWhitelist(schema []byte, expected map[string][]string) error {
	var document map[string]any
	if err := json.Unmarshal(schema, &document); err != nil {
		return fmt.Errorf("decode published Schema: %w", err)
	}
	properties, ok := document["properties"].(map[string]any)
	if !ok {
		return errors.New("published Schema has no properties object")
	}
	projection, ok := properties["projection"].(map[string]any)
	if !ok {
		return errors.New("published Schema has no projection property")
	}
	description, ok := projection["description"].(string)
	if !ok || description == "" {
		return errors.New("published projection has no description")
	}
	declaredProperties, ok := projection["properties"].(map[string]any)
	if !ok {
		return errors.New("published projection has no properties object")
	}

	whitelist, err := parseProjectionWhitelist(description)
	if err != nil {
		return err
	}
	// R-10 is checked first so a non-empty UNKNOWN row is reported as the
	// contract violation it is, not as a generic table mismatch.
	unknown, present := whitelist[projectionUnknownProfile]
	if !present {
		return fmt.Errorf("profile %q is missing from the whitelist block", projectionUnknownProfile)
	}
	if len(unknown) != 0 {
		return fmt.Errorf("profile %q must declare %q, got %v", projectionUnknownProfile, projectionEmptySet, unknown)
	}
	for profile := range whitelist {
		if _, known := expected[profile]; !known {
			return fmt.Errorf("profile %q is not a declared profile of this family", profile)
		}
	}
	for profile, want := range expected {
		got, present := whitelist[profile]
		if !present {
			return fmt.Errorf("profile %q is missing from the whitelist block", profile)
		}
		if !sameFieldSet(got, want) {
			return fmt.Errorf("profile %q declares %v but the execution table holds %v", profile, got, want)
		}
		for _, field := range got {
			if _, declared := declaredProperties[field]; !declared {
				return fmt.Errorf("profile %q declares field %q that projection.properties does not declare", profile, field)
			}
		}
	}
	return nil
}

func sameFieldSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	a := append([]string(nil), left...)
	b := append([]string(nil), right...)
	sort.Strings(a)
	sort.Strings(b)
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func truncateForMessage(value string) string {
	const limit = 60
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}

// expectedNASProjectionWhitelist derives the expected whitelist from the
// Producer execution table, keyed by the published messageType name.
func expectedNASProjectionWhitelist(t *testing.T, name string) map[string][]string {
	t.Helper()
	expected := make(map[string][]string, len(nasMessageProfiles)+1)
	for code, profile := range nasMessageProfiles {
		fields, declared := nasProjectionProfiles[code]
		if !declared {
			t.Fatalf("%s: message type %#x has no projection profile", name, code)
		}
		expected[profile.Name] = append([]string(nil), fields...)
	}
	expected[projectionUnknownProfile] = nil
	return expected
}

// expectedN2ProjectionWhitelist derives the expected whitelist from the Producer
// execution table, keyed by the published root name.
func expectedN2ProjectionWhitelist(t *testing.T, name string) map[string][]string {
	t.Helper()
	expected := make(map[string][]string, len(n2ProjectionProfiles)+1)
	for root, fields := range n2ProjectionProfiles {
		expected[root] = append([]string(nil), fields...)
	}
	expected[projectionUnknownProfile] = nil
	return expected
}

// projectionDescription returns the projection description of one published
// Schema document.
func projectionDescription(t *testing.T, schema []byte) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(schema, &document); err != nil {
		t.Fatalf("decode published Schema: %v", err)
	}
	projection, ok := document["properties"].(map[string]any)["projection"].(map[string]any)
	if !ok {
		t.Fatal("published Schema has no projection property")
	}
	description, ok := projection["description"].(string)
	if !ok || description == "" {
		t.Fatal("published projection has no description")
	}
	return description
}

// withProjectionDescription returns the published Schema with one mutated
// projection description, so a rule can be proven against the same document the
// guard reads.
func withProjectionDescription(t *testing.T, schema []byte, mutate func(string) string) []byte {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(schema, &document); err != nil {
		t.Fatalf("decode published Schema: %v", err)
	}
	properties := document["properties"].(map[string]any)
	projection := properties["projection"].(map[string]any)
	projection["description"] = mutate(projection["description"].(string))
	mutated, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("encode mutated Schema: %v", err)
	}
	return mutated
}

// TestPublishedProjectionWhitelistMatchesExecutionTable is O-01: the whitelist
// block of both exported family Output Schemas must parse, declare every profile
// exactly once, match the Producer execution tables field for field, and name
// only fields the same Schema declares.
func TestPublishedProjectionWhitelistMatchesExecutionTable(t *testing.T) {
	nas := expectedNASProjectionWhitelist(t, "NAS")
	if err := validateProjectionWhitelist(providerbindings.NAS5GSMDecodeOutputSchema, nas); err != nil {
		t.Fatalf("published NAS Output Schema violates the projection whitelist contract: %v", err)
	}
	n2 := expectedN2ProjectionWhitelist(t, "N2")
	if err := validateProjectionWhitelist(providerbindings.N2SMTransferDecodeOutputSchema, n2); err != nil {
		t.Fatalf("published N2 Output Schema violates the projection whitelist contract: %v", err)
	}
}

// TestProjectionWhitelistCoversEveryLifecycleProfile states the coverage claim
// the contract makes: NAS declares the twelve lifecycle message types, N2
// declares the six frozen roots, each exactly once, plus the empty UNKNOWN row.
func TestProjectionWhitelistCoversEveryLifecycleProfile(t *testing.T) {
	nas, err := parseProjectionWhitelist(projectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema))
	if err != nil {
		t.Fatalf("parse NAS whitelist: %v", err)
	}
	if len(nas) != len(nasMessageProfiles)+1 {
		t.Fatalf("NAS whitelist declares %d profiles, want %d lifecycle profiles plus UNKNOWN", len(nas), len(nasMessageProfiles))
	}
	for code, profile := range nasMessageProfiles {
		if _, present := nas[profile.Name]; !present {
			t.Fatalf("NAS whitelist does not declare message type %#x (%s)", code, profile.Name)
		}
	}

	n2, err := parseProjectionWhitelist(projectionDescription(t, providerbindings.N2SMTransferDecodeOutputSchema))
	if err != nil {
		t.Fatalf("parse N2 whitelist: %v", err)
	}
	if len(n2) != len(SupportedN2Roots())+1 {
		t.Fatalf("N2 whitelist declares %d profiles, want six roots plus UNKNOWN", len(n2))
	}
	for _, root := range SupportedN2Roots() {
		if _, present := n2[root]; !present {
			t.Fatalf("N2 whitelist does not declare root %s", root)
		}
	}
}

// TestProjectionWhitelistRejectsMalformedBlocks proves that each rule the
// contract fixes actually rejects the input it is meant to reject. Every case
// mutates the description of the real exported NAS Schema, so the guard runs on
// the same document shape it validates in production.
func TestProjectionWhitelistRejectsMalformedBlocks(t *testing.T) {
	expected := expectedNASProjectionWhitelist(t, "NAS")
	description := projectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema)
	body := description[strings.Index(description, projectionBlockOpen)+len(projectionBlockOpen) : strings.Index(description, projectionBlockClose)]
	row := func(profile string) string {
		for _, segment := range strings.Split(body, ";") {
			if strings.HasPrefix(strings.TrimSpace(segment), profile+" ") {
				return strings.TrimSpace(segment) + ";"
			}
		}
		t.Fatalf("row %q not found in the published block", profile)
		return ""
	}
	accept := row("PDU_SESSION_ESTABLISHMENT_ACCEPT")

	cases := []struct {
		name   string
		mutate func(string) string
		want   string
	}{
		{
			name:   "missing block",
			mutate: func(text string) string { return text[:strings.Index(text, projectionBlockOpen)] },
			want:   "missing",
		},
		{
			name: "duplicate block",
			mutate: func(text string) string {
				return text + " " + text[strings.Index(text, projectionBlockOpen):]
			},
			want: "appears more than once",
		},
		{
			name: "reversed markers",
			mutate: func(text string) string {
				opener := strings.Index(text, projectionBlockOpen)
				closer := strings.Index(text, projectionBlockClose)
				return text[:opener] + projectionBlockClose + text[opener+len(projectionBlockOpen):closer] +
					projectionBlockOpen + text[closer+len(projectionBlockClose):]
			},
			want: "precedes its opener",
		},
		{
			name:   "row without terminator",
			mutate: func(text string) string { return strings.Replace(text, "UNKNOWN = none;", "UNKNOWN = none", 1) },
			want:   "not terminated by ';'",
		},
		{
			name:   "missing empty set token",
			mutate: func(text string) string { return strings.Replace(text, "UNKNOWN = none;", "UNKNOWN = ;", 1) },
			want:   "empty field list",
		},
		{
			name: "none combined with fields",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_MODIFICATION_COMPLETE = none;", "PDU_SESSION_MODIFICATION_COMPLETE = none|cause5gsm;", 1)
			},
			want: "combines",
		},
		{
			name: "duplicate field",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST = cause5gsm|cause5gsm;", 1)
			},
			want: "more than once",
		},
		{
			name: "invalid field token",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST = Cause5gsm;", 1)
			},
			want: "invalid field token",
		},
		{
			name: "duplicate profile",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST = cause5gsm; "+accept, 1)
			},
			want: "declared more than once",
		},
		{
			name: "unknown profile",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST = cause5gsm; PDU_SESSION_BOGUS = cause5gsm;", 1)
			},
			want: "not a declared profile",
		},
		{
			name: "missing profile",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm; ", "", 1)
			},
			want: "is missing from the whitelist block",
		},
		{
			name: "drift from the execution table",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST = cause5gsm|dnn;", 1)
			},
			want: "execution table holds",
		},
		{
			name: "missing UNKNOWN row",
			mutate: func(text string) string {
				return strings.Replace(text, " UNKNOWN = none;", "", 1)
			},
			want: "is missing from the whitelist block",
		},
		{
			name: "UNKNOWN with fields",
			mutate: func(text string) string {
				return strings.Replace(text, "UNKNOWN = none;", "UNKNOWN = cause5gsm;", 1)
			},
			want: "must declare",
		},
		{
			name: "syntax error in a row",
			mutate: func(text string) string {
				return strings.Replace(text, "PDU_SESSION_RELEASE_REQUEST = cause5gsm;", "PDU_SESSION_RELEASE_REQUEST cause5gsm;", 1)
			},
			want: "exactly one `profile = fields` assignment",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			mutated := withProjectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema, testCase.mutate)
			err := validateProjectionWhitelist(mutated, expected)
			if err == nil {
				t.Fatalf("malformed whitelist was accepted")
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error %q does not mention %q", err, testCase.want)
			}
		})
	}
}

// TestProjectionWhitelistRejectsFieldMissingFromSchemaProperties proves rule
// R-9 independently of the execution table: the whitelist and the table still
// agree, but the Schema itself stopped declaring one of the fields.
func TestProjectionWhitelistRejectsFieldMissingFromSchemaProperties(t *testing.T) {
	expected := expectedNASProjectionWhitelist(t, "NAS")
	var document map[string]any
	if err := json.Unmarshal(providerbindings.NAS5GSMDecodeOutputSchema, &document); err != nil {
		t.Fatalf("decode published Schema: %v", err)
	}
	projection := document["properties"].(map[string]any)["projection"].(map[string]any)
	properties := projection["properties"].(map[string]any)
	if _, declared := properties["cause5gsm"]; !declared {
		t.Fatal("control Schema does not declare cause5gsm")
	}
	delete(properties, "cause5gsm")
	mutated, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("encode mutated Schema: %v", err)
	}
	err = validateProjectionWhitelist(mutated, expected)
	if err == nil {
		t.Fatal("a whitelist field the Schema does not declare was accepted")
	}
	if !strings.Contains(err.Error(), "projection.properties does not declare") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestProjectionWhitelistIgnoresIllustrativeText proves rule R-2: a declaration
// written outside the normative block is descriptive text and never enters the
// whitelist. The prose of the real Schema is extended with a conflicting row and
// the guard still sees exactly the published contract.
func TestProjectionWhitelistIgnoresIllustrativeText(t *testing.T) {
	expected := expectedNASProjectionWhitelist(t, "NAS")
	description := projectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema)
	mutated := withProjectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema, func(text string) string {
		return "Illustrative only: PDU_SESSION_RELEASE_REQUEST = dnn|rawN1; PDU_SESSION_BOGUS = cause5gsm; " + text
	})
	if err := validateProjectionWhitelist(mutated, expected); err != nil {
		t.Fatalf("illustrative text outside the block changed the parse: %v", err)
	}
	// The same text without the block must not be mistaken for a whitelist.
	bare := withProjectionDescription(t, providerbindings.NAS5GSMDecodeOutputSchema, func(text string) string {
		return "PDU_SESSION_RELEASE_REQUEST = cause5gsm; UNKNOWN = none; " + description[:strings.Index(description, projectionBlockOpen)]
	})
	if err := validateProjectionWhitelist(bare, expected); err == nil {
		t.Fatal("a description without the normative block was accepted")
	}
}

// TestProjectionWhitelistRejectsDuplicateOpener proves the block cannot be
// smuggled in twice with different content.
func TestProjectionWhitelistRejectsDuplicateOpener(t *testing.T) {
	_, err := parseProjectionWhitelist(projectionBlockOpen + " A = none; " + projectionBlockClose + " " + projectionBlockOpen + " B = none; " + projectionBlockClose)
	if err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("duplicate opener was accepted: %v", err)
	}
}
