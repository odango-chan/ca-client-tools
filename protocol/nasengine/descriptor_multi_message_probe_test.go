package nasengine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// This is an isolated capability probe, NOT a second normative 3GPP NAS message.
// It synthesizes a second 5GSM message in the existing pinned DescriptorSet,
// retaining only the four common header fields and the existing 5GSM Cause IE.
// The synthetic message type 0xFE has no 3GPP conformance claim. No production
// Go parser, schema package, or authoring generator is changed by this test.
func TestDescriptorDrivenTwoMessageProbe(t *testing.T) {
	base := testSchema(t)
	pinned, err := os.ReadFile(os.Getenv("CA_NAS_DESCRIPTOR_SET"))
	if err != nil {
		t.Fatal(err)
	}
	set := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(pinned, set); err != nil {
		t.Fatal(err)
	}

	var messageFile, commonFile *descriptorpb.FileDescriptorProto
	for _, file := range set.File {
		switch file.GetName() {
		case "nas_5gsm.proto":
			messageFile = file
		case "nas_5gsm_common.proto":
			commonFile = file
		}
	}
	if messageFile == nil || commonFile == nil {
		t.Fatal("missing descriptor file")
	}

	var source *descriptorpb.DescriptorProto
	for _, m := range messageFile.MessageType {
		if m.GetName() == "PduSessionModificationRequest" {
			source = m
			break
		}
	}
	if source == nil {
		t.Fatal("missing 0xC9 message")
	}

	// Clone only for the temporary test descriptor, then reduce its IE set.
	synthetic := proto.Clone(source).(*descriptorpb.DescriptorProto)
	synthetic.Name = proto.String("SyntheticCauseOnlyProbe")
	var cause *descriptorpb.FieldDescriptorProto
	synthetic.Field = nil
	for _, original := range source.Field {
		if original.GetNumber() > 4 && original.GetName() != "five_gsm_cause" {
			continue
		}
		f := proto.Clone(original).(*descriptorpb.FieldDescriptorProto)
		synthetic.Field = append(synthetic.Field, f)
		if f.GetName() == "five_gsm_cause" {
			cause = f
		}
	}
	if cause == nil || len(synthetic.Field) != 5 {
		t.Fatal("missing mandatory headers / cause")
	}
	if cause.OneofIndex != nil {
		idx := int(cause.GetOneofIndex())
		synthetic.OneofDecl = []*descriptorpb.OneofDescriptorProto{proto.Clone(source.OneofDecl[idx]).(*descriptorpb.OneofDescriptorProto)}
		cause.OneofIndex = proto.Int32(0)
	} else {
		synthetic.OneofDecl = nil
	}


	// Conditional occurrence rules are message-scoped: the original 0xC9
	// 5GSM Cause condition names its target message. This test fixture has a
	// different message, so it deliberately declares Cause as a plain optional
	// IE rather than inheriting an invalid 0xC9-only rule binding.
	causeOption, hasCauseOption, err := decodeOption(cause.GetOptions(), base.exts.field)
	if err != nil || !hasCauseOption {
		t.Fatalf("decode Cause NAS field option: %v, found=%v", err, hasCauseOption)
	}
	conditionID := causeOption.Descriptor().Fields().ByName("condition_rule_id")
	if conditionID == nil {
		t.Fatal("missing condition_rule_id field in NAS option")
	}
	causeOption.Clear(conditionID)
	causePayload, err := proto.Marshal(causeOption.Interface())
	if err != nil {
		t.Fatal(err)
	}
	newCauseUnknown, err := replaceProbeExtension(cause.Options.ProtoReflect().GetUnknown(), protowire.Number(base.exts.field.Number()), causePayload)
	if err != nil {
		t.Fatal(err)
	}
	cause.Options.ProtoReflect().SetUnknown(newCauseUnknown)

	// The message-level NAS option is decoded and updated dynamically.
	mm, ok, err := decodeOption(synthetic.GetOptions(), base.exts.message)
	if err != nil || !ok {
		t.Fatalf("decode NAS message option: %v, found=%v", err, ok)
	}
	updateOption := func(name string, value protoreflect.Value) {
		t.Helper()
		f := mm.Descriptor().Fields().ByName(protoreflect.Name(name))
		if f == nil {
			t.Fatalf("NAS option field %q missing", name)
		}
		mm.Set(f, value)
	}
	updateOption("name", protoreflect.ValueOfString("SYNTHETIC CAUSE-ONLY PROBE"))
	updateOption("message_type_code", protoreflect.ValueOfUint32(0xFE))
	updateOption("optional_ie_count", protoreflect.ValueOfUint32(1))
	encodedOption, err := proto.Marshal(mm.Interface())
	if err != nil {
		t.Fatal(err)
	}
	changed, err := replaceProbeExtension(synthetic.Options.ProtoReflect().GetUnknown(), protowire.Number(base.exts.message.Number()), encodedOption)
	if err != nil {
		t.Fatal(err)
	}
	synthetic.Options.ProtoReflect().SetUnknown(changed)
	messageFile.MessageType = append(messageFile.MessageType, synthetic)

	// The same selector enum must enumerate the new type; this is schema data,
	// not a switch statement in Decode or Encode.
	var selectorEnum *descriptorpb.EnumDescriptorProto
	for _, e := range commonFile.EnumType {
		if e.GetName() == "NasMessageType" {
			selectorEnum = e
			break
		}
	}
	if selectorEnum == nil {
		t.Fatal("missing NasMessageType enum")
	}
	selectorEnum.Value = append(selectorEnum.Value, &descriptorpb.EnumValueDescriptorProto{
		Name:   proto.String("NAS_MESSAGE_TYPE_SYNTHETIC_CAUSE_ONLY_PROBE"),
		Number: proto.Int32(0xFE),
	})

	derivedBytes, err := proto.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(derivedBytes)
	schema, err := Load(derivedBytes, LoadOptions{ExpectedSHA256: hex.EncodeToString(digest[:])})
	if err != nil {
		t.Fatalf("Load synthetic two-message DescriptorSet: %v", err)
	}
	if len(schema.Messages()) != 2 {
		t.Fatalf("indexed %d messages, want 2", len(schema.Messages()))
	}
	if _, ok := schema.MessageByFullName("ca.protocol.nas.v1.SyntheticCauseOnlyProbe"); !ok {
		t.Fatal("second message was not indexed")
	}

	// Each message uses the same untouched Go production implementation.
	cases := []struct {
		name string
		wire []byte
		ctx  map[string]bool
	}{
		{"original-0xC9", mustHex(t, openAMSMVector), map[string]bool{"ue_requests_qos_flow_descriptions": true}},
		{"synthetic-0xFE-cause", mustHex(t, "2e0601fe5924"), map[string]bool{"ue_indicates_5gsm_cause": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := schema.Decode(tc.wire, DecodeOptions{})
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			pb, err := proto.Marshal(result.Message)
			if err != nil {
				t.Fatal(err)
			}
			copy := cloneEmpty(result.Message)
			if err := proto.Unmarshal(pb, copy); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(copy, result.Message) {
				t.Fatal("ProtoBuf binary roundtrip mismatch")
			}
			nas, err := schema.Encode(copy, EncodeOptions{Context: tc.ctx})
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			if !bytes.Equal(nas, tc.wire) {
				t.Fatalf("NAS binary mismatch got %x want %x", nas, tc.wire)
			}
		})
	}

	decoded, err := schema.Decode(mustHex(t, "2e0601fe5924"), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	causeMessage := subMessageField(decoded.Message.ProtoReflect(), "five_gsm_cause")
	if got := messageField(causeMessage, "cause").Enum(); got != 0x24 {
		t.Fatalf("synthetic cause value = %x, want 24", got)
	}
	// Different message IE inventories are enforced via descriptor metadata.
	if _, err := schema.Decode(mustHex(t, "2e0601fe280103"), DecodeOptions{}); !IsCode(err, ErrUnknownIEI) {
		t.Fatalf("undeclared IE expected ErrUnknownIEI, got %v", err)
	}
	if _, err := schema.Decode(mustHex(t, "2e0601fe59"), DecodeOptions{}); !IsCode(err, ErrTruncated) {
		t.Fatalf("short cause expected ErrTruncated, got %v", err)
	}
	if _, err := schema.Decode(mustHex(t, "2e0601fd"), DecodeOptions{}); !IsCode(err, ErrUnknownMessageType) {
		t.Fatalf("unknown message expected ErrUnknownMessageType, got %v", err)
	}
}

func replaceProbeExtension(raw []byte, wanted protowire.Number, payload []byte) ([]byte, error) {
	var out []byte
	found := false
	for len(raw) > 0 {
		number, wireType, tagLen := protowire.ConsumeTag(raw)
		if tagLen < 0 {
			return nil, protowire.ParseError(tagLen)
		}
		valueLen := protowire.ConsumeFieldValue(number, wireType, raw[tagLen:])
		if valueLen < 0 {
			return nil, protowire.ParseError(valueLen)
		}
		if number == wanted {
			if found {
				return nil, fmt.Errorf("NAS message extension duplicate/missing")
			}
			out = protowire.AppendTag(out, number, protowire.BytesType)
			out = protowire.AppendBytes(out, payload)
			found = true
		} else {
			out = append(out, raw[:tagLen+valueLen]...)
		}
		raw = raw[tagLen+valueLen:]
	}
	if !found {
		return nil, fmt.Errorf("NAS message extension duplicate/missing")
	}
	return out, nil
}
