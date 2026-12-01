package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

func exactKeys(object map[string]any, allowed ...string) error {
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	for key := range object {
		if !allowedSet[key] {
			return fmt.Errorf("unexpected property %q", key)
		}
	}
	return nil
}

// CheckArtifactSlotsInstance validates one artifactSlots JSON value against the
// normative Catalog v3 Schema and then the cross-field invariants. The two
// results are separate because the frozen conformance fixture distinguishes a
// Schema violation from a Schema-valid instance that violates slot uniqueness
// or the Codec fixed mapping.
func CheckArtifactSlotsInstance(raw []byte, codec bool) (schemaErr, invariantErr error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("artifactSlots is not valid JSON: %w", err), fmt.Errorf("artifactSlots is not valid JSON")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("artifactSlots must contain exactly one JSON value"), fmt.Errorf("artifactSlots must contain exactly one JSON value")
	}
	object, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("artifactSlots must be an object"), fmt.Errorf("artifactSlots must be an object")
	}
	if err := exactKeys(object, "inputs", "outputs"); err != nil {
		return err, err
	}
	convert := func(direction string, allowMissing bool) ([]ArtifactSlot, error) {
		rawEntries, present := object[direction]
		if !present {
			if allowMissing {
				return nil, fmt.Errorf("%s must be an array", direction)
			}
			return nil, nil
		}
		entries, ok := rawEntries.([]any)
		if !ok {
			return nil, fmt.Errorf("%s must be an array", direction)
		}
		result := make([]ArtifactSlot, 0, len(entries))
		for position, rawEntry := range entries {
			where := fmt.Sprintf("%s[%d]", direction, position)
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s must be an object", where)
			}
			if err := exactKeys(entry, "slot", "pointer", "mediaType", "required"); err != nil {
				return nil, err
			}
			slot, ok := entry["slot"].(string)
			if !ok || !slotPattern.MatchString(slot) {
				return nil, fmt.Errorf("%s.slot is invalid", where)
			}
			pointer, ok := entry["pointer"].(string)
			if !ok || !validCatalogJSONPointer(pointer) || len(pointer) < 2 {
				return nil, fmt.Errorf("%s.pointer must be an RFC 6901 JSON Pointer", where)
			}
			mediaType, ok := entry["mediaType"].(string)
			if !ok || !mediaTypePattern.MatchString(mediaType) {
				return nil, fmt.Errorf("%s.mediaType is invalid", where)
			}
			required, ok := entry["required"].(bool)
			if !ok {
				return nil, fmt.Errorf("%s.required must be a boolean", where)
			}
			result = append(result, ArtifactSlot{Slot: slot, Pointer: pointer, MediaType: mediaType, Required: required})
		}
		return result, nil
	}
	inputs, err := convert("inputs", true)
	if err != nil {
		return err, err
	}
	outputs, err := convert("outputs", true)
	if err != nil {
		return err, err
	}

	seen := make(map[string]bool, len(inputs))
	for _, input := range inputs {
		if seen[input.Slot] {
			return nil, fmt.Errorf("inputs[].slot values must be unique")
		}
		seen[input.Slot] = true
	}
	seen = make(map[string]bool, len(outputs))
	for _, output := range outputs {
		if seen[output.Slot] {
			return nil, fmt.Errorf("outputs[].slot values must be unique")
		}
		seen[output.Slot] = true
	}
	slots := &ArtifactSlots{Inputs: inputs, Outputs: outputs}
	if codec && !codecSlotsExact(slots) {
		return nil, fmt.Errorf("codec artifactSlots must be the frozen n1Message mapping with empty outputs")
	}
	return nil, nil
}
