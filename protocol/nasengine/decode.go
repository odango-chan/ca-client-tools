package nasengine

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// DecodeOptions controls a NAS wire decode.
type DecodeOptions struct {
	// Context carries the caller-supplied decisions declared by
	// EXECUTABLE_WITH_CONTEXT rules. A rule that needs a key the caller did not
	// supply fails with ErrMissingContext; the engine never defaults it.
	Context map[string]bool
}

// Decoded is the result of a successful NAS wire decode. Message is a dynamic
// ProtoBuf message built from the DescriptorSet's message descriptor: no
// generated Go NAS struct is involved.
type Decoded struct {
	Schema               *Schema
	MessageType          *MessageType
	Message              proto.Message
	Wire                 []byte
	DescriptorSHA256     string
	SchemaVersion        string
	RulesRegistryVersion uint32
}

// Decode decodes one plain, unprotected 5GS NAS message. The message descriptor
// is resolved from the wire EPD and message type through the descriptor index;
// there is no message-type switch in the engine.
func (s *Schema) Decode(nas []byte, opts DecodeOptions) (*Decoded, error) {
	if len(nas) == 0 {
		return nil, &Error{Code: ErrTruncated, Offset: 0, Message: "empty NAS input"}
	}
	epd := uint32(nas[0])
	group, ok := s.epdGroups[epd]
	if !ok {
		return nil, &Error{Code: ErrUnknownEPD, Offset: 0,
			Message: fmt.Sprintf("extended protocol discriminator 0x%02X is not declared by the descriptor set", epd)}
	}
	if len(nas) <= group.selectorOffset {
		return nil, &Error{Code: ErrTruncated, Offset: len(nas), Message: "NAS header ended before the message type selector"}
	}
	mtCode := uint32(nas[group.selectorOffset])
	mt, ok := group.messages[mtCode]
	if !ok {
		return nil, &Error{Code: ErrUnknownMessageType, Offset: group.selectorOffset,
			Message: fmt.Sprintf("EPD 0x%02X message type 0x%02X is not declared by the descriptor set", epd, mtCode)}
	}

	ctx := &evalContext{
		schema:      s,
		messageType: mt,
		direction:   messageDirection(mt.Meta.Direction),
		context:     opts.Context,
	}
	r := newWireReader(nas)
	msg := dynamicpb.NewMessage(mt.Desc)

	// Mandatory header (V format): fixed-width fields in encoding order.
	for _, f := range mt.Header {
		width, err := headerFieldWidth(f)
		if err != nil {
			return nil, err
		}
		offset := r.posOr0()
		v, err := r.readUint(width)
		if err != nil {
			return nil, err
		}
		if err := s.setScalar(msg, f.Desc, v); err != nil {
			return nil, err
		}
		if f == mt.Selector && uint32(v) != mt.Meta.MessageTypeCode {
			return nil, &Error{Code: ErrHeaderMismatch, Offset: offset, Field: string(f.Desc.Name()),
				Message: fmt.Sprintf("header message type 0x%02X does not match descriptor metadata 0x%02X", v, mt.Meta.MessageTypeCode)}
		}
	}

	seen := map[protoreflect.Name]bool{}
	for r.remaining() > 0 {
		offset := r.posOr0()
		b := nas[offset]
		f, alt := mt.findIE(b)
		if f == nil {
			return nil, &Error{Code: ErrUnknownIEI, Offset: offset,
				Message: fmt.Sprintf("IEI 0x%02X is not declared for %s", b, mt.Meta.Name)}
		}
		if alt != nil {
			return nil, &Error{Code: ErrUnsupportedRule, Offset: offset, RuleID: alt.ConditionRuleID, RuleKind: "alternate-iei",
				Message: "alternate IEI framing is declared but the alternate-iei rule is not implemented by this engine build"}
		}
		if seen[f.Desc.Name()] {
			return nil, &Error{Code: ErrDuplicateIE, Offset: offset, Field: string(f.Desc.Name()),
				Message: "information element occurs more than once and the schema declares it non-repeatable"}
		}
		seen[f.Desc.Name()] = true

		if err := s.checkDecodeCondition(f, msg, ctx); err != nil {
			return nil, err
		}
		if f.Desc.Kind() != protoreflect.MessageKind {
			return nil, &Error{Code: ErrUnsupportedFormat, Offset: offset, Field: string(f.Desc.Name()),
				Message: "a NAS information element occurrence must be a message-typed field"}
		}
		if err := s.checkIEExecutable(f.Desc.Message()); err != nil {
			return nil, annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
		}
		value, err := s.readIEFraming(f, r, offset)
		if err != nil {
			return nil, err
		}
		if err := validateValueOctets(f, len(value)); err != nil {
			return nil, err
		}
		ieMsg := msg.Mutable(f.Desc).Message()
		if err := s.decodeMessageValue(f.Desc.Message(), ieMsg, value, ctx); err != nil {
			return nil, annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
		}
	}

	return &Decoded{
		Schema:               s,
		MessageType:          mt,
		Message:              msg,
		Wire:                 append([]byte(nil), nas...),
		DescriptorSHA256:     s.sha256,
		SchemaVersion:        s.schemaVersion,
		RulesRegistryVersion: s.registryVersion,
	}, nil
}

// findIE resolves a leading IEI octet to a declared optional field. An 8-bit IEI
// match takes precedence over a 4-bit (type 1) match.
func (mt *MessageType) findIE(b byte) (*Field, *AlternateIEI) {
	for _, f := range mt.Optional {
		width := 8
		if f.Meta.IEIWidthBits != nil {
			width = int(*f.Meta.IEIWidthBits)
		}
		if width == 8 && f.Meta.IEI != nil && byte(*f.Meta.IEI) == b {
			return f, nil
		}
	}
	for _, f := range mt.Optional {
		width := 8
		if f.Meta.IEIWidthBits != nil {
			width = int(*f.Meta.IEIWidthBits)
		}
		if width != 4 || f.Meta.IEI == nil {
			continue
		}
		if byte(*f.Meta.IEI) == b>>4 && f.Meta.Format == ieFormatTV && f.Meta.Category == 1 {
			return f, nil
		}
	}
	for _, f := range mt.Optional {
		for i := range f.Meta.AlternateIEIs {
			alt := f.Meta.AlternateIEIs[i]
			width := int(alt.IEIWidthBits)
			if width == 0 {
				width = 8
			}
			match := (width == 8 && byte(alt.IEI) == b) || (width == 4 && byte(alt.IEI) == b>>4)
			if match {
				return f, &f.Meta.AlternateIEIs[i]
			}
		}
	}
	return nil, nil
}

func (s *Schema) checkDecodeCondition(f *Field, msg protoreflect.Message, ctx *evalContext) error {
	if f.Condition == nil {
		return nil
	}
	if f.Condition.Condition == nil || len(f.Condition.Condition.Bindings) == 0 {
		return nil
	}
	scope := f.Condition.Condition.Bindings[0].Scope
	if !scopeIncludes(scope, true) {
		return nil
	}
	ok, err := s.evaluateCondition(f.Condition, f.Desc.Name(), msg, ctx)
	if err != nil {
		return annotate(err, func(e *Error) { e.Field = string(f.Desc.Name()) })
	}
	if !ok {
		return &Error{Code: ErrConditionViolation, RuleID: f.Condition.ID, Field: string(f.Desc.Name()),
			Offset: -1, Message: "decoded information element contradicts its conditional-presence rule"}
	}
	return nil
}

// readIEFraming consumes the IEI/LI framing of one occurrence and returns the
// value part octets.
func (s *Schema) readIEFraming(f *Field, r *wireReader, offset int) ([]byte, error) {
	switch f.Meta.Format {
	case ieFormatTV:
		width := 8
		if f.Meta.IEIWidthBits != nil {
			width = int(*f.Meta.IEIWidthBits)
		}
		if width == 4 {
			// Type 1 IE: the IEI occupies the high half octet and the value the
			// low half octet.
			b, err := r.readOctet()
			if err != nil {
				return nil, err
			}
			return []byte{b & 0x0F}, nil
		}
		if _, err := r.readOctet(); err != nil {
			return nil, err
		}
		n, err := fixedTVOctets(f)
		if err != nil {
			return nil, err
		}
		return r.readBytes(n)
	case ieFormatTLV:
		if _, err := r.readOctet(); err != nil {
			return nil, err
		}
		l, err := r.readOctet()
		if err != nil {
			return nil, err
		}
		return r.readBytes(int(l))
	case ieFormatTLVE:
		if _, err := r.readOctet(); err != nil {
			return nil, err
		}
		l, err := r.readUint(2)
		if err != nil {
			return nil, err
		}
		return r.readBytes(int(l))
	default:
		return nil, &Error{Code: ErrUnsupportedFormat, Offset: offset, Field: string(f.Desc.Name()),
			Message: fmt.Sprintf("IE format %d is not implemented by this engine build", f.Meta.Format)}
	}
}

func fixedTVOctets(f *Field) (int, error) {
	if f.Meta.ValueMinOctets == nil {
		return 0, &Error{Code: ErrInvalidDescriptor, Field: string(f.Desc.Name()), Offset: -1,
			Message: "TV information element declares no value octet count"}
	}
	n := int(*f.Meta.ValueMinOctets)
	if f.Meta.ValueMaxOctets != nil && int(*f.Meta.ValueMaxOctets) != n {
		return 0, &Error{Code: ErrUnsupportedFormat, Field: string(f.Desc.Name()), Offset: -1,
			Message: "TV information element with variable value length is not implemented"}
	}
	return n, nil
}

func validateValueOctets(f *Field, n int) error {
	if f.Meta.ValueMinOctets != nil && n < int(*f.Meta.ValueMinOctets) {
		return &Error{Code: ErrInvalidLength, Field: string(f.Desc.Name()), Offset: -1,
			Message: fmt.Sprintf("value part is %d octets, minimum is %d", n, *f.Meta.ValueMinOctets)}
	}
	if f.Meta.ValueMaxOctets != nil && n > int(*f.Meta.ValueMaxOctets) {
		return &Error{Code: ErrInvalidLength, Field: string(f.Desc.Name()), Offset: -1,
			Message: fmt.Sprintf("value part is %d octets, maximum is %d", n, *f.Meta.ValueMaxOctets)}
	}
	return nil
}

// decodeMessageValue decodes one IE value part / message value part.
func (s *Schema) decodeMessageValue(md protoreflect.MessageDescriptor, msg protoreflect.Message, data []byte, ctx *evalContext) error {
	if err := s.checkIEExecutable(md); err != nil {
		return err
	}
	if wm, ok := s.wireMeta[md.FullName()]; ok && wm.LayoutRuleID != "" {
		rule, ok := s.rules[wm.LayoutRuleID]
		if !ok {
			return newError(ErrInvalidDescriptor, "layout rule %q is referenced but not registered", wm.LayoutRuleID)
		}
		consumed, err := s.decodeLayout(rule, md, msg, data, ctx)
		if err != nil {
			return err
		}
		if consumed != len(data) {
			return &Error{Code: ErrTrailingOctets, Offset: consumed, MessageTy: string(md.FullName()),
				Message: fmt.Sprintf("%d value octets remain after the value layout ended", len(data)-consumed)}
		}
		return nil
	}
	return s.decodeValueFields(md, msg, data, ctx)
}

// valueDecoder tracks the octet position and the furthest consumed bit of a value
// part decode.
type valueDecoder struct {
	data   []byte
	cursor int
	endBit int
}

func (d *valueDecoder) noteBitEnd(end int) {
	if end > d.endBit {
		d.endBit = end
	}
}

// decodeValueFields decodes a value part whose structure is driven by the field
// plan (bit coordinates, repeated list + element layout, delegated bytes).
func (s *Schema) decodeValueFields(md protoreflect.MessageDescriptor, msg protoreflect.Message, data []byte, ctx *evalContext) error {
	plan, err := s.fieldPlan(md)
	if err != nil {
		return err
	}
	dec := &valueDecoder{data: data}
	totalBits := bitCapacity(len(data))
	for _, f := range plan {
		if f.Meta.DecoderOnly {
			continue
		}
		fd := f.Desc
		if fd.IsList() {
			if f.ElementLayout == nil || f.ElementLayout.ElementLayout == nil {
				return &Error{Code: ErrUnsupportedRule, Offset: dec.cursor, MessageTy: string(md.FullName()), Field: string(fd.Name()),
					Message: "repeated field without a declared element-layout rule is not supported"}
			}
			count := -1
			if f.Meta.CountSourceField != "" {
				cfd := md.Fields().ByName(protoreflect.Name(f.Meta.CountSourceField))
				if cfd == nil {
					return newError(ErrInvalidDescriptor, "count source field %q does not exist in %s", f.Meta.CountSourceField, md.FullName())
				}
				if !fieldIsPresent(msg, cfd) {
					return &Error{Code: ErrMissingMandatory, Offset: dec.cursor, MessageTy: string(md.FullName()),
						Field: string(cfd.Name()), Message: "repeated list count field is missing"}
				}
				count = int(fieldNumeric(msg, cfd))
				if err := validateCountBounds(f.Count, count); err != nil {
					return annotate(err, func(e *Error) { e.Field = string(cfd.Name()) })
				}
			}
			list := msg.Mutable(fd).List()
			for {
				if count >= 0 && list.Len() >= count {
					break
				}
				if dec.cursor >= len(data) {
					if count >= 0 && list.Len() < count {
						return &Error{Code: ErrTruncated, Offset: dec.cursor, MessageTy: string(md.FullName()),
							Field: string(fd.Name()), Message: "list ended before the declared element count"}
					}
					break
				}
				elem := dynamicpb.NewMessage(fd.Message())
				consumed, err := s.decodeLayout(f.ElementLayout, fd.Message(), elem, data[dec.cursor:], ctx)
				if err != nil {
					return err
				}
				if consumed <= 0 {
					return &Error{Code: ErrInvalidLength, Offset: dec.cursor, MessageTy: string(md.FullName()),
						Field: string(fd.Name()), Message: "element layout consumed no octets"}
				}
				list.Append(protoreflect.ValueOfMessage(elem))
				dec.cursor += consumed
			}
			if count >= 0 {
				if list.Len() != count {
					return &Error{Code: ErrInvalidLength, Offset: dec.cursor, MessageTy: string(md.FullName()),
						Field: string(fd.Name()), Message: "decoded element count differs from the encoded count field"}
				}
				if f.Count != nil {
					derived, err := s.deriveCount(f.Count, msg)
					if err != nil {
						return err
					}
					if derived != count {
						return &Error{Code: ErrInvalidLength, Offset: dec.cursor, MessageTy: string(md.FullName()), RuleID: f.Count.ID,
							Field: string(fd.Name()), Message: fmt.Sprintf("count rule derives %d but the count field encodes %d", derived, count)}
					}
				}
			}
			dec.noteBitEnd(dec.cursor * 8)
			continue
		}
		if fd.Kind() == protoreflect.MessageKind {
			return &Error{Code: ErrUnsupportedRule, Offset: dec.cursor, MessageTy: string(md.FullName()), Field: string(fd.Name()),
				Message: "non-repeated message-typed value field is not implemented outside an element layout"}
		}
		if f.Meta.BitOctet == nil || f.Meta.BitWidth == nil {
			if fd.Kind() == protoreflect.BytesKind {
				// Delegated enclosing-remaining bytes: the value part remainder
				// is preserved as typed octets.
				if err := s.checkRuleExecutable(f.Delegation); err != nil {
					return annotate(err, func(e *Error) { e.Field = string(fd.Name()) })
				}
				msg.Set(fd, protoreflect.ValueOfBytes(append([]byte(nil), data[dec.cursor:]...)))
				dec.cursor = len(data)
				dec.noteBitEnd(totalBits)
				continue
			}
			return &Error{Code: ErrUnsupportedRule, Offset: dec.cursor, MessageTy: string(md.FullName()), Field: string(fd.Name()),
				Message: "value field has no bit coordinates and no supported generic fallback"}
		}
		octet := int(*f.Meta.BitOctet)
		msb := 8
		if f.Meta.BitMSB != nil {
			msb = int(*f.Meta.BitMSB)
		}
		width := int(*f.Meta.BitWidth)
		startBit := bitOffset(octet, msb)
		if startBit >= totalBits {
			if f.Meta.Presence == presenceMandatory {
				return &Error{Code: ErrMissingMandatory, Offset: dec.cursor, MessageTy: string(md.FullName()), Field: string(fd.Name()),
					Message: "mandatory value field starts beyond the available value octets"}
			}
			continue
		}
		if fd.Kind() == protoreflect.BytesKind {
			available := totalBits - startBit
			n := width
			if n > available {
				n = available
			}
			if n%8 != 0 {
				return &Error{Code: ErrInvalidLength, Offset: startBit / 8, MessageTy: string(md.FullName()), Field: string(fd.Name()),
					Message: "byte field is not octet-aligned within the available value octets"}
			}
			raw := make([]byte, n/8)
			for i := range raw {
				v, err := readBits(data, octet+i, 8, 8)
				if err != nil {
					return err
				}
				raw[i] = byte(v)
			}
			msg.Set(fd, protoreflect.ValueOfBytes(raw))
			dec.noteBitEnd(startBit + n)
			continue
		}
		v, err := readBits(data, octet, msb, width)
		if err != nil {
			return annotate(err, func(e *Error) { e.Field = string(fd.Name()) })
		}
		if err := s.setScalar(msg, fd, v); err != nil {
			return err
		}
		if err := validateValueRange(f, v); err != nil {
			return annotate(err, func(e *Error) { e.Field = string(fd.Name()) })
		}
		dec.noteBitEnd(startBit + width)
		if tag := (startBit + width + 7) / 8; tag > dec.cursor {
			dec.cursor = tag
		}
	}

	if err := s.validateFixedRegions(md, data, &dec.endBit); err != nil {
		return err
	}
	if dec.endBit < totalBits {
		return &Error{Code: ErrTrailingOctets, Offset: dec.endBit / 8, MessageTy: string(md.FullName()),
			Message: fmt.Sprintf("%d trailing bits are not declared by the value structure", totalBits-dec.endBit)}
	}
	return nil
}

func validateValueRange(f *Field, v uint64) error {
	if f.Meta.ValueMin != nil && v < *f.Meta.ValueMin {
		return &Error{Code: ErrValueRange, Field: string(f.Desc.Name()), Offset: -1,
			Message: fmt.Sprintf("value %d is below the declared minimum %d", v, *f.Meta.ValueMin)}
	}
	if f.Meta.ValueMax != nil && v > *f.Meta.ValueMax {
		return &Error{Code: ErrValueRange, Field: string(f.Desc.Name()), Offset: -1,
			Message: fmt.Sprintf("value %d is above the declared maximum %d", v, *f.Meta.ValueMax)}
	}
	return nil
}

func validateCountBounds(rule *Rule, count int) error {
	if rule == nil || rule.Count == nil {
		return nil
	}
	if count < int(rule.Count.MinCount) {
		return &Error{Code: ErrValueRange, RuleID: rule.ID, Offset: -1,
			Message: fmt.Sprintf("count %d is below the rule minimum %d", count, rule.Count.MinCount)}
	}
	if rule.Count.MaxCount != 0 && count > int(rule.Count.MaxCount) {
		return &Error{Code: ErrValueRange, RuleID: rule.ID, Offset: -1,
			Message: fmt.Sprintf("count %d is above the rule maximum %d", count, rule.Count.MaxCount)}
	}
	return nil
}

// validateFixedRegions validates every declared spare/fixed bit region that lies
// inside the present value octets and advances endBit over them.
func (s *Schema) validateFixedRegions(md protoreflect.MessageDescriptor, data []byte, endBit *int) error {
	wm, ok := s.wireMeta[md.FullName()]
	if !ok {
		return nil
	}
	total := bitCapacity(len(data))
	for _, region := range wm.FixedBitRegions {
		start := bitOffset(int(region.BitOctet), int(region.BitMSB))
		if start >= total {
			// The region belongs to trailing octets that this value does not
			// carry; the schema expresses them as optional extension octets.
			continue
		}
		if start+int(region.BitWidth) > total {
			return &Error{Code: ErrTruncated, Offset: start / 8, MessageTy: string(md.FullName()),
				Message: "fixed bit region extends beyond the value octets"}
		}
		v, err := readBits(data, int(region.BitOctet), int(region.BitMSB), int(region.BitWidth))
		if err != nil {
			return err
		}
		if v != region.Value {
			return &Error{Code: ErrFixedBits, Offset: start / 8, MessageTy: string(md.FullName()),
				Message: fmt.Sprintf("spare/reserved bit region carries %d, schema requires %d", v, region.Value)}
		}
		if endBit != nil {
			end := start + int(region.BitWidth)
			if end > *endBit {
				*endBit = end
			}
		}
	}
	return nil
}

// setScalar writes an unsigned wire integer into a scalar field, preserving enum
// numeric values.
func (s *Schema) setScalar(msg protoreflect.Message, fd protoreflect.FieldDescriptor, v uint64) error {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		msg.Set(fd, protoreflect.ValueOfBool(v != 0))
	case protoreflect.EnumKind:
		msg.Set(fd, protoreflect.ValueOfEnum(protoreflect.EnumNumber(v)))
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		msg.Set(fd, protoreflect.ValueOfUint32(uint32(v)))
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		msg.Set(fd, protoreflect.ValueOfUint64(v))
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		msg.Set(fd, protoreflect.ValueOfInt32(int32(v)))
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		msg.Set(fd, protoreflect.ValueOfInt64(int64(v)))
	default:
		return &Error{Code: ErrUnsupportedFormat, Field: string(fd.Name()), Offset: -1,
			Message: fmt.Sprintf("scalar kind %s is not implemented", fd.Kind())}
	}
	return nil
}

// decodeLayout interprets one element layout program against one message.
func (s *Schema) decodeLayout(rule *Rule, md protoreflect.MessageDescriptor, msg protoreflect.Message, data []byte, ctx *evalContext) (int, error) {
	if rule == nil || rule.ElementLayout == nil {
		return 0, &Error{Code: ErrInvalidDescriptor, Offset: -1, Message: "element layout rule has no payload"}
	}
	if err := s.checkRuleExecutable(rule); err != nil {
		return 0, err
	}
	if rule.ElementLayout.ElementMessage != "" && rule.ElementLayout.ElementMessage != string(md.FullName()) {
		return 0, &Error{Code: ErrInvalidDescriptor, RuleID: rule.ID, Offset: -1,
			Message: "element layout declares a different element message"}
	}
	d := &layoutDecoder{data: data}
	if err := s.decodeLayoutSteps(rule.ElementLayout.Steps, md, msg, d, ctx); err != nil {
		return 0, err
	}
	consumed := d.consumed()
	if consumed > len(data) {
		return 0, &Error{Code: ErrTruncated, Offset: len(data), MessageTy: string(md.FullName()),
			Message: "element layout reads beyond the available octets"}
	}
	end := consumed * 8
	if err := s.validateFixedRegions(md, data[:consumed], &end); err != nil {
		return 0, err
	}
	if end > consumed*8 {
		return 0, &Error{Code: ErrInvalidLength, Offset: consumed, MessageTy: string(md.FullName()),
			Message: "fixed bit region extends beyond the decoded element"}
	}
	return consumed, nil
}

type layoutDecoder struct {
	data              []byte
	cursor            int
	maxEnd            int
	pendingLength     *int
	pendingLengthRule string
}

func (d *layoutDecoder) consumed() int {
	if d.cursor > d.maxEnd {
		return d.cursor
	}
	return d.maxEnd
}

func (s *Schema) decodeLayoutSteps(steps []LayoutStep, md protoreflect.MessageDescriptor, msg protoreflect.Message, d *layoutDecoder, ctx *evalContext) error {
	for _, step := range steps {
		switch step.Kind {
		case layoutStepEnd:
			return nil

		case layoutStepField:
			f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field))
			if !ok {
				return &Error{Code: ErrInvalidDescriptor, Offset: d.cursor, MessageTy: string(md.FullName()),
					Message: "layout step references an unknown field " + step.Field}
			}
			if f.Desc.IsList() || f.Desc.Kind() == protoreflect.MessageKind {
				return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "layout field step must reference a scalar field; repeated/message fields need their own step"}
			}
			if f.Meta.BitOctet == nil || f.Meta.BitWidth == nil {
				return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "layout field step without bit coordinates is not implemented"}
			}
			octet := int(*f.Meta.BitOctet)
			msb := 8
			if f.Meta.BitMSB != nil {
				msb = int(*f.Meta.BitMSB)
			}
			width := int(*f.Meta.BitWidth)
			start := bitOffset(octet, msb)
			if start+width > bitCapacity(len(d.data)) {
				return &Error{Code: ErrTruncated, Offset: start / 8, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "element field exceeds the available octets"}
			}
			v, err := readBits(d.data, octet, msb, width)
			if err != nil {
				return err
			}
			if err := s.setScalar(msg, f.Desc, v); err != nil {
				return err
			}
			if err := validateValueRange(f, v); err != nil {
				return annotate(err, func(e *Error) { e.Field = step.Field })
			}
			if end := (start + width + 7) / 8; end > d.cursor {
				d.cursor = end
			}
			if end := start + width; end > d.maxEnd*8 {
				d.maxEnd = (end + 7) / 8
			}

		case layoutStepLengthField:
			width := int(step.LengthWidth)
			if width == 0 {
				if f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field)); ok && f.Meta.BitWidth != nil {
					width = int(*f.Meta.BitWidth) / 8
				}
			}
			if width != 1 && width != 2 {
				return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "length field width other than one or two octets is not implemented"}
			}
			if d.cursor+width > len(d.data) {
				return &Error{Code: ErrTruncated, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "length field exceeds the available octets"}
			}
			var l uint64
			for i := 0; i < width; i++ {
				l = l<<8 | uint64(d.data[d.cursor+i])
			}
			f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field))
			if !ok {
				return &Error{Code: ErrInvalidDescriptor, Offset: d.cursor, MessageTy: string(md.FullName()),
					Message: "length field step references an unknown field " + step.Field}
			}
			if err := s.setScalar(msg, f.Desc, l); err != nil {
				return err
			}
			d.cursor += width
			v := int(l)
			d.pendingLength = &v
			d.pendingLengthRule = step.LengthDerivationRuleID
			if end := d.cursor * 8; end > d.maxEnd*8 {
				d.maxEnd = d.cursor
			}

		case layoutStepOneofVariant:
			if err := s.decodeOneofVariant(step, md, msg, d, ctx); err != nil {
				return err
			}

		case layoutStepRepeatedElement:
			if err := s.decodeRepeatedElement(step, md, msg, d, ctx); err != nil {
				return err
			}

		case layoutStepConditionalBlock:
			rule, err := s.resolveRule(step.ConditionRuleID, ruleKindConditional)
			if err != nil {
				return err
			}
			if err := s.checkRuleExecutable(rule); err != nil {
				return err
			}
			ok, err := s.evaluateRuleForBlock(rule, msg, ctx)
			if err != nil {
				return err
			}
			if ok {
				if err := s.decodeLayoutSteps(step.Steps, md, msg, d, ctx); err != nil {
					return err
				}
			}

		case layoutStepFixedOctets:
			if d.cursor+int(step.Octets) > len(d.data) {
				return &Error{Code: ErrTruncated, Offset: d.cursor, MessageTy: string(md.FullName()),
					Message: "fixed octets exceed the available element octets"}
			}
			d.cursor += int(step.Octets)

		case layoutStepDiscriminator:
			if _, ok := s.rules[step.DelegationRuleID]; ok {
				return &Error{Code: ErrDelegationRequired, RuleID: step.DelegationRuleID, Offset: d.cursor,
					MessageTy: string(md.FullName()), Message: "discriminator octet framing is not implemented"}
			}
			return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()),
				Message: "discriminator-octet layout step is not implemented"}

		case layoutStepDelegatedPayload:
			return &Error{Code: ErrDelegationRequired, RuleID: step.DelegationRuleID, Offset: d.cursor,
				MessageTy: string(md.FullName()), Message: "delegated payload layout step is not implemented by this engine build"}

		default:
			return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()),
				Message: fmt.Sprintf("layout step kind %d is not implemented", step.Kind)}
		}
	}
	return nil
}

func (s *Schema) decodeOneofVariant(step LayoutStep, md protoreflect.MessageDescriptor, msg protoreflect.Message, d *layoutDecoder, ctx *evalContext) error {
	oneof := md.Oneofs().ByName(protoreflect.Name(step.Field))
	if oneof == nil {
		return &Error{Code: ErrInvalidDescriptor, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: "one-of-variant step references an unknown oneof " + step.Field}
	}
	selected, fallback, err := s.selectOneofMember(oneof, md, msg)
	if err != nil {
		return err
	}
	if selected == nil {
		return &Error{Code: ErrOneofSelection, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: "no declared member matches the discriminator on the wire"}
	}
	if fallback {
		// A fallback member is only legal when its delegated framing boundary
		// is fully known; otherwise it must fail closed.
		if err := s.checkRuleExecutable(selected.Delegation); err != nil {
			return annotate(err, func(e *Error) { e.Field = string(selected.Desc.Name()) })
		}
	}
	if selected.Condition != nil {
		scope := int32(conditionScopeBoth)
		if selected.Condition.Condition != nil && len(selected.Condition.Condition.Bindings) > 0 {
			scope = selected.Condition.Condition.Bindings[0].Scope
		}
		if scopeIncludes(scope, true) {
			ok, err := s.evaluateCondition(selected.Condition, selected.Desc.Name(), msg, ctx)
			if err != nil {
				return annotate(err, func(e *Error) { e.Field = string(selected.Desc.Name()) })
			}
			if !ok {
				return &Error{Code: ErrConditionViolation, RuleID: selected.Condition.ID, Offset: d.cursor,
					MessageTy: string(md.FullName()), Field: string(selected.Desc.Name()),
					Message: "oneof member is forbidden by its conditional rule in this message direction"}
			}
		}
	}
	if selected.Desc.Kind() != protoreflect.MessageKind {
		return &Error{Code: ErrUnsupportedFormat, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
			Message: "oneof variant member is not a message"}
	}
	if d.pendingLength == nil {
		return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: "oneof variant without a preceding length field is not implemented"}
	}
	n := *d.pendingLength
	if d.cursor+n > len(d.data) {
		return &Error{Code: ErrInvalidLength, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: fmt.Sprintf("declared variant length %d exceeds the available octets", n)}
	}
	sub := d.data[d.cursor : d.cursor+n]
	member := dynamicpb.NewMessage(selected.Desc.Message())
	if wm, ok := s.wireMeta[selected.Desc.Message().FullName()]; ok && wm.LayoutRuleID != "" {
		rule := s.rules[wm.LayoutRuleID]
		consumed, err := s.decodeLayout(rule, selected.Desc.Message(), member, sub, ctx)
		if err != nil {
			return err
		}
		if consumed != n {
			return &Error{Code: ErrInvalidLength, Offset: d.cursor, MessageTy: string(md.FullName()),
				Message: "oneof variant value does not fill its declared length"}
		}
	} else {
		if err := s.decodeValueFields(selected.Desc.Message(), member, sub, ctx); err != nil {
			return err
		}
	}
	msg.Set(selected.Desc, protoreflect.ValueOfMessage(member))
	if d.pendingLengthRule != "" {
		rule, ok := s.rules[d.pendingLengthRule]
		if !ok {
			return newError(ErrInvalidDescriptor, "length derivation rule %q is referenced but not registered", d.pendingLengthRule)
		}
		if err := s.checkRuleExecutable(rule); err != nil {
			return err
		}
		if err := s.validateDerivedLength(rule, msg, n); err != nil {
			return err
		}
	}
	d.cursor += n
	if end := d.cursor * 8; end > d.maxEnd*8 {
		d.maxEnd = d.cursor
	}
	d.pendingLength = nil
	d.pendingLengthRule = ""
	return nil
}

// selectOneofMember selects the member of oneof that the discriminator carried by
// a sibling field points at. A member without a discriminator value is a
// forward-compatibility fallback and is only accepted when a delegated-structure
// rule with a known boundary frames it.
func (s *Schema) selectOneofMember(oneof protoreflect.OneofDescriptor, md protoreflect.MessageDescriptor, msg protoreflect.Message) (*Field, bool, error) {
	var fallback *Field
	for i := 0; i < oneof.Fields().Len(); i++ {
		mfd := oneof.Fields().Get(i)
		f, ok := s.fieldByNameOf(md, mfd.Name())
		if !ok {
			return nil, false, &Error{Code: ErrInvalidDescriptor, MessageTy: string(md.FullName()),
				Message: "oneof member has no field metadata: " + string(mfd.Name())}
		}
		if f.Meta.Discriminator == nil {
			if f.Meta.DelegationRuleID != "" {
				fallback = f
			}
			continue
		}
		if f.Meta.DiscriminatorSourceKind != 0 && f.Meta.DiscriminatorSourceKind != discriminatorSourceSiblingField {
			return nil, false, &Error{Code: ErrUnsupportedRule, MessageTy: string(md.FullName()), Field: string(fm(mfd)),
				Message: "only sibling-field oneof discriminators are implemented"}
		}
		srcName := protoreflect.Name(f.Meta.DiscriminatorSourceField)
		srcFD := md.Fields().ByName(srcName)
		if srcFD == nil {
			return nil, false, &Error{Code: ErrInvalidDescriptor, MessageTy: string(md.FullName()),
				Message: "oneof discriminator source field does not exist: " + f.Meta.DiscriminatorSourceField}
		}
		if fieldIsPresent(msg, srcFD) && fieldNumeric(msg, srcFD) == int64(*f.Meta.Discriminator) {
			return f, false, nil
		}
	}
	if fallback != nil {
		return fallback, true, nil
	}
	return nil, false, nil
}

func fm(fd protoreflect.FieldDescriptor) string { return string(fd.Name()) }

func (s *Schema) decodeRepeatedElement(step LayoutStep, md protoreflect.MessageDescriptor, msg protoreflect.Message, d *layoutDecoder, ctx *evalContext) error {
	f, ok := s.fieldByNameOf(md, protoreflect.Name(step.Field))
	if !ok || !f.Desc.IsList() {
		return &Error{Code: ErrInvalidDescriptor, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: "repeated-element step references an unknown or non-repeated field " + step.Field}
	}
	countRuleID := step.CountRuleID
	if countRuleID == "" && f.Count != nil {
		countRuleID = f.Count.ID
	}
	count := -1
	var countRule *Rule
	if countRuleID != "" {
		r, ok := s.rules[countRuleID]
		if !ok {
			return newError(ErrInvalidDescriptor, "count rule %q is referenced but not registered", countRuleID)
		}
		if err := s.checkRuleExecutable(r); err != nil {
			return err
		}
		countRule = r
		if step.Termination == layoutTerminationElementCount {
			cfd := md.Fields().ByName(protoreflect.Name(r.Count.CountField.Field))
			if cfd == nil {
				return &Error{Code: ErrInvalidDescriptor, MessageTy: string(md.FullName()),
					Message: "count rule count field does not exist"}
			}
			if !fieldIsPresent(msg, cfd) {
				return &Error{Code: ErrMissingMandatory, Offset: d.cursor, MessageTy: string(md.FullName()), Field: string(cfd.Name()),
					Message: "element count field is missing before the repeated list"}
			}
			count = int(fieldNumeric(msg, cfd))
		}
	}
	if step.Termination != layoutTerminationElementCount && step.Termination != layoutTerminationContainerEnd {
		return &Error{Code: ErrUnsupportedRule, Offset: d.cursor, MessageTy: string(md.FullName()),
			Message: fmt.Sprintf("repeated-element termination %d is not implemented", step.Termination)}
	}
	layoutRule, ok := s.rules[step.ElementLayoutRuleID]
	if !ok {
		return newError(ErrInvalidDescriptor, "element layout rule %q is referenced but not registered", step.ElementLayoutRuleID)
	}
	list := msg.Mutable(f.Desc).List()
	for {
		if count >= 0 && list.Len() >= count {
			break
		}
		if d.cursor >= len(d.data) {
			if count >= 0 && list.Len() < count {
				return &Error{Code: ErrTruncated, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
					Message: "repeated list ended before the declared element count"}
			}
			if count < 0 {
				break
			}
		}
		elem := dynamicpb.NewMessage(f.Desc.Message())
		consumed, err := s.decodeLayout(layoutRule, f.Desc.Message(), elem, d.data[d.cursor:], ctx)
		if err != nil {
			return err
		}
		if consumed <= 0 {
			return &Error{Code: ErrInvalidLength, Offset: d.cursor, MessageTy: string(md.FullName()), Field: step.Field,
				Message: "list element layout consumed no octets"}
		}
		list.Append(protoreflect.ValueOfMessage(elem))
		d.cursor += consumed
	}
	if count >= 0 && countRule != nil {
		if list.Len() != count {
			return &Error{Code: ErrInvalidLength, Offset: d.cursor, MessageTy: string(md.FullName()), RuleID: countRule.ID,
				Message: "decoded element count differs from the encoded count field"}
		}
		derived, err := s.deriveCount(countRule, msg)
		if err != nil {
			return err
		}
		if derived != count {
			return &Error{Code: ErrInvalidLength, Offset: d.cursor, MessageTy: string(md.FullName()), RuleID: countRule.ID,
				Message: fmt.Sprintf("count rule derives %d but the count field encodes %d", derived, count)}
		}
	}
	if end := d.cursor * 8; end > d.maxEnd*8 {
		d.maxEnd = d.cursor
	}
	return nil
}

// deriveCount evaluates a count rule against a message. It is used both to
// validate a decoded count field and to derive the value on encode.
func (s *Schema) deriveCount(rule *Rule, msg protoreflect.Message) (int, error) {
	if rule == nil || rule.Count == nil {
		return 0, newError(ErrInvalidDescriptor, "nil count rule")
	}
	cr := rule.Count
	source := cr.DefaultSource
	constant := cr.DefaultConstant
	listRef := cr.ListField
	if cr.DiscriminatorField != nil && len(cr.Cases) > 0 {
		dfd := msg.Descriptor().Fields().ByName(protoreflect.Name(cr.DiscriminatorField.Field))
		if dfd == nil {
			return 0, newError(ErrInvalidDescriptor, "count rule discriminator field does not exist")
		}
		disc := fieldNumeric(msg, dfd)
		for _, c := range cr.Cases {
			matched, err := matchCountCase(c, dfd, disc)
			if err != nil {
				return 0, err
			}
			if matched {
				source = c.Source
				constant = c.Constant
				if c.ListField != nil {
					listRef = *c.ListField
				}
				break
			}
		}
	}
	switch source {
	case countSourceConstant:
		return int(constant), nil
	case countSourceEncodedElementCount:
		list, err := s.resolveListField(listRef, msg)
		if err != nil {
			return 0, err
		}
		return list.Len(), nil
	}
	return 0, &Error{Code: ErrUnsupportedRule, RuleID: rule.ID, Offset: -1,
		Message: "count source is not implemented by this engine build"}
}

func matchCountCase(c CountCase, dfd protoreflect.FieldDescriptor, disc int64) (bool, error) {
	for _, v := range c.WhenValues {
		if v == disc {
			return true, nil
		}
	}
	if dfd.Kind() == protoreflect.EnumKind {
		enum := dfd.Enum()
		for _, name := range c.WhenEnumValues {
			v := enum.Values().ByName(protoreflect.Name(name))
			if v == nil {
				return false, &Error{Code: ErrInvalidDescriptor, Field: string(dfd.Name()), Offset: -1,
					Message: "count rule references an undeclared enum value " + name}
			}
			if int64(v.Number()) == disc {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *Schema) resolveListField(ref FieldRef, msg protoreflect.Message) (protoreflect.List, error) {
	if ref.Message != "" && ref.Message != string(msg.Descriptor().FullName()) {
		return nil, &Error{Code: ErrUnsupportedRule, Field: ref.Field, Offset: -1,
			Message: "count rule list field in another message is not implemented"}
	}
	fd := msg.Descriptor().Fields().ByName(protoreflect.Name(ref.Field))
	if fd == nil {
		return nil, &Error{Code: ErrInvalidDescriptor, Field: ref.Field, Offset: -1,
			Message: "count rule list field does not exist"}
	}
	if !fd.IsList() {
		return nil, &Error{Code: ErrInvalidDescriptor, Field: ref.Field, Offset: -1,
			Message: "count rule list field is not repeated"}
	}
	return msg.Get(fd).List(), nil
}

// validateDerivedLength validates a derived length against its rule.
func (s *Schema) validateDerivedLength(rule *Rule, msg protoreflect.Message, measuredOctets int) error {
	if rule == nil || rule.LengthDeriv == nil {
		return newError(ErrInvalidDescriptor, "length derivation rule has no payload")
	}
	measure := rule.LengthDeriv.DefaultMeasure
	if rule.LengthDeriv.DiscriminatorField != nil && len(rule.LengthDeriv.Cases) > 0 {
		dfd := msg.Descriptor().Fields().ByName(protoreflect.Name(rule.LengthDeriv.DiscriminatorField.Field))
		if dfd == nil {
			return newError(ErrInvalidDescriptor, "length derivation discriminator field does not exist")
		}
		disc := fieldNumeric(msg, dfd)
		for _, c := range rule.LengthDeriv.Cases {
			matched := false
			for _, v := range c.WhenValues {
				if v == disc {
					matched = true
				}
			}
			if !matched && dfd.Kind() == protoreflect.EnumKind {
				enum := dfd.Enum()
				for _, name := range c.WhenEnumValues {
					ev := enum.Values().ByName(protoreflect.Name(name))
					if ev != nil && int64(ev.Number()) == disc {
						matched = true
					}
				}
			}
			if matched {
				measure = c.Measure
				if measure == lengthMeasureConstantOctets {
					if int(c.ConstantOctets) != measuredOctets {
						return &Error{Code: ErrInvalidLength, RuleID: rule.ID, Offset: -1,
							Message: fmt.Sprintf("derived length is %d, constant case requires %d", measuredOctets, c.ConstantOctets)}
					}
				}
				return nil
			}
		}
	}
	switch measure {
	case lengthMeasureFollowingOctetsInElement:
		return nil
	case lengthMeasureConstantOctets:
		return &Error{Code: ErrUnsupportedRule, RuleID: rule.ID, Offset: -1,
			Message: "constant-octets length rule without a discriminator case is not implemented"}
	case lengthMeasureNamedFieldOctets:
		if rule.LengthDeriv.MeasuredField == nil {
			return &Error{Code: ErrInvalidDescriptor, RuleID: rule.ID, Offset: -1,
				Message: "named-field length rule has no measured field"}
		}
		fd := msg.Descriptor().Fields().ByName(protoreflect.Name(rule.LengthDeriv.MeasuredField.Field))
		if fd == nil {
			return &Error{Code: ErrInvalidDescriptor, RuleID: rule.ID, Offset: -1,
				Message: "measured field does not exist"}
		}
		var n int
		switch fd.Kind() {
		case protoreflect.BytesKind:
			n = len(msg.Get(fd).Bytes())
		default:
			return &Error{Code: ErrUnsupportedRule, RuleID: rule.ID, Offset: -1,
				Message: "named-field length rule measures a non-bytes field, which is not implemented"}
		}
		if n != measuredOctets {
			return &Error{Code: ErrInvalidLength, RuleID: rule.ID, Offset: -1,
				Message: fmt.Sprintf("derived length is %d, named field is %d octets", measuredOctets, n)}
		}
		return nil
	}
	return &Error{Code: ErrUnsupportedRule, RuleID: rule.ID, Offset: -1,
		Message: "length measure is not implemented by this engine build"}
}

// scopeIncludes reports whether a condition scope applies to decode or encode.
func scopeIncludes(scope int32, decode bool) bool {
	if scope == conditionScopeBoth {
		return true
	}
	if decode {
		return scope == conditionScopeDecode
	}
	return scope == conditionScopeEncode
}

// annotate enriches an *Error with caller context. Non-engine errors pass
// through unchanged.
func annotate(err error, fn func(*Error)) error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		fn(e)
	}
	return err
}
