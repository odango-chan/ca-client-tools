package nasengine

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// EncodeOptions controls a NAS wire encode.
type EncodeOptions struct {
	// Context carries the caller-supplied decisions declared by
	// EXECUTABLE_WITH_CONTEXT rules. A present IE whose inclusion rule needs a
	// key the caller did not supply fails with ErrMissingContext.
	Context map[string]bool
}

// Encode serializes a typed ProtoBuf NAS message into real 3GPP NAS wire bytes
// using the same DescriptorSet metadata and rule interpreter as Decode.
// proto.Marshal is never used as the NAS encoder.
func (s *Schema) Encode(message proto.Message, opts EncodeOptions) ([]byte, error) {
	if message == nil {
		return nil, newError(ErrInvalidMessage, "nil ProtoBuf message")
	}
	m := message.ProtoReflect()
	md := m.Descriptor()
	mt, ok := s.messages[md.FullName()]
	if !ok {
		return nil, &Error{Code: ErrNotNASMessage, Offset: -1, MessageTy: string(md.FullName()),
			Message: "ProtoBuf message descriptor is not a NAS message declared by the loaded DescriptorSet"}
	}
	if err := checkDescriptorCompatibility(mt.Desc, md); err != nil {
		return nil, err
	}
	ctx := &evalContext{
		schema:      s,
		messageType: mt,
		direction:   messageDirection(mt.Meta.Direction),
		context:     opts.Context,
	}

	out := make([]byte, 0, 64)
	for _, f := range mt.Header {
		width, err := headerFieldWidth(f)
		if err != nil {
			return nil, err
		}
		v := headerValue(m, f)
		if f == mt.Selector {
			if uint32(v) != mt.Meta.MessageTypeCode {
				return nil, &Error{Code: ErrHeaderMismatch, Offset: len(out), Field: string(f.Desc.Name()),
					Message: fmt.Sprintf("message type value 0x%02X does not match descriptor metadata 0x%02X", v, mt.Meta.MessageTypeCode)}
			}
		} else if f.Desc.Kind() == protoreflect.EnumKind && f.Desc.Enum() != nil {
			if f.Desc.Enum().Values().ByNumber(protoreflect.EnumNumber(mt.Meta.ExtendedProtocolDiscriminator)) != nil &&
				uint32(v) != mt.Meta.ExtendedProtocolDiscriminator {
				return nil, &Error{Code: ErrHeaderMismatch, Offset: len(out), Field: string(f.Desc.Name()),
					Message: fmt.Sprintf("extended protocol discriminator 0x%02X does not match descriptor metadata 0x%02X", v, mt.Meta.ExtendedProtocolDiscriminator)}
			}
		}
		if err := validateScalarRange(f, v); err != nil {
			return nil, err
		}
		out = writeUint(out, v, width)
	}

	for _, f := range mt.Optional {
		if !fieldIsPresent(m, f.Desc) {
			// An absent IE needs no inclusion decision and therefore no
			// caller context.
			continue
		}
		if err := s.checkEncodeCondition(f, m, ctx); err != nil {
			return nil, err
		}
		if f.Desc.Kind() != protoreflect.MessageKind {
			return nil, &Error{Code: ErrUnsupportedFormat, Field: string(f.Desc.Name()), Offset: -1,
				Message: "a NAS information element occurrence must be a message-typed field"}
		}
		if err := s.checkIEExecutable(f.Desc.Message()); err != nil {
			return nil, annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
		}
		value, err := s.encodeMessageValue(f.Desc.Message(), m.Get(f.Desc).Message())
		if err != nil {
			return nil, annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
		}
		if err := validateValueOctets(f, len(value)); err != nil {
			return nil, err
		}
		out, err = appendIEFrame(out, f, value)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkDescriptorCompatibility rejects a ProtoBuf message whose shape does not
// match the DescriptorSet's message descriptor (for example a generated type from
// a different schema version).
func checkDescriptorCompatibility(want, got protoreflect.MessageDescriptor) error {
	if want.FullName() != got.FullName() {
		return &Error{Code: ErrNotNASMessage, Offset: -1, MessageTy: string(got.FullName()),
			Message: "message descriptor full name differs from the schema"}
	}
	if want.Fields().Len() != got.Fields().Len() {
		return &Error{Code: ErrNotNASMessage, Offset: -1, MessageTy: string(got.FullName()),
			Message: "message field count differs from the schema; the message was built from a different schema"}
	}
	for i := 0; i < want.Fields().Len(); i++ {
		wd := want.Fields().Get(i)
		gd := got.Fields().ByNumber(wd.Number())
		if gd == nil || gd.Kind() != wd.Kind() || gd.Cardinality() != wd.Cardinality() {
			return &Error{Code: ErrNotNASMessage, Offset: -1, MessageTy: string(got.FullName()),
				Message: fmt.Sprintf("field %d differs from the schema", wd.Number())}
		}
	}
	return nil
}

func (s *Schema) checkEncodeCondition(f *Field, m protoreflect.Message, ctx *evalContext) error {
	if f.Condition == nil || f.Condition.Condition == nil || len(f.Condition.Condition.Bindings) == 0 {
		return nil
	}
	scope := f.Condition.Condition.Bindings[0].Scope
	if !scopeIncludes(scope, false) {
		return nil
	}
	ok, err := s.evaluateCondition(f.Condition, f.Desc.Name(), m, ctx)
	if err != nil {
		return annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
	}
	if !ok {
		return &Error{Code: ErrConditionViolation, RuleID: f.Condition.ID, Field: string(f.Desc.Name()), Offset: -1,
			Message: "ProtoBuf message carries an information element whose conditional rule is false"}
	}
	return nil
}

// headerValue reads one mandatory header field as an integer.
func headerValue(m protoreflect.Message, f *Field) uint64 {
	v := m.Get(f.Desc)
	switch f.Desc.Kind() {
	case protoreflect.EnumKind:
		return uint64(v.Enum())
	case protoreflect.BoolKind:
		if v.Bool() {
			return 1
		}
		return 0
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return v.Uint()
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return uint64(v.Int())
	}
	return 0
}

func validateScalarRange(f *Field, v uint64) error {
	if f.Meta.ValueMin != nil && v < *f.Meta.ValueMin {
		return &Error{Code: ErrValueRange, Field: string(f.Desc.Name()), Offset: -1,
			Message: fmt.Sprintf("value %d is below the declared minimum %d", v, *f.Meta.ValueMin)}
	}
	if f.Meta.ValueMax != nil && v > *f.Meta.ValueMax {
		// Only enforce maxima that fit the carrier width; a header field's
		// value_max may describe an IE value domain.
		if f.Meta.ValueMaxOctets == nil {
			return &Error{Code: ErrValueRange, Field: string(f.Desc.Name()), Offset: -1,
				Message: fmt.Sprintf("value %d is above the declared maximum %d", v, *f.Meta.ValueMax)}
		}
	}
	return nil
}

// appendIEFrame writes the IEI/value framing of one occurrence.
func appendIEFrame(out []byte, f *Field, value []byte) ([]byte, error) {
	if f.Meta.IEI == nil {
		return nil, &Error{Code: ErrInvalidDescriptor, Field: string(f.Desc.Name()), Offset: -1,
			Message: "optional field has no IEI metadata"}
	}
	iei := byte(*f.Meta.IEI)
	width := 8
	if f.Meta.IEIWidthBits != nil {
		width = int(*f.Meta.IEIWidthBits)
	}
	switch f.Meta.Format {
	case ieFormatTV:
		if width == 4 {
			if len(value) != 1 {
				return nil, &Error{Code: ErrInvalidLength, Field: string(f.Desc.Name()), Offset: -1,
					Message: "type 1 IE value must be one half octet"}
			}
			out = append(out, iei<<4|(value[0]&0x0F))
			return out, nil
		}
		out = append(out, iei)
		out = append(out, value...)
		return out, nil
	case ieFormatTLV:
		if len(value) > 255 {
			return nil, &Error{Code: ErrInvalidLength, Field: string(f.Desc.Name()), Offset: -1,
				Message: "TLV value exceeds one-octet length"}
		}
		out = append(out, iei, byte(len(value)))
		out = append(out, value...)
		return out, nil
	case ieFormatTLVE:
		if len(value) > 65535 {
			return nil, &Error{Code: ErrInvalidLength, Field: string(f.Desc.Name()), Offset: -1,
				Message: "TLV-E value exceeds two-octet length"}
		}
		out = append(out, iei, byte(len(value)>>8), byte(len(value)))
		out = append(out, value...)
		return out, nil
	}
	return nil, &Error{Code: ErrUnsupportedFormat, Field: string(f.Desc.Name()), Offset: -1,
		Message: fmt.Sprintf("IE format %d is not implemented by this engine build", f.Meta.Format)}
}

// encodeMessageValue encodes one IE value part / message value part.
func (s *Schema) encodeMessageValue(md protoreflect.MessageDescriptor, msg protoreflect.Message) ([]byte, error) {
	if err := s.checkIEExecutable(md); err != nil {
		return nil, err
	}
	if wm, ok := s.wireMeta[md.FullName()]; ok && wm.LayoutRuleID != "" {
		rule, ok := s.rules[wm.LayoutRuleID]
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "layout rule %q is referenced but not registered", wm.LayoutRuleID)
		}
		return s.encodeLayout(rule, md, msg)
	}
	return s.encodeValueFields(md, msg)
}

func (s *Schema) encodeValueFields(md protoreflect.MessageDescriptor, msg protoreflect.Message) ([]byte, error) {
	plan, err := s.fieldPlan(md)
	if err != nil {
		return nil, err
	}
	e := &layoutEncoder{}
	for _, f := range plan {
		if f.Meta.DecoderOnly {
			continue
		}
		fd := f.Desc
		if fd.IsList() {
			list := msg.Get(fd).List()
			if list.Len() == 0 {
				continue
			}
			if f.ElementLayout == nil || f.ElementLayout.ElementLayout == nil {
				return nil, &Error{Code: ErrUnsupportedRule, Field: string(fd.Name()), MessageTy: string(md.FullName()), Offset: -1,
					Message: "repeated field without a declared element-layout rule is not supported"}
			}
			if f.Count != nil {
				derived, err := s.deriveCount(f.Count, msg)
				if err != nil {
					return nil, err
				}
				if derived != list.Len() {
					return nil, &Error{Code: ErrInvalidLength, Field: string(fd.Name()), RuleID: f.Count.ID, Offset: -1,
						MessageTy: string(md.FullName()), Message: fmt.Sprintf("count rule derives %d but the list carries %d elements", derived, list.Len())}
				}
				if err := validateCountBounds(f.Count, list.Len()); err != nil {
					return nil, err
				}
			}
			for i := 0; i < list.Len(); i++ {
				elem := list.Get(i).Message()
				bytes, err := s.encodeLayout(f.ElementLayout, fd.Message(), elem)
				if err != nil {
					return nil, err
				}
				e.appendBytes(bytes)
			}
			continue
		}
		if fd.Kind() == protoreflect.MessageKind {
			return nil, &Error{Code: ErrUnsupportedRule, Field: string(fd.Name()), MessageTy: string(md.FullName()), Offset: -1,
				Message: "non-repeated message-typed value field is not implemented outside an element layout"}
		}
		if f.Meta.BitOctet == nil || f.Meta.BitWidth == nil {
			if fd.Kind() == protoreflect.BytesKind {
				if err := s.checkRuleExecutable(f.Delegation); err != nil {
					return nil, annotate(err, func(err *Error) { err.Field = string(fd.Name()) })
				}
				e.appendBytes(msg.Get(fd).Bytes())
				continue
			}
			return nil, &Error{Code: ErrUnsupportedRule, Field: string(fd.Name()), MessageTy: string(md.FullName()), Offset: -1,
				Message: "value field has no bit coordinates and no supported generic fallback"}
		}
		if fd.Kind() == protoreflect.BytesKind {
			// A byte field with bit coordinates (for example the trailing spare
			// octets of 5GSM capability) is written octet-aligned at its start
			// coordinate; an empty value means the optional trailing octets are
			// absent.
			raw := msg.Get(fd).Bytes()
			if len(raw) == 0 {
				continue
			}
			if f.Meta.BitMSB != nil && *f.Meta.BitMSB != 8 {
				return nil, &Error{Code: ErrUnsupportedRule, Field: string(fd.Name()), MessageTy: string(md.FullName()), Offset: -1,
					Message: "byte field with a non-octet-aligned start coordinate is not implemented"}
			}
			if len(raw)*8 > int(*f.Meta.BitWidth) {
				return nil, &Error{Code: ErrInvalidMessage, Field: string(fd.Name()), MessageTy: string(md.FullName()), Offset: -1,
					Message: "byte field value exceeds its declared bit width"}
			}
			e.writeBytesAt(int(*f.Meta.BitOctet), raw)
			continue
		}
		if f.Meta.Presence != presenceMandatory && !fieldIsPresent(msg, fd) {
			// Implicit-presence value fields at their default value are not
			// written; the canonical value length is derived from the widest
			// populated field.
			continue
		}
		v, err := s.valueFieldEncodeValue(f, msg)
		if err != nil {
			return nil, err
		}
		if f.Meta.BitOctet != nil && f.Meta.BitWidth != nil {
			if err := validateScalarRange(f, v); err != nil {
				return nil, annotate(err, func(err *Error) { err.Field = string(fd.Name()) })
			}
			octet := int(*f.Meta.BitOctet)
			msb := 8
			if f.Meta.BitMSB != nil {
				msb = int(*f.Meta.BitMSB)
			}
			width := int(*f.Meta.BitWidth)
			e.writeBits(octet, msb, width, v)
			continue
		}
	}
	valueOctets, err := s.deriveValueOctets(md, e.maxOctet())
	if err != nil {
		return nil, err
	}
	value, err := e.finish(valueOctets, md)
	if err != nil {
		return nil, err
	}
	if err := s.writeFixedRegions(md, value); err != nil {
		return nil, err
	}
	return value, nil
}

// valueFieldEncodeValue reads a scalar field value for encoding, deriving count
// or length fields from their rules when declared.
func (s *Schema) valueFieldEncodeValue(f *Field, msg protoreflect.Message) (uint64, error) {
	if f.Count != nil {
		derived, err := s.deriveCount(f.Count, msg)
		if err != nil {
			return 0, err
		}
		if err := validateCountBounds(f.Count, derived); err != nil {
			return 0, err
		}
		return uint64(derived), nil
	}
	if f.LengthDeriv != nil {
		return 0, &Error{Code: ErrUnsupportedRule, Field: string(f.Desc.Name()), RuleID: f.LengthDeriv.ID, Offset: -1,
			Message: "derived length field outside an element layout is not implemented"}
	}
	return scalarEncodeValue(f.Desc, msg), nil
}

func scalarEncodeValue(fd protoreflect.FieldDescriptor, msg protoreflect.Message) uint64 {
	v := msg.Get(fd)
	switch fd.Kind() {
	case protoreflect.EnumKind:
		return uint64(v.Enum())
	case protoreflect.BoolKind:
		if v.Bool() {
			return 1
		}
		return 0
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return v.Uint()
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return uint64(v.Int())
	}
	return 0
}

// deriveValueOctets returns the encoded value-part width: the declared fixed
// width when the IE has one, otherwise the widest populated field, bounded below
// by the declared minimum.
func (s *Schema) deriveValueOctets(md protoreflect.MessageDescriptor, fieldOctets int) (int, error) {
	if im, ok := s.ieMeta[md.FullName()]; ok {
		if im.ValueMinOctets != nil && im.ValueMaxOctets != nil && *im.ValueMinOctets == *im.ValueMaxOctets {
			return int(*im.ValueMinOctets), nil
		}
	}
	n := fieldOctets
	if wm, ok := s.wireMeta[md.FullName()]; ok && wm.ValueOctets != nil {
		if int(*wm.ValueOctets) > n {
			n = int(*wm.ValueOctets)
		}
	}
	if im, ok := s.ieMeta[md.FullName()]; ok && im.ValueMinOctets != nil {
		if int(*im.ValueMinOctets) > n {
			n = int(*im.ValueMinOctets)
		}
	}
	if n == 0 {
		n = 1
	}
	return n, nil
}

// layoutEncoder grows an octet buffer while writing fields at absolute bit
// coordinates and sequential steps at a cursor.
type layoutEncoder struct {
	data   []byte
	cursor int
	maxEnd int
}

func (e *layoutEncoder) ensureOctets(n int) {
	if len(e.data) < n {
		grown := make([]byte, n)
		copy(grown, e.data)
		e.data = grown
	}
}

func (e *layoutEncoder) noteOctetEnd(n int) {
	if n > e.maxEnd {
		e.maxEnd = n
	}
	if n > e.cursor {
		e.cursor = n
	}
}

func (e *layoutEncoder) maxOctet() int {
	if e.cursor > e.maxEnd {
		return e.cursor
	}
	return e.maxEnd
}

func (e *layoutEncoder) writeBits(octet, msb, width int, v uint64) {
	e.ensureOctets((bitOffset(octet, msb) + width + 7) / 8)
	writeBits(e.data, octet, msb, width, v)
	e.noteOctetEnd((bitOffset(octet, msb) + width + 7) / 8)
}

func (e *layoutEncoder) writeBytesAt(octet int, raw []byte) {
	e.ensureOctets(octet - 1 + len(raw))
	copy(e.data[octet-1:], raw)
	e.noteOctetEnd(octet - 1 + len(raw))
}

func (e *layoutEncoder) appendBytes(b []byte) {
	e.ensureOctets(e.cursor + len(b))
	copy(e.data[e.cursor:], b)
	e.cursor += len(b)
	e.noteOctetEnd(e.cursor)
}

func (e *layoutEncoder) writeUintCursor(v uint64, n int) {
	e.ensureOctets(e.cursor + n)
	for i := 0; i < n; i++ {
		e.data[e.cursor+i] = byte(v >> uint((n-1-i)*8))
	}
	e.cursor += n
	e.noteOctetEnd(e.cursor)
}

// finish pads to valueOctets, enforces the declared width, writes fixed bit
// regions and returns the value part.
func (e *layoutEncoder) finish(valueOctets int, md protoreflect.MessageDescriptor) ([]byte, error) {
	if e.maxOctet() > valueOctets {
		return nil, &Error{Code: ErrInvalidMessage, Offset: -1, MessageTy: string(md.FullName()),
			Message: fmt.Sprintf("encoded value needs %d octets but the schema declares %d", e.maxOctet(), valueOctets)}
	}
	e.ensureOctets(valueOctets)
	out := e.data[:valueOctets]
	return out, nil
}

// encodeLayout interprets one element layout program and returns the element
// octets.
func (s *Schema) encodeLayout(rule *Rule, md protoreflect.MessageDescriptor, msg protoreflect.Message) ([]byte, error) {
	if rule == nil || rule.ElementLayout == nil {
		return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, Message: "element layout rule has no payload"}
	}
	if err := s.checkRuleExecutable(rule); err != nil {
		return nil, err
	}
	if rule.ElementLayout.ElementMessage != "" && rule.ElementLayout.ElementMessage != string(md.FullName()) {
		return nil, &Error{Code: ErrInvalidDescriptor, RuleID: rule.ID, Offset: -1,
			Message: "element layout declares a different element message"}
	}
	e := &layoutEncoder{}
	steps := rule.ElementLayout.Steps
	for i := 0; i < len(steps); i++ {
		step := steps[i]
		switch step.Kind {
		case layoutStepEnd:
			out, err := e.finish(e.maxOctet()+0, md)
			if err != nil {
				return nil, err
			}
			if err := s.writeFixedRegions(md, out); err != nil {
				return nil, err
			}
			return out, nil

		case layoutStepField:
			f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field))
			if !ok {
				return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
					Message: "layout step references an unknown field " + step.Field}
			}
			if f.Desc.IsList() || f.Desc.Kind() == protoreflect.MessageKind {
				return nil, &Error{Code: ErrUnsupportedRule, Field: step.Field, Offset: -1, MessageTy: string(md.FullName()),
					Message: "layout field step must reference a scalar field"}
			}
			if f.Meta.BitOctet == nil || f.Meta.BitWidth == nil {
				return nil, &Error{Code: ErrUnsupportedRule, Field: step.Field, Offset: -1, MessageTy: string(md.FullName()),
					Message: "layout field step without bit coordinates is not implemented"}
			}
			v, err := s.valueFieldEncodeValue(f, msg)
			if err != nil {
				return nil, err
			}
			if err := validateScalarRange(f, v); err != nil {
				return nil, annotate(err, func(err *Error) { err.Field = step.Field })
			}
			octet := int(*f.Meta.BitOctet)
			msb := 8
			if f.Meta.BitMSB != nil {
				msb = int(*f.Meta.BitMSB)
			}
			e.writeBits(octet, msb, int(*f.Meta.BitWidth), v)

		case layoutStepLengthField:
			// A length field is encoded together with the value unit it
			// measures. The supported form is "length field followed by one
			// one-of-variant"; other forms fail closed.
			if i+1 >= len(steps) || steps[i+1].Kind != layoutStepOneofVariant {
				return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
					Message: "length field not followed by a one-of-variant is not implemented"}
			}
			memberBytes, err := s.encodeOneofVariant(steps[i+1], md, msg)
			if err != nil {
				return nil, err
			}
			if step.LengthDerivationRuleID != "" {
				r, ok := s.rules[step.LengthDerivationRuleID]
				if !ok {
					return nil, newError(ErrInvalidDescriptor, "length derivation rule %q is referenced but not registered", step.LengthDerivationRuleID)
				}
				if err := s.checkRuleExecutable(r); err != nil {
					return nil, err
				}
				if err := s.validateDerivedLength(r, msg, len(memberBytes)); err != nil {
					return nil, err
				}
			}
			width := int(step.LengthWidth)
			if width == 0 {
				if f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field)); ok && f.Meta.BitWidth != nil {
					width = int(*f.Meta.BitWidth) / 8
				}
			}
			if width != 1 && width != 2 {
				return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "length field width other than one or two octets is not implemented"}
			}
			if len(memberBytes) > (1<<(8*width))-1 {
				return nil, &Error{Code: ErrInvalidLength, Offset: -1, MessageTy: string(md.FullName()),
					Message: "derived length does not fit the length field width"}
			}
			e.writeUintCursor(uint64(len(memberBytes)), width)
			e.appendBytes(memberBytes)
			i++ // consumed the one-of-variant step

		case layoutStepOneofVariant:
			return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
				Message: "one-of-variant without a preceding length field is not implemented"}

		case layoutStepRepeatedElement:
			if err := s.encodeRepeatedElement(step, md, msg, e); err != nil {
				return nil, err
			}

		case layoutStepConditionalBlock:
			rule, err := s.resolveRule(step.ConditionRuleID, ruleKindConditional)
			if err != nil {
				return nil, err
			}
			if err := s.checkRuleExecutable(rule); err != nil {
				return nil, err
			}
			ok, err := s.evaluateRuleForBlock(rule, msg, &evalContext{})
			if err != nil {
				return nil, err
			}
			if ok {
				return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
					Message: "conditional block encoding is not implemented by this engine build"}
			}

		case layoutStepFixedOctets:
			e.appendBytes(make([]byte, step.Octets))

		case layoutStepDiscriminator:
			return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
				Message: "discriminator-octet layout step is not implemented"}

		case layoutStepDelegatedPayload:
			return nil, &Error{Code: ErrDelegationRequired, RuleID: step.DelegationRuleID, Offset: -1, MessageTy: string(md.FullName()),
				Message: "delegated payload layout step is not implemented by this engine build"}

		default:
			return nil, &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
				Message: fmt.Sprintf("layout step kind %d is not implemented", step.Kind)}
		}
	}
	return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
		Message: "element layout has no end step"}
}

// encodeOneofVariant encodes the selected member of a oneof variant step. The
// returned bytes are the member value; the caller writes the length framing.
func (s *Schema) encodeOneofVariant(step LayoutStep, md protoreflect.MessageDescriptor, msg protoreflect.Message) ([]byte, error) {
	oneof := md.Oneofs().ByName(protoreflect.Name(step.Field))
	if oneof == nil {
		return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
			Message: "one-of-variant step references an unknown oneof " + step.Field}
	}
	selectedField := msg.WhichOneof(oneof)
	if selectedField == nil {
		return nil, &Error{Code: ErrMissingMandatory, Offset: -1, MessageTy: string(md.FullName()),
			Message: "oneof value has no selected member"}
	}
	selectedName := selectedField.Name()
	f, ok := s.fieldByNameOf(md, selectedName)
	if !ok {
		return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
			Message: "selected oneof member has no field metadata"}
	}
	if f.Desc.Kind() != protoreflect.MessageKind {
		return nil, &Error{Code: ErrUnsupportedFormat, Offset: -1, MessageTy: string(md.FullName()),
			Message: "oneof variant member is not a message"}
	}
	// Validate the discriminator pairing.
	if f.Meta.Discriminator != nil {
		srcFD := md.Fields().ByName(protoreflect.Name(f.Meta.DiscriminatorSourceField))
		if srcFD == nil {
			return nil, &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
				Message: "oneof discriminator source field does not exist"}
		}
		if !fieldIsPresent(msg, srcFD) || fieldNumeric(msg, srcFD) != int64(*f.Meta.Discriminator) {
			return nil, &Error{Code: ErrOneofSelection, Offset: -1, MessageTy: string(md.FullName()),
				Message: fmt.Sprintf("selected oneof member %s does not match its discriminator", selectedName)}
		}
	} else {
		// Forward-compatibility fallback: no typed member may match.
		if err := s.checkFallbackUnambiguous(oneof, md, msg); err != nil {
			return nil, err
		}
		if err := s.checkRuleExecutable(f.Delegation); err != nil {
			return nil, annotate(err, func(err *Error) { err.Field = string(selectedName) })
		}
	}
	if f.Condition != nil {
		scope := int32(conditionScopeBoth)
		if f.Condition.Condition != nil && len(f.Condition.Condition.Bindings) > 0 {
			scope = f.Condition.Condition.Bindings[0].Scope
		}
		if scopeIncludes(scope, false) {
			ok, err := s.evaluateCondition(f.Condition, f.Desc.Name(), msg, &evalContext{})
			if err != nil {
				return nil, annotate(err, func(err *Error) { err.Field = string(selectedName) })
			}
			if !ok {
				return nil, &Error{Code: ErrConditionViolation, RuleID: f.Condition.ID, Offset: -1, MessageTy: string(md.FullName()),
					Message: "oneof member is forbidden by its conditional rule"}
			}
		}
	}
	member := msg.Get(f.Desc).Message()
	return s.encodeMessageValue(f.Desc.Message(), member)
}

func (s *Schema) checkFallbackUnambiguous(oneof protoreflect.OneofDescriptor, md protoreflect.MessageDescriptor, msg protoreflect.Message) error {
	var sourceField *protoreflect.FieldDescriptor
	for i := 0; i < oneof.Fields().Len(); i++ {
		mfd := oneof.Fields().Get(i)
		f, ok := s.fieldByNameOf(md, mfd.Name())
		if !ok || f.Meta.Discriminator == nil {
			continue
		}
		src := md.Fields().ByName(protoreflect.Name(f.Meta.DiscriminatorSourceField))
		if src != nil {
			sourceField = &src
		}
		break
	}
	if sourceField == nil {
		return nil
	}
	disc := fieldNumeric(msg, *sourceField)
	for i := 0; i < oneof.Fields().Len(); i++ {
		mfd := oneof.Fields().Get(i)
		f, ok := s.fieldByNameOf(md, mfd.Name())
		if !ok || f.Meta.Discriminator == nil {
			continue
		}
		if int64(*f.Meta.Discriminator) == disc {
			return &Error{Code: ErrOneofSelection, Offset: -1, MessageTy: string(md.FullName()),
				Message: "fallback oneof member selected while a typed member matches the discriminator"}
		}
	}
	return nil
}

func (s *Schema) encodeRepeatedElement(step LayoutStep, md protoreflect.MessageDescriptor, msg protoreflect.Message, e *layoutEncoder) error {
	f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field))
	if !ok || !f.Desc.IsList() {
		return &Error{Code: ErrInvalidDescriptor, Offset: -1, MessageTy: string(md.FullName()),
			Message: "repeated-element step references an unknown or non-repeated field " + step.Field}
	}
	list := msg.Get(f.Desc).List()
	countRuleID := step.CountRuleID
	if countRuleID == "" && f.Count != nil {
		countRuleID = f.Count.ID
	}
	if countRuleID != "" {
		r, ok := s.rules[countRuleID]
		if !ok {
			return newError(ErrInvalidDescriptor, "count rule %q is referenced but not registered", countRuleID)
		}
		if err := s.checkRuleExecutable(r); err != nil {
			return err
		}
		derived, err := s.deriveCount(r, msg)
		if err != nil {
			return err
		}
		if derived != list.Len() {
			return &Error{Code: ErrInvalidLength, Offset: -1, MessageTy: string(md.FullName()), RuleID: r.ID,
				Message: fmt.Sprintf("count rule derives %d but the list carries %d elements", derived, list.Len())}
		}
		if err := validateCountBounds(r, list.Len()); err != nil {
			return err
		}
	}
	if list.Len() == 0 {
		return nil
	}
	layoutRule, ok := s.rules[step.ElementLayoutRuleID]
	if !ok {
		return newError(ErrInvalidDescriptor, "element layout rule %q is referenced but not registered", step.ElementLayoutRuleID)
	}
	if step.Termination != layoutTerminationElementCount && step.Termination != layoutTerminationContainerEnd {
		return &Error{Code: ErrUnsupportedRule, Offset: -1, MessageTy: string(md.FullName()),
			Message: fmt.Sprintf("repeated-element termination %d is not implemented", step.Termination)}
	}
	for i := 0; i < list.Len(); i++ {
		bytes, err := s.encodeLayout(layoutRule, f.Desc.Message(), list.Get(i).Message())
		if err != nil {
			return err
		}
		e.appendBytes(bytes)
	}
	return nil
}

// writeFixedRegions writes the declared fixed/spare bit values into the produced
// value part.
func (s *Schema) writeFixedRegions(md protoreflect.MessageDescriptor, value []byte) error {
	wm, ok := s.wireMeta[md.FullName()]
	if !ok {
		return nil
	}
	total := bitCapacity(len(value))
	for _, region := range wm.FixedBitRegions {
		start := bitOffset(int(region.BitOctet), int(region.BitMSB))
		if start >= total {
			// Optional extension octets that this value does not carry.
			continue
		}
		if start+int(region.BitWidth) > total {
			return &Error{Code: ErrInvalidMessage, Offset: start / 8, MessageTy: string(md.FullName()),
				Message: "fixed bit region extends beyond the produced value octets"}
		}
		if region.Value > (1<<uint(region.BitWidth))-1 {
			return &Error{Code: ErrInvalidDescriptor, MessageTy: string(md.FullName()),
				Message: "fixed bit region value does not fit its width"}
		}
		writeBits(value, int(region.BitOctet), int(region.BitMSB), int(region.BitWidth), region.Value)
	}
	return nil
}
