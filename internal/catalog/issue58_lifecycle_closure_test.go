package catalog_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Issue #58 phase B: the lifecycle callable closure is derived from the three
// CA-SL 1.6.0 YAML Skills, not from "all Owner mutations". This test pins the
// recorded closure so the Runtime Bindings publication step cannot silently drift
// from what the Skills actually use.

const lifecycleClosurePath = "../../artifacts/issue58/lifecycle-callable-closure.json"

type lifecycleClosure struct {
	RequiredOwnerMutationCount int `json:"requiredOwnerMutationCount"`
	RequiredOwnerMutations     map[string]struct {
		CapabilityID         string   `json:"capabilityId"`
		CallableID           string   `json:"callableId"`
		Effect               string   `json:"effect"`
		ProviderTypedHandler bool     `json:"providerTypedHandler"`
		RequiredBy           []string `json:"requiredBy"`
	} `json:"requiredOwnerMutations"`
	RequiredProtocolCodecReads []string `json:"requiredProtocolCodecReads"`
	RequiredProviderReads      []string `json:"requiredProviderReads"`
	UnresolvedCapabilities     []string `json:"unresolvedCapabilities"`
}

func loadLifecycleClosure(t *testing.T) lifecycleClosure {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(lifecycleClosurePath))
	if err != nil {
		t.Fatalf("read lifecycle closure: %v", err)
	}
	var closure lifecycleClosure
	if err := json.Unmarshal(raw, &closure); err != nil {
		t.Fatalf("parse lifecycle closure: %v", err)
	}
	return closure
}

func TestLifecycleClosureIsFullyResolved(t *testing.T) {
	closure := loadLifecycleClosure(t)
	if len(closure.UnresolvedCapabilities) != 0 {
		t.Fatalf(
			"lifecycle closure has unresolved capabilities: %v",
			closure.UnresolvedCapabilities,
		)
	}
	if closure.RequiredOwnerMutationCount != len(closure.RequiredOwnerMutations) {
		t.Fatalf(
			"requiredOwnerMutationCount = %d but %d mutations recorded",
			closure.RequiredOwnerMutationCount, len(closure.RequiredOwnerMutations),
		)
	}
}

func TestEveryLifecycleMutationHasATypedHandler(t *testing.T) {
	closure := loadLifecycleClosure(t)
	var missing []string
	for callableID, record := range closure.RequiredOwnerMutations {
		if !record.ProviderTypedHandler {
			missing = append(missing, callableID)
		}
	}
	sort.Strings(missing)
	if len(missing) != 0 {
		t.Fatalf("lifecycle mutations without a typed handler: %v", missing)
	}
}

func TestEveryLifecycleMutationIsAMutation(t *testing.T) {
	closure := loadLifecycleClosure(t)
	for callableID, record := range closure.RequiredOwnerMutations {
		if record.Effect != "MUTATION" {
			t.Fatalf(
				"%s: lifecycle effect = %q, want MUTATION",
				callableID, record.Effect,
			)
		}
		if record.CallableID != callableID {
			t.Fatalf("%s: recorded callableId mismatch: %q", callableID, record.CallableID)
		}
		if record.CapabilityID == "" {
			t.Fatalf("%s: missing capabilityId", callableID)
		}
	}
}

// TestLifecycleClosureKeepsExactlyOneCallablePerCapability enforces the Owner
// 1.6.0 one-to-one rule inside the derived closure.
func TestLifecycleClosureKeepsExactlyOneCallablePerCapability(t *testing.T) {
	closure := loadLifecycleClosure(t)
	seen := make(map[string]string, len(closure.RequiredOwnerMutations))
	for callableID, record := range closure.RequiredOwnerMutations {
		if previous, ok := seen[record.CapabilityID]; ok {
			t.Fatalf(
				"capability %q maps to both %q and %q; Owner 1.6.0 requires exactly one",
				record.CapabilityID, previous, callableID,
			)
		}
		seen[record.CapabilityID] = callableID
	}
}

// TestProtocolCodecsStayOutOfTheBusinessClosure keeps NAS/N2 decoding on the
// family-level Free5GC Codec path.
func TestProtocolCodecsStayOutOfTheBusinessClosure(t *testing.T) {
	closure := loadLifecycleClosure(t)
	if len(closure.RequiredProtocolCodecReads) == 0 {
		t.Fatal("lifecycle closure records no protocol Codec READs")
	}
	for _, capability := range closure.RequiredProtocolCodecReads {
		for callableID, record := range closure.RequiredOwnerMutations {
			if record.CapabilityID == capability {
				t.Fatalf(
					"protocol Codec capability %q must not be a business mutation (%s)",
					capability, callableID,
				)
			}
		}
	}
}

// TestEveryLifecyclePhaseIsCovered asserts create/modify/release all appear.
func TestEveryLifecyclePhaseIsCovered(t *testing.T) {
	closure := loadLifecycleClosure(t)
	phases := map[string]bool{}
	for _, record := range closure.RequiredOwnerMutations {
		for _, phase := range record.RequiredBy {
			phases[phase] = true
		}
	}
	for _, phase := range []string{"create", "modify", "release"} {
		if !phases[phase] {
			t.Fatalf(
				"lifecycle phase %q has no required mutation in the closure; "+
					"the closure is incomplete",
				phase,
			)
		}
	}
}
