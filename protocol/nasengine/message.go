package nasengine

import (
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// supportedRuleKinds is the closed set of rule kinds this engine build can
// execute. Every other declared rule kind fails closed when it is actually
// referenced by the requested operation.
var supportedRuleKinds = map[int32]bool{
	ruleKindConditional:        true,
	ruleKindElementLayout:      true,
	ruleKindCount:              true,
	ruleKindLengthDerivation:   true,
	ruleKindDelegatedStructure: true,
}

func (s *Schema) buildMessageType(md protoreflect.MessageDescriptor, mm MessageMeta) (*MessageType, error) {
	mt := &MessageType{
		Desc:        md,
		Meta:        mm,
		FieldByName: map[protoreflect.Name]*Field{},
	}
	if wm, ok := s.wireMeta[md.FullName()]; ok {
		mt.Wire = wm
	}

	plan, ok := s.fieldsByMessage[md.FullName()]
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "field plan for %s is missing", md.FullName())
	}
	mt.Fields = append(mt.Fields, plan...)
	for name, f := range s.fieldByName[md.FullName()] {
		mt.FieldByName[name] = f
	}

	sort.SliceStable(mt.Fields, func(i, j int) bool {
		a, b := mt.Fields[i].Meta.EncodingOrder, mt.Fields[j].Meta.EncodingOrder
		if a == nil || b == nil {
			if a == nil && b == nil {
				return mt.Fields[i].Desc.Number() < mt.Fields[j].Desc.Number()
			}
			return a != nil
		}
		if *a != *b {
			return *a < *b
		}
		return mt.Fields[i].Desc.Number() < mt.Fields[j].Desc.Number()
	})

	iei8 := map[uint32]bool{}
	iei4 := map[uint32]bool{}
	for _, f := range mt.Fields {
		switch {
		case f.Meta.DecoderOnly:
			// decoder-only evidence fields never occupy a wire position.
		case f.Meta.IEI != nil:
			if f.Meta.Format == ieFormatError || f.Meta.Format == ieFormatUnspecified {
				return nil, newError(ErrInvalidDescriptor, "optional field %s declares no IE format", f.Desc.FullName())
			}
			width := 8
			if f.Meta.IEIWidthBits != nil {
				width = int(*f.Meta.IEIWidthBits)
			}
			switch width {
			case 8:
				if iei8[*f.Meta.IEI] {
					return nil, newError(ErrInvalidDescriptor, "duplicate 8-bit IEI 0x%02X in %s", *f.Meta.IEI, md.FullName())
				}
				iei8[*f.Meta.IEI] = true
			case 4:
				if iei4[*f.Meta.IEI] {
					return nil, newError(ErrInvalidDescriptor, "duplicate 4-bit IEI 0x%X in %s", *f.Meta.IEI, md.FullName())
				}
				iei4[*f.Meta.IEI] = true
			default:
				return nil, &Error{Code: ErrInvalidIEIWidth, Field: string(f.Desc.Name()), Offset: -1,
					Message: "IEI width must be 4 or 8 bits"}
			}
			mt.Optional = append(mt.Optional, f)
		default:
			if f.Meta.Format != ieFormatV {
				return nil, newError(ErrInvalidDescriptor, "field %s has no IEI but format %d", f.Desc.FullName(), f.Meta.Format)
			}
			if f.Meta.Presence == presenceMandatory {
				mt.Header = append(mt.Header, f)
			}
		}
	}

	// Determine the message-type selector field: a mandatory header field whose
	// enum type enumerates the message_type_code declared by the message option.
	// This is descriptor metadata, not a message-specific switch: a message type
	// is located by the schema's own metadata for every NAS message.
	for _, f := range mt.Header {
		if f.Desc.Kind() != protoreflect.EnumKind {
			continue
		}
		enum := f.Desc.Enum()
		if enum == nil {
			continue
		}
		if enum.Values().ByNumber(protoreflect.EnumNumber(mm.MessageTypeCode)) == nil {
			continue
		}
		if mt.Selector != nil {
			return nil, newError(ErrInvalidDescriptor, "message %s has more than one candidate message-type selector field", md.FullName())
		}
		mt.Selector = f
	}
	if mt.Selector == nil {
		return nil, newError(ErrInvalidDescriptor, "message %s has no message-type selector field metadata", md.FullName())
	}

	offset := 0
	for _, f := range mt.Header {
		width, err := headerFieldWidth(f)
		if err != nil {
			return nil, err
		}
		if f == mt.Selector {
			if width != 1 {
				return nil, newError(ErrInvalidDescriptor, "message-type selector %s must be one octet, declared %d", f.Desc.FullName(), width)
			}
			mt.SelectorOffset = offset
		}
		offset += width
	}

	// Register the EPD group. Messages sharing an EPD must agree on the selector
	// offset: the plain NAS header layout is a family-level fact.
	epd := mm.ExtendedProtocolDiscriminator
	group, ok := s.epdGroups[epd]
	if !ok {
		group = &epdGroup{epd: epd, selectorOffset: mt.SelectorOffset, selectorWidth: 1, messages: map[uint32]*MessageType{}}
		s.epdGroups[epd] = group
	} else if group.selectorOffset != mt.SelectorOffset {
		return nil, newError(ErrInvalidDescriptor, "EPD 0x%02X groups messages with different message-type selector offsets", epd)
	}
	if _, exists := group.messages[mm.MessageTypeCode]; exists {
		return nil, newError(ErrInvalidDescriptor, "EPD 0x%02X message type 0x%02X is declared by more than one message", epd, mm.MessageTypeCode)
	}
	group.messages[mm.MessageTypeCode] = mt

	return mt, nil
}

// headerFieldWidth returns the fixed octet width of a mandatory header field.
func headerFieldWidth(f *Field) (int, error) {
	if f.Meta.ValueMinOctets == nil {
		return 0, newError(ErrInvalidDescriptor, "mandatory header field %s declares no octet width", f.Desc.FullName())
	}
	w := *f.Meta.ValueMinOctets
	if f.Meta.ValueMaxOctets != nil && *f.Meta.ValueMaxOctets != w {
		return 0, newError(ErrInvalidDescriptor, "mandatory header field %s has a variable octet width", f.Desc.FullName())
	}
	if f.Meta.BitOctet != nil || f.Meta.BitWidth != nil {
		return 0, newError(ErrUnsupportedRule, "mandatory header field %s uses bit coordinates, which this engine does not combine with V framing", f.Desc.FullName())
	}
	if w == 0 || w > 8 {
		return 0, newError(ErrInvalidDescriptor, "mandatory header field %s has unsupported width %d", f.Desc.FullName(), w)
	}
	return int(w), nil
}

// resolveFieldRules resolves and kind-checks every rule reference of a field.
func (s *Schema) resolveFieldRules(f *Field) error {
	var err error
	if f.Condition, err = s.resolveRule(f.Meta.ConditionRuleID, ruleKindConditional); err != nil {
		return err
	}
	if f.ElementLayout, err = s.resolveRule(f.Meta.ElementLayoutRuleID, ruleKindElementLayout); err != nil {
		return err
	}
	if f.Count, err = s.resolveRule(f.Meta.CountRuleID, ruleKindCount); err != nil {
		return err
	}
	if f.LengthDeriv, err = s.resolveRule(f.Meta.LengthDerivationRuleID, ruleKindLengthDerivation); err != nil {
		return err
	}
	if f.Delegation, err = s.resolveRule(f.Meta.DelegationRuleID, ruleKindDelegatedStructure); err != nil {
		return err
	}
	if f.Placement, err = s.resolveRule(f.Meta.PlacementRuleID, ruleKindPlacement); err != nil {
		return err
	}
	if f.Consistency, err = s.resolveRule(f.Meta.ConsistencyRuleID, ruleKindConsistency); err != nil {
		return err
	}
	if f.LengthWidth, err = s.resolveRule(f.Meta.LengthWidthRuleID, ruleKindLengthWidth); err != nil {
		return err
	}
	for _, alt := range f.Meta.AlternateIEIs {
		if _, err := s.resolveRule(alt.ConditionRuleID, ruleKindAlternateIEI); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) resolveRule(id string, wantKind int32) (*Rule, error) {
	if id == "" {
		return nil, nil
	}
	r, ok := s.rules[id]
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "rule %q is referenced but not registered", id)
	}
	if r.Kind != wantKind {
		return nil, newError(ErrInvalidDescriptor, "rule %q is registered as %s but referenced as %s", id, describeRuleKind(r.Kind), describeRuleKind(wantKind))
	}
	return r, nil
}

// checkRuleExecutable verifies that the engine may execute a referenced rule.
// INCOMPLETE and unsupported rule kinds/operand kinds fail closed.
func (s *Schema) checkRuleExecutable(r *Rule) error {
	if r == nil {
		return nil
	}
	if r.Readiness == readinessIncomplete {
		return &Error{Code: ErrIncompleteRule, RuleID: r.ID, RuleKind: describeRuleKind(r.Kind), Offset: -1,
			Message: "schema records this rule as INCOMPLETE; the engine must not guess the wire boundary"}
	}
	if !supportedRuleKinds[r.Kind] {
		return &Error{Code: ErrUnsupportedRule, RuleID: r.ID, RuleKind: describeRuleKind(r.Kind), Offset: -1,
			Message: "rule kind is not implemented by this engine build"}
	}
	if r.Kind == ruleKindDelegatedStructure {
		if r.Delegated == nil {
			return &Error{Code: ErrInvalidDescriptor, RuleID: r.ID, Offset: -1, Message: "delegated rule has no payload"}
		}
		if !r.Delegated.BoundaryKnown {
			return &Error{Code: ErrDelegationRequired, RuleID: r.ID, RuleKind: describeRuleKind(r.Kind), Offset: -1,
				Message: "delegated payload has no known NAS boundary; the engine must fail closed"}
		}
		switch r.Delegated.Boundary {
		case delegationBoundaryLengthDelimited, delegationBoundaryEnclosingRemaining, delegationBoundaryFixedOctets, delegationBoundaryVariantOctets:
			// Implemented by preserving the framed payload octets.
		default:
			return &Error{Code: ErrDelegationRequired, RuleID: r.ID, RuleKind: describeRuleKind(r.Kind), Offset: -1,
				Message: "delegated payload boundary kind is not implemented"}
		}
	}
	if r.Kind == ruleKindConditional && r.Condition != nil {
		for _, binding := range r.Condition.Bindings {
			if err := checkConditionExprSupported(binding.Expr); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkConditionExprSupported(expr *ConditionExpr) error {
	if expr == nil {
		return nil
	}
	if expr.Operand != nil {
		switch expr.Operand.Kind {
		case operandKindContextFlag, operandKindFieldValue, operandKindFieldPresence, operandKindMessageDirection:
			return nil
		default:
			return &Error{Code: ErrUnsupportedRule, RuleKind: "conditional", Offset: -1,
				Message: "condition operand kind is not implemented by this engine build"}
		}
	}
	for _, e := range expr.AllOf {
		if err := checkConditionExprSupported(e); err != nil {
			return err
		}
	}
	for _, e := range expr.AnyOf {
		if err := checkConditionExprSupported(e); err != nil {
			return err
		}
	}
	return checkConditionExprSupported(expr.Not)
}

// ieRules collects every rule reachable from an information element value
// structure (including nested element messages). The result is a derived cache.
func (s *Schema) ieRules(md protoreflect.MessageDescriptor) ([]*Rule, error) {
	if cached, ok := s.ieRuleCache[md.FullName()]; ok {
		return cached, nil
	}
	seenRule := map[string]bool{}
	seenMsg := map[protoreflect.FullName]bool{}
	var out []*Rule
	addRule := func(r *Rule) {
		if r == nil || seenRule[r.ID] {
			return
		}
		seenRule[r.ID] = true
		out = append(out, r)
	}
	var walkLayout func(rule *Rule) error
	var walkMessage func(desc protoreflect.MessageDescriptor) error
	var walkSteps func(steps []LayoutStep) error
	walkSteps = func(steps []LayoutStep) error {
		for _, step := range steps {
			if step.ConditionRuleID != "" {
				r, err := s.resolveRule(step.ConditionRuleID, ruleKindConditional)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if step.LengthDerivationRuleID != "" {
				r, err := s.resolveRule(step.LengthDerivationRuleID, ruleKindLengthDerivation)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if step.CountRuleID != "" {
				r, err := s.resolveRule(step.CountRuleID, ruleKindCount)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if step.DelegationRuleID != "" {
				r, err := s.resolveRule(step.DelegationRuleID, ruleKindDelegatedStructure)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if step.ElementLayoutRuleID != "" {
				r, err := s.resolveRule(step.ElementLayoutRuleID, ruleKindElementLayout)
				if err != nil {
					return err
				}
				addRule(r)
				if err := walkLayout(r); err != nil {
					return err
				}
			}
			if len(step.Steps) > 0 {
				if err := walkSteps(step.Steps); err != nil {
					return err
				}
			}
		}
		return nil
	}
	walkLayout = func(rule *Rule) error {
		if rule == nil || rule.ElementLayout == nil {
			return nil
		}
		// A layout program is executable only when every rule it references
		// resolves. The error must not be dropped: a partial rule set would let
		// checkIEExecutable accept a structure the interpreter cannot execute.
		return walkSteps(rule.ElementLayout.Steps)
	}
	walkMessage = func(desc protoreflect.MessageDescriptor) error {
		if seenMsg[desc.FullName()] {
			return nil
		}
		seenMsg[desc.FullName()] = true
		if wm, ok := s.wireMeta[desc.FullName()]; ok && wm.LayoutRuleID != "" {
			r, err := s.resolveRule(wm.LayoutRuleID, ruleKindElementLayout)
			if err != nil {
				return err
			}
			addRule(r)
			if err := walkLayout(r); err != nil {
				return err
			}
		}
		if im, ok := s.ieMeta[desc.FullName()]; ok && im.ValueLayoutRuleID != "" {
			r, err := s.resolveRule(im.ValueLayoutRuleID, ruleKindElementLayout)
			if err != nil {
				return err
			}
			addRule(r)
			if err := walkLayout(r); err != nil {
				return err
			}
		}
		fields := desc.Fields()
		for i := 0; i < fields.Len(); i++ {
			fd := fields.Get(i)
			meta, ok, err := decodeOption(fd.Options(), s.exts.field)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			fm, err := convertFieldMeta(meta)
			if err != nil {
				return err
			}
			if fm.ConditionRuleID != "" {
				r, err := s.resolveRule(fm.ConditionRuleID, ruleKindConditional)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.CountRuleID != "" {
				r, err := s.resolveRule(fm.CountRuleID, ruleKindCount)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.LengthDerivationRuleID != "" {
				r, err := s.resolveRule(fm.LengthDerivationRuleID, ruleKindLengthDerivation)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.DelegationRuleID != "" {
				r, err := s.resolveRule(fm.DelegationRuleID, ruleKindDelegatedStructure)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.PlacementRuleID != "" {
				r, err := s.resolveRule(fm.PlacementRuleID, ruleKindPlacement)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.ConsistencyRuleID != "" {
				r, err := s.resolveRule(fm.ConsistencyRuleID, ruleKindConsistency)
				if err != nil {
					return err
				}
				addRule(r)
			}
			if fm.LengthWidthRuleID != "" {
				r, err := s.resolveRule(fm.LengthWidthRuleID, ruleKindLengthWidth)
				if err != nil {
					return err
				}
				addRule(r)
			}
			for _, alt := range fm.AlternateIEIs {
				if alt.ConditionRuleID != "" {
					r, err := s.resolveRule(alt.ConditionRuleID, ruleKindAlternateIEI)
					if err != nil {
						return err
					}
					addRule(r)
				}
			}
			if fm.ElementLayoutRuleID != "" {
				r, err := s.resolveRule(fm.ElementLayoutRuleID, ruleKindElementLayout)
				if err != nil {
					return err
				}
				addRule(r)
				if err := walkLayout(r); err != nil {
					return err
				}
				if layout := r.ElementLayout; layout != nil {
					if elementDesc, err := s.resolveMessage(layout.ElementMessage); err == nil && elementDesc != nil {
						if err := walkMessage(elementDesc); err != nil {
							return err
						}
					} else if err != nil {
						return err
					}
				}
			}
			if fd.Kind() == protoreflect.MessageKind {
				if err := walkMessage(fd.Message()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walkMessage(md); err != nil {
		return nil, err
	}
	s.ieRuleCache[md.FullName()] = out
	return out, nil
}

// checkIEExecutable fails closed when an IE value structure needs a rule that
// this engine build cannot execute.
func (s *Schema) checkIEExecutable(md protoreflect.MessageDescriptor) error {
	rules, err := s.ieRules(md)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if err := s.checkRuleExecutable(r); err != nil {
			if e, ok := err.(*Error); ok {
				e.MessageTy = string(md.FullName())
			}
			return err
		}
	}
	return nil
}

func (s *Schema) resolveMessage(name string) (protoreflect.MessageDescriptor, error) {
	d, err := s.files.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		return nil, newError(ErrInvalidDescriptor, "cannot resolve message %q: %v", name, err)
	}
	md, ok := d.(protoreflect.MessageDescriptor)
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "%q is not a message descriptor", name)
	}
	return md, nil
}

// messageDirection maps the descriptive direction string declared by the
// message metadata to the closed direction vocabulary. A value the engine does
// not understand stays unknown so that a direction-dependent rule fails closed.
func messageDirection(direction string) int32 {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "ue to network", "ms to network", "mobile originated", "uplink":
		return directionMSToNetwork
	case "network to ue", "network to ms", "mobile terminated", "downlink":
		return directionNetworkToMS
	}
	return directionUnspecified
}

// ieFormatError is a marker used while validating field metadata.
const ieFormatError int32 = -1

// buildFieldPlan decodes and caches the (nas) metadata of every field of a
// message. The plan is derived from the DescriptorSet; it is not authored.
func (s *Schema) buildFieldPlan(md protoreflect.MessageDescriptor) error {
	if _, ok := s.fieldsByMessage[md.FullName()]; ok {
		return nil
	}
	fields := md.Fields()
	plan := make([]*Field, 0, fields.Len())
	byName := map[protoreflect.Name]*Field{}
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		var fm FieldMeta
		meta, ok, err := decodeOption(fd.Options(), s.exts.field)
		if err != nil {
			return err
		}
		if ok {
			fm, err = convertFieldMeta(meta)
			if err != nil {
				return err
			}
		}
		field := &Field{Desc: fd, Meta: fm}
		if err := s.resolveFieldRules(field); err != nil {
			return err
		}
		plan = append(plan, field)
		byName[fd.Name()] = field
	}
	sort.SliceStable(plan, func(i, j int) bool {
		a, b := plan[i].Meta.EncodingOrder, plan[j].Meta.EncodingOrder
		if a == nil || b == nil {
			if a == nil && b == nil {
				return plan[i].Desc.Number() < plan[j].Desc.Number()
			}
			return a != nil
		}
		if *a != *b {
			return *a < *b
		}
		return plan[i].Desc.Number() < plan[j].Desc.Number()
	})
	s.fieldsByMessage[md.FullName()] = plan
	s.fieldByName[md.FullName()] = byName
	return nil
}

// fieldPlan returns the derived plan for any message in the descriptor set.
func (s *Schema) fieldPlan(md protoreflect.MessageDescriptor) ([]*Field, error) {
	if plan, ok := s.fieldsByMessage[md.FullName()]; ok {
		return plan, nil
	}
	if err := s.buildFieldPlan(md); err != nil {
		return nil, err
	}
	return s.fieldsByMessage[md.FullName()], nil
}

// fieldByNameOf returns one field of a message.
func (s *Schema) fieldByNameOf(md protoreflect.MessageDescriptor, name protoreflect.Name) (*Field, bool) {
	if plan, ok := s.fieldByName[md.FullName()]; ok {
		f, ok := plan[name]
		return f, ok
	}
	if err := s.buildFieldPlan(md); err != nil {
		return nil, false
	}
	f, ok := s.fieldByName[md.FullName()][name]
	return f, ok
}
