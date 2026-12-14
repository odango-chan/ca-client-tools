package nasengine

import (
	"google.golang.org/protobuf/reflect/protoreflect"
)

// evalContext carries everything a rule evaluation may read. The context map is
// caller-supplied: a rule that needs a context key the caller did not provide
// fails with ErrMissingContext instead of defaulting.
type evalContext struct {
	schema      *Schema
	messageType *MessageType
	direction   int32
	context     map[string]bool
}

func (c *evalContext) lookupContext(key string) (bool, error) {
	if c.context == nil {
		return false, &Error{Code: ErrMissingContext, ContextKey: key, Offset: -1,
			Message: "conditional rule requires caller-supplied context, which was not provided"}
	}
	v, ok := c.context[key]
	if !ok {
		return false, &Error{Code: ErrMissingContext, ContextKey: key, Offset: -1,
			Message: "conditional rule requires a context key that the caller did not supply"}
	}
	return v, nil
}

// evaluateCondition evaluates the binding of rule that targets fieldName inside
// msg. A rule that has no binding for the target is a schema inconsistency and
// fails closed.
func (s *Schema) evaluateCondition(rule *Rule, fieldName protoreflect.Name, msg protoreflect.Message, ctx *evalContext) (bool, error) {
	if rule == nil || rule.Condition == nil {
		return true, nil
	}
	for _, binding := range rule.Condition.Bindings {
		refMsg := binding.Field.Message
		if refMsg != "" && refMsg != string(msg.Descriptor().FullName()) {
			continue
		}
		if binding.Field.Field != "" && binding.Field.Field != string(fieldName) {
			continue
		}
		return s.evaluateExpression(binding.Expr, msg, ctx)
	}
	return false, &Error{Code: ErrInvalidDescriptor, RuleID: rule.ID, Field: string(fieldName), Offset: -1,
		Message: "conditional rule has no binding for the target field"}
}

// evaluateRuleForBlock evaluates a conditional rule that gates a layout block.
// The binding's own field reference identifies the target; a rule with several
// bindings must not be used as an unconditional block gate.
func (s *Schema) evaluateRuleForBlock(rule *Rule, msg protoreflect.Message, ctx *evalContext) (bool, error) {
	if rule == nil || rule.Condition == nil {
		return true, nil
	}
	if len(rule.Condition.Bindings) != 1 {
		return false, &Error{Code: ErrUnsupportedRule, RuleID: rule.ID, Offset: -1,
			Message: "conditional block rule with several bindings is not supported"}
	}
	binding := rule.Condition.Bindings[0]
	return s.evaluateExpression(binding.Expr, msg, ctx)
}

func (s *Schema) evaluateExpression(expr *ConditionExpr, msg protoreflect.Message, ctx *evalContext) (bool, error) {
	if expr == nil {
		return false, &Error{Code: ErrInvalidDescriptor, Offset: -1, Message: "empty condition expression"}
	}
	switch {
	case expr.Operand != nil:
		return s.evaluateOperand(expr.Operand, msg, ctx)
	case expr.AllOf != nil:
		for _, child := range expr.AllOf {
			ok, err := s.evaluateExpression(child, msg, ctx)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case expr.AnyOf != nil:
		for _, child := range expr.AnyOf {
			ok, err := s.evaluateExpression(child, msg, ctx)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case expr.Not != nil:
		ok, err := s.evaluateExpression(expr.Not, msg, ctx)
		if err != nil {
			return false, err
		}
		return !ok, nil
	}
	return false, &Error{Code: ErrUnsupportedRule, Offset: -1, Message: "unknown condition expression node"}
}

func (s *Schema) evaluateOperand(op *ConditionOperand, msg protoreflect.Message, ctx *evalContext) (bool, error) {
	switch op.Kind {
	case operandKindContextFlag:
		if op.ContextKey == "" {
			return false, &Error{Code: ErrInvalidDescriptor, Offset: -1, Message: "context-flag operand has no context key"}
		}
		value, err := ctx.lookupContext(op.ContextKey)
		if err != nil {
			return false, err
		}
		switch op.Operator {
		case conditionOpIsTrue:
			return value, nil
		case conditionOpIsFalse:
			return !value, nil
		}
		return false, &Error{Code: ErrUnsupportedRule, ContextKey: op.ContextKey, Offset: -1,
			Message: "context-flag operand uses an unsupported operator"}

	case operandKindFieldValue:
		fd, value, present, err := s.resolveFieldValue(op.Field, msg)
		if err != nil {
			return false, err
		}
		want, err := s.operandMatchesFieldValue(op, fd, value, present)
		if err != nil {
			return false, err
		}
		switch op.Operator {
		case conditionOpEquals, conditionOpIn:
			return want, nil
		case conditionOpNotEquals, conditionOpNotIn:
			return !want, nil
		}
		return false, &Error{Code: ErrUnsupportedRule, Offset: -1, Message: "field-value operand uses an unsupported operator"}

	case operandKindFieldPresence:
		fd, _, present, err := s.resolveFieldValue(op.Field, msg)
		if err != nil {
			return false, err
		}
		_ = fd
		switch op.Operator {
		case conditionOpPresent:
			return present, nil
		case conditionOpAbsent:
			return !present, nil
		}
		return false, &Error{Code: ErrUnsupportedRule, Offset: -1, Message: "field-presence operand uses an unsupported operator"}

	case operandKindMessageDirection:
		if ctx.direction == directionUnspecified {
			return false, &Error{Code: ErrConditionViolation, Offset: -1,
				Message: "direction-dependent rule cannot be evaluated: message direction is unknown"}
		}
		match := false
		for _, d := range op.Directions {
			if d == ctx.direction {
				match = true
				break
			}
		}
		switch op.Operator {
		case conditionOpEquals, conditionOpIn:
			return match, nil
		case conditionOpNotEquals, conditionOpNotIn:
			return !match, nil
		}
		return false, &Error{Code: ErrUnsupportedRule, Offset: -1, Message: "message-direction operand uses an unsupported operator"}

	default:
		return false, &Error{Code: ErrUnsupportedRule, Offset: -1,
			Message: "condition operand kind is not implemented by this engine build"}
	}
}

func (s *Schema) resolveFieldValue(ref FieldRef, msg protoreflect.Message) (protoreflect.FieldDescriptor, int64, bool, error) {
	target := msg
	if ref.Message != "" && ref.Message != string(msg.Descriptor().FullName()) {
		desc, err := s.resolveMessage(ref.Message)
		if err != nil {
			return nil, 0, false, err
		}
		// Only a direct value read of another message is supported; the
		// engine does not traverse message paths.
		_ = desc
		return nil, 0, false, &Error{Code: ErrUnsupportedRule, Field: ref.Field, Offset: -1,
			Message: "condition operand referencing another message is not implemented"}
	}
	if ref.Field == "" {
		return nil, 0, false, &Error{Code: ErrInvalidDescriptor, Offset: -1, Message: "condition operand has no field reference"}
	}
	fd := target.Descriptor().Fields().ByName(protoreflect.Name(ref.Field))
	if fd == nil {
		return nil, 0, false, &Error{Code: ErrInvalidDescriptor, Field: ref.Field, Offset: -1,
			Message: "condition operand references an unknown field"}
	}
	if fd.IsList() || fd.IsMap() {
		return fd, 0, target.Get(fd).List().Len() > 0, nil
	}
	present := fieldIsPresent(target, fd)
	if !present {
		return fd, 0, false, nil
	}
	return fd, fieldNumeric(target, fd), true, nil
}

// operandMatchesFieldValue compares the operand's integer/enum value set with the
// field value. An absent field never matches a value predicate.
func (s *Schema) operandMatchesFieldValue(op *ConditionOperand, fd protoreflect.FieldDescriptor, value int64, present bool) (bool, error) {
	if !present {
		return false, nil
	}
	for _, want := range op.Integers {
		if value == want {
			return true, nil
		}
	}
	if fd.Kind() == protoreflect.EnumKind {
		enum := fd.Enum()
		for _, name := range op.EnumValues {
			v := enum.Values().ByName(protoreflect.Name(name))
			if v == nil {
				return false, &Error{Code: ErrInvalidDescriptor, Field: string(fd.Name()), Offset: -1,
					Message: "condition references an enum value that the field's enum does not declare: " + name}
			}
			if int64(v.Number()) == value {
				return true, nil
			}
		}
	}
	return false, nil
}

// fieldIsPresent applies the schema's presence policy: explicit presence uses
// Has, implicit-presence scalars are present when non-default.
func fieldIsPresent(msg protoreflect.Message, fd protoreflect.FieldDescriptor) bool {
	if fd.IsList() {
		return msg.Get(fd).List().Len() > 0
	}
	if fd.IsMap() {
		return msg.Get(fd).Map().Len() > 0
	}
	if fd.HasPresence() || fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
		return msg.Has(fd)
	}
	return implicitScalarNonZero(msg.Get(fd), fd)
}

// implicitScalarNonZero reports whether an implicit-presence scalar carries a
// non-default value.
func implicitScalarNonZero(v protoreflect.Value, fd protoreflect.FieldDescriptor) bool {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return v.Bool()
	case protoreflect.EnumKind:
		return v.Enum() != 0
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return v.Int() != 0
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return v.Uint() != 0
	case protoreflect.BytesKind:
		return len(v.Bytes()) != 0
	case protoreflect.StringKind:
		return v.String() != ""
	}
	return false
}

// fieldNumeric reads a scalar field as a signed integer.
func fieldNumeric(msg protoreflect.Message, fd protoreflect.FieldDescriptor) int64 {
	v := msg.Get(fd)
	switch fd.Kind() {
	case protoreflect.EnumKind:
		return int64(v.Enum())
	case protoreflect.BoolKind:
		if v.Bool() {
			return 1
		}
		return 0
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return v.Int()
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return int64(v.Uint())
	}
	return 0
}
