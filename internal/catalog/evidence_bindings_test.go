package catalog

import "testing"

// TestEvidenceBindingsDeclareTheOwnerReceiptScope pins the wire catalog
// declaration of the Owner evidence reads. The Owner durable receipt/reconcile
// endpoints require the exact occurrence identity *and* the receipt scope
// (ue_identity + integer psi 1..15); if the catalog declaration drops a field,
// the Provider protocol argument validation rejects the Host request before the
// dispatcher can forward it. The unit test keeps catalog and dispatcher in sync.
func TestEvidenceBindingsDeclareTheOwnerReceiptScope(t *testing.T) {
	bindings := map[string]Binding{}
	for _, binding := range masEvidenceBindings() {
		bindings[binding.BackendOperationID] = binding
	}
	for _, id := range []string{"openamsm.smf.mas.receipt.query", "openamsm.smf.mas.reconcile"} {
		binding, ok := bindings[id]
		if !ok {
			t.Fatalf("evidence binding %q is missing", id)
		}
		if binding.Effect != EffectRead {
			t.Fatalf("evidence binding %q effect = %q, want READ", id, binding.Effect)
		}
		arguments := map[string]Argument{}
		for _, argument := range binding.Arguments {
			arguments[argument.Name] = argument
		}
		for _, name := range []string{
			"originalInvocationId", "deploymentId", "ownerInstanceId", "ue_identity",
		} {
			argument, ok := arguments[name]
			if !ok || !argument.Required || argument.Type != "string" {
				t.Fatalf("evidence binding %q argument %q = %#v, want required string", id, name, argument)
			}
		}
		psi, ok := arguments["psi"]
		if !ok || !psi.Required || psi.Type != "integer" {
			t.Fatalf("evidence binding %q psi = %#v, want required integer", id, psi)
		}
		if psi.Minimum == nil || *psi.Minimum != 1 || psi.Maximum == nil || *psi.Maximum != 15 {
			t.Fatalf("evidence binding %q psi range = %#v, want 1..15", id, psi)
		}
	}
}
