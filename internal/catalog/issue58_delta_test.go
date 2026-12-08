package catalog_test

import (
	"sort"
	"testing"

	"github.com/odango-chan/ca-client-tools/internal/catalog"
)

// Issue #58: the Provider typed MAS handler table is the implementation input for
// a future qualified Runtime Bindings sidecar. These tests pin the invariants that
// the sidecar work depends on, so a future change cannot silently drop an Owner
// 1.6.0 mutation handler or resurrect a retired callable as Skill-facing.
//
// The authoritative Owner inventory is re-derived from the real publication by
// tools/issue58_owner_delta.py; the sets below are the recorded reference for the
// unit-level guard.

// ownerMAS160Mutations is the exact MUTATION callable set published by Owner
// owner-mas-1.6.0 (21 of its 23 operations).
var ownerMAS160Mutations = []string{
	"CA.CREATE_CHARGING",
	"IAM.ALLOCATE_ADDRESS",
	"PA.CREATE_SM_POLICY",
	"PA.DELETE_SM_POLICY_C",
	"PA.UPDATE_SM_POLICY",
	"SAA.SECONDARY_AUTH",
	"SC.CREATE_SM_CONTEXT",
	"SC.REGISTER_UECM",
	"SC.RELEASE_SM_CONTEXT_C",
	"SC.VALIDATE_SUBSCRIPTION",
	"SE.EMIT_EVENTS",
	"SE.EMIT_RELEASE_EVENT_C",
	"SSM.BUILD_RELEASE_COMMAND",
	"SSM.RELEASE_CONFIRM_N1",
	"SSM.RELEASE_CONFIRM_N2",
	"SSM.SIGNAL_UE_AN",
	"UPN.CREATE_UP_SESSION",
	"UPN.DELETE_UP_SESSION",
	"UPN.MODIFY_QOS_DELTA",
	"UPN.MODIFY_UP_SESSION",
	"UPS.DECIDE_ANCHOR",
}

// ownerRetiredFromPublic must never be exposed as a Skill-facing callable.
var ownerRetiredFromPublic = []string{
	"SSM.PARSE_N1_MODIFY",
	"SSM.PARSE_N1_RELEASE",
}

// ownerInternalOnly must never be Skill-callable.
var ownerInternalOnly = []string{"MAS.RECONCILE"}

// loadTypedCatalog loads the embedded catalog and installs the typed MAS
// bindings, returning the private binding set keyed by Owner callable identity.
func loadTypedCatalog(t *testing.T) map[string]catalog.Binding {
	t.Helper()
	loaded, err := catalog.Load()
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}
	if err := catalog.InstallTypedMASBindings(loaded); err != nil {
		t.Fatalf("InstallTypedMASBindings: %v", err)
	}
	byCallable := make(map[string]catalog.Binding, len(loaded.Bindings))
	for _, binding := range loaded.Bindings {
		if binding.SourceOperationID != "" {
			byCallable[binding.SourceOperationID] = binding
		}
	}
	return byCallable
}

func TestEveryOwnerMAS160MutationHasATypedHandler(t *testing.T) {
	byCallable := loadTypedCatalog(t)
	var missing []string
	for _, callable := range ownerMAS160Mutations {
		if _, ok := byCallable[callable]; !ok {
			missing = append(missing, callable)
		}
	}
	sort.Strings(missing)
	if len(missing) != 0 {
		t.Fatalf(
			"Owner 1.6.0 mutations with no Provider typed handler: %v",
			missing,
		)
	}
}

func TestOwnerMutationHandlersAreAllMutations(t *testing.T) {
	byCallable := loadTypedCatalog(t)
	for _, callable := range ownerMAS160Mutations {
		binding, ok := byCallable[callable]
		if !ok {
			t.Fatalf("%s: typed handler missing", callable)
		}
		if binding.Effect != catalog.EffectMutation {
			t.Fatalf(
				"%s: typed handler effect = %q, want MUTATION",
				callable, string(binding.Effect),
			)
		}
	}
}

// TestRetiredCallablesAreNotSkillFacing guards the sidecar work: a retired Owner
// callable must not surface as a public Tool that a published sidecar would
// project as Skill-facing.
func TestRetiredCallablesAreNotSkillFacing(t *testing.T) {
	loaded, err := catalog.Load()
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}
	if err := catalog.InstallTypedMASBindings(loaded); err != nil {
		t.Fatalf("InstallTypedMASBindings: %v", err)
	}
	public := make(map[string]bool, len(loaded.Tools))
	for _, tool := range loaded.Tools {
		public[tool.CallableID] = true
	}
	var leaked []string
	for _, callable := range ownerRetiredFromPublic {
		if public[callable] {
			leaked = append(leaked, callable)
		}
	}
	if len(leaked) != 0 {
		t.Fatalf(
			"retired Owner callables are exposed as public Tools: %v "+
				"(issue #58: protocol decoding belongs to the family-level Free5GC "+
				"Codec, not a Skill-facing business callable)",
			leaked,
		)
	}
}

func TestInternalOnlyCallableIsNotSkillFacing(t *testing.T) {
	loaded, err := catalog.Load()
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}
	public := make(map[string]bool, len(loaded.Tools))
	for _, tool := range loaded.Tools {
		public[tool.CallableID] = true
	}
	for _, callable := range ownerInternalOnly {
		if public[callable] {
			t.Fatalf(
				"runtime-internal-only callable %q must not be a public Tool",
				callable,
			)
		}
	}
}

// TestPublicInterfaceStaysReadOnly pins the deliberate separation: the public
// Compiler /2 Interface Package is the protocol/query READ surface. Business
// mutations belong to the private Runtime Bindings sidecar.
func TestPublicInterfaceStaysReadOnly(t *testing.T) {
	loaded, err := catalog.Load()
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}
	if len(loaded.Tools) == 0 {
		t.Fatal("public Tool set is empty")
	}
	for _, tool := range loaded.Tools {
		if tool.Effect != catalog.EffectRead {
			t.Fatalf(
				"public Interface Package tool %q has effect %q; the public package "+
					"must stay READ-only (issue #58)",
				tool.CallableID, string(tool.Effect),
			)
		}
	}
}
