package nasengine

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// The constants below mirror the closed vocabulary declared in
// ca.protocol.nas.v1.nas_options (nas_options.proto). They are schema
// vocabulary, not per-message knowledge: the engine never switches on a message
// type or field name. A value the engine does not understand is rejected
// through ErrUnsupportedRule / ErrInvalidDescriptor instead of being guessed.
const (
	ieFormatUnspecified int32 = 0
	ieFormatV           int32 = 1
	ieFormatT           int32 = 2
	ieFormatTV          int32 = 3
	ieFormatLV          int32 = 4
	ieFormatTLV         int32 = 5
	ieFormatLVE         int32 = 6
	ieFormatTLVE        int32 = 7

	presenceMandatory   int32 = 1
	presenceOptional    int32 = 2
	presenceConditional int32 = 3

	repetitionNotRepeated int32 = 1
	repetitionRepeated    int32 = 2

	lengthIndicatorNone  int32 = 0
	lengthIndicatorOne   int32 = 1
	lengthIndicatorTwo   int32 = 2
	lengthIndicatorNotIW int32 = -1

	ruleKindConditional        int32 = 1
	ruleKindElementLayout      int32 = 2
	ruleKindPlacement          int32 = 3
	ruleKindLengthWidth        int32 = 4
	ruleKindAlternateIEI       int32 = 5
	ruleKindCount              int32 = 6
	ruleKindLengthDerivation   int32 = 7
	ruleKindConsistency        int32 = 8
	ruleKindDelegatedStructure int32 = 9

	readinessExecutable        int32 = 1
	readinessExecutableWithCtx int32 = 2
	readinessDelegated         int32 = 3
	readinessIncomplete        int32 = 4

	conditionScopeEncode int32 = 1
	conditionScopeDecode int32 = 2
	conditionScopeBoth   int32 = 3

	operandKindContextFlag         int32 = 1
	operandKindFieldValue          int32 = 2
	operandKindFieldPresence       int32 = 3
	operandKindMessageDirection    int32 = 4
	operandKindSequencePredecessor int32 = 5
	operandKindSequenceSuccessor   int32 = 6

	conditionOpIsTrue    int32 = 1
	conditionOpIsFalse   int32 = 2
	conditionOpEquals    int32 = 3
	conditionOpNotEquals int32 = 4
	conditionOpIn        int32 = 5
	conditionOpNotIn     int32 = 6
	conditionOpPresent   int32 = 7
	conditionOpAbsent    int32 = 8

	layoutStepFixedOctets      int32 = 1
	layoutStepField            int32 = 2
	layoutStepLengthField      int32 = 3
	layoutStepDiscriminator    int32 = 4
	layoutStepOneofVariant     int32 = 5
	layoutStepRepeatedElement  int32 = 6
	layoutStepConditionalBlock int32 = 7
	layoutStepEnd              int32 = 8
	layoutStepDelegatedPayload int32 = 9

	layoutTerminationContainerEnd int32 = 1
	layoutTerminationElementCount int32 = 2
	layoutTerminationNextMarker   int32 = 3

	countSourceConstant            int32 = 1
	countSourceEncodedElementCount int32 = 2

	lengthMeasureFollowingOctetsInElement int32 = 1
	lengthMeasureNamedFieldOctets         int32 = 2
	lengthMeasureConstantOctets           int32 = 3

	delegationBoundaryLengthDelimited    int32 = 1
	delegationBoundaryEnclosingRemaining int32 = 2
	delegationBoundaryFixedOctets        int32 = 3
	delegationBoundaryVariantOctets      int32 = 4

	discriminatorSourceWireTypeOctet int32 = 1
	discriminatorSourceSiblingField  int32 = 2
	discriminatorSourceAncestorField int32 = 3
	discriminatorSourceEmbeddedIEI   int32 = 4

	directionUnspecified int32 = 0
	directionMSToNetwork int32 = 1
	directionNetworkToMS int32 = 2
)

// FieldRef is a schema field reference as declared in a rule payload. An empty
// Message means "the message that declares the referencing field".
type FieldRef struct {
	Message string
	Field   string
}

// FileMeta is the (nas_file) metadata of one .proto file.
type FileMeta struct {
	SchemaVersion            string
	Specification            string
	SchemaIdentity           string
	FieldNumberPolicy        string
	IEIMappingPolicy         string
	RulesRegistryVersion     uint32
	RulesRegistryDescription string
	RuleCount                int
}

// MessageMeta is the (nas_message) metadata of one NAS message.
type MessageMeta struct {
	Name                          string
	Specification                 string
	Clause                        string
	Table                         string
	MessageTypeCode               uint32
	ExtendedProtocolDiscriminator uint32
	Direction                     string
	Significance                  string
	MandatoryIECount              uint32
	OptionalIECount               uint32
	SchemaVersion                 string
	FieldNumberPolicy             string
	MandatoryHeaderPresencePolicy string
}

// IEMeta is the (nas_ie) metadata of one information element value structure.
type IEMeta struct {
	Name              string
	Specification     string
	Clause            string
	Table             string
	ValueMinOctets    *uint32
	ValueMaxOctets    *uint32
	Repetition        int32
	ValueLayoutRuleID string
}

// WireMeta is the (nas_wire) metadata of a message: message value part, IE value
// part, list element or nested component.
type WireMeta struct {
	FixedBitRegions []FixedBitRegion
	ValueOctets     *uint32
	LayoutRuleID    string
}

// FixedBitRegion is a spare/reserved or fixed extension bit region.
type FixedBitRegion struct {
	BitOctet uint32
	BitMSB   uint32
	BitWidth uint32
	Value    uint64
	SpecRef  string
}

// FieldMeta is the (nas) metadata of one field.
type FieldMeta struct {
	IEI                        *uint32
	IEIWidthBits               *uint32
	Format                     int32
	Category                   int32
	Presence                   int32
	EncodingOrder              *uint32
	LengthIndicator            int32
	ValueMinOctets             *uint32
	ValueMaxOctets             *uint32
	BitOctet                   *uint32
	BitMSB                     *uint32
	BitWidth                   *uint32
	SpecClause                 string
	SpecTable                  string
	ConditionRuleID            string
	Repetition                 int32
	ElementLayoutRuleID        string
	CountSourceField           string
	ValueSource                string
	SpecDelegation             string
	Discriminator              *uint32
	DiscriminatorKind          int32
	VariablePosition           bool
	PlacementRuleID            string
	ValueMin                   *uint64
	ValueMax                   *uint64
	ValueBits                  *uint32
	LengthWidthRuleID          string
	AlternateIEIs              []AlternateIEI
	DiscriminatorSourceKind    int32
	DiscriminatorSourceField   string
	DiscriminatorSourceMessage string
	CountRuleID                string
	LengthDerivationRuleID     string
	DelegationRuleID           string
	ConsistencyRuleID          string
	DecoderOnly                bool
}

// AlternateIEI is one alternate codepoint for an IE occurrence.
type AlternateIEI struct {
	IEI             uint32
	IEIWidthBits    uint32
	ConditionRuleID string
	SpecRef         string
}

// Field is a field descriptor plus its decoded NAS metadata and resolved rules.
// The resolved pointers are derived from the DescriptorSet at load time.
type Field struct {
	Desc          protoreflect.FieldDescriptor
	Meta          FieldMeta
	Condition     *Rule
	ElementLayout *Rule
	Count         *Rule
	LengthDeriv   *Rule
	Delegation    *Rule
	Placement     *Rule
	Consistency   *Rule
	LengthWidth   *Rule
}

// Rule is one strongly typed rule from the embedded rule registry.
type Rule struct {
	ID        string
	Kind      int32
	Readiness int32
	SpecRef   string
	Summary   string

	Condition     *ConditionRule
	ElementLayout *ElementLayoutRule
	Placement     *PlacementRule
	LengthWidth   *LengthWidthRule
	AlternateIEI  *AlternateIEIRule
	Count         *CountRule
	LengthDeriv   *LengthDerivationRule
	Consistency   *ConsistencyRule
	Delegated     *DelegatedRule
}

// ConditionRule is the structured payload of a conditional rule.
type ConditionRule struct {
	Bindings           []ConditionBinding
	ContextDescription string
}

// ConditionBinding binds one target field to a boolean expression.
type ConditionBinding struct {
	Field FieldRef
	Scope int32
	Expr  *ConditionExpr
}

// ConditionExpr is a node of the closed boolean condition tree.
type ConditionExpr struct {
	Operand *ConditionOperand
	AllOf   []*ConditionExpr
	AnyOf   []*ConditionExpr
	Not     *ConditionExpr
}

// ConditionOperand is one leaf predicate.
type ConditionOperand struct {
	Kind       int32
	Operator   int32
	ContextKey string
	Field      FieldRef
	Integers   []int64
	EnumValues []string
	Directions []int32
}

// ElementLayoutRule is the ordered wire program of one element/value part.
type ElementLayoutRule struct {
	ElementMessage string
	Steps          []LayoutStep
}

// LayoutStep is one step of an element layout.
type LayoutStep struct {
	ID                       string
	Kind                     int32
	Field                    string
	Octets                   uint32
	LengthWidth              int32
	LengthDerivationRuleID   string
	ElementLayoutRuleID      string
	CountRuleID              string
	ConditionRuleID          string
	Steps                    []LayoutStep
	Termination              int32
	TerminatorValues         []uint32
	TerminatorWidthOctets    uint32
	LengthFromField          string
	SharesDiscriminatorOctet bool
	DelegationRuleID         string
}

// PlacementRule is the structured placement payload.
type PlacementRule struct {
	Kind       int32
	AfterBlock string
	Segments   []PlacementSegment
}

// PlacementSegment is one trailer segment.
type PlacementSegment struct {
	Segment                 uint32
	Fields                  []FieldRef
	SharesOctetWithPrevious bool
}

// LengthWidthRule is the structured length-width payload.
type LengthWidthRule struct {
	DefaultWidth int32
	Cases        []LengthWidthCase
}

// LengthWidthCase is one discriminator/direction dependent width.
type LengthWidthCase struct {
	DiscriminatorField string
	WhenValue          uint32
	Width              int32
	Direction          int32
}

// AlternateIEIRule is the structured alternate-IEI payload.
type AlternateIEIRule struct {
	PrimaryIEI      uint32
	AlternateIEI    uint32
	IEIWidthBits    uint32
	MessageTypeCode uint32
	MessageName     string
}

// CountRule binds a count field to the repeated list it counts.
type CountRule struct {
	CountField         FieldRef
	ListField          FieldRef
	DefaultSource      int32
	DefaultConstant    uint32
	DiscriminatorField *FieldRef
	Cases              []CountCase
	MinCount           uint32
	MaxCount           uint32
}

// CountCase is a discriminator selected count derivation.
type CountCase struct {
	WhenValues     []int64
	WhenEnumValues []string
	Source         int32
	Constant       uint32
	ListField      *FieldRef
}

// LengthDerivationRule states what a derived length field measures.
type LengthDerivationRule struct {
	LengthField               FieldRef
	DefaultMeasure            int32
	MeasuredField             *FieldRef
	DiscriminatorField        *FieldRef
	Cases                     []LengthDerivationCase
	LengthWidthRuleID         string
	IncludesLengthFieldItself bool
}

// LengthDerivationCase is a discriminator selected measurement.
type LengthDerivationCase struct {
	DiscriminatorField string
	WhenValues         []int64
	WhenEnumValues     []string
	Measure            int32
	ConstantOctets     uint32
}

// ConsistencyRule is the structured cross-field consistency payload.
type ConsistencyRule struct {
	Kind            int32
	Fields          []FieldRef
	SequencePairing *SequencePairing
}

// SequencePairing is the sequence-pairing payload.
type SequencePairing struct {
	ListField          FieldRef
	DiscriminatorField string
	FirstValues        []int64
	SecondValues       []int64
	OneToOne           bool
	Adjacent           bool
}

// DelegatedRule states an external specification's framing boundary.
type DelegatedRule struct {
	Specification        string
	Clause               string
	Table                string
	Boundary             int32
	FixedOctets          uint32
	VariantOctets        []uint32
	ValueDomainDelegated bool
	BoundaryKnown        bool
	BoundarySpecRef      string
	Note                 string
}

// ---------------------------------------------------------------------------
// Dynamic option decoding.
//
// The engine deliberately does not compile the NAS .proto files into Go. The
// FileDescriptorSet already contains the option extension descriptors, so every
// typed option payload is decoded into a dynamic pb message using the descriptor
// set itself. This keeps the schema as the only model.
// ---------------------------------------------------------------------------

// lookupMsgField returns the named field descriptor of a dynamic message. A
// missing field means the descriptor set vocabulary differs from the engine; it
// is a schema incompatibility, not a data error.
func lookupMsgField(m protoreflect.Message, name string) (protoreflect.FieldDescriptor, error) {
	fd := m.Descriptor().Fields().ByName(protoreflect.Name(name))
	if fd == nil {
		return nil, newError(ErrInvalidDescriptor, "option message %s has no field %q", m.Descriptor().FullName(), name)
	}
	return fd, nil
}

func has(m protoreflect.Message, name string) (bool, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return false, err
	}
	if fd.HasPresence() || fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
		return m.Has(fd), nil
	}
	return false, nil
}

func getUint32(m protoreflect.Message, name string) (uint32, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return 0, err
	}
	switch fd.Kind() {
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return uint32(m.Get(fd).Uint()), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return uint32(m.Get(fd).Int()), nil
	case protoreflect.EnumKind:
		return uint32(m.Get(fd).Enum()), nil
	}
	return 0, newError(ErrInvalidDescriptor, "option field %s is not an integer/enum (%s)", name, fd.Kind())
}

func getUint64(m protoreflect.Message, name string) (uint64, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return 0, err
	}
	return m.Get(fd).Uint(), nil
}

func getString(m protoreflect.Message, name string) (string, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return "", err
	}
	return m.Get(fd).String(), nil
}

func getBool(m protoreflect.Message, name string) (bool, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return false, err
	}
	return m.Get(fd).Bool(), nil
}

func getEnum(m protoreflect.Message, name string) (int32, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return 0, err
	}
	return int32(m.Get(fd).Enum()), nil
}

func optUint32(m protoreflect.Message, name string) (*uint32, error) {
	ok, err := has(m, name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	v, err := getUint32(m, name)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func optUint64(m protoreflect.Message, name string) (*uint64, error) {
	ok, err := has(m, name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	v, err := getUint64(m, name)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func optString(m protoreflect.Message, name string) (string, error) {
	ok, err := has(m, name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return getString(m, name)
}

func optBool(m protoreflect.Message, name string) (bool, error) {
	ok, err := has(m, name)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	return getBool(m, name)
}

func repeatedUint32(m protoreflect.Message, name string) ([]uint32, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]uint32, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		out = append(out, uint32(list.Get(i).Uint()))
	}
	return out, nil
}

func repeatedInt64(m protoreflect.Message, name string) ([]int64, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]int64, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		out = append(out, list.Get(i).Int())
	}
	return out, nil
}

func repeatedString(m protoreflect.Message, name string) ([]string, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]string, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		out = append(out, list.Get(i).String())
	}
	return out, nil
}

func subMessage(m protoreflect.Message, name string) (protoreflect.Message, bool, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, false, err
	}
	if !m.Has(fd) {
		return nil, false, nil
	}
	return m.Get(fd).Message(), true, nil
}

func fieldRef(m protoreflect.Message) (FieldRef, error) {
	return FieldRef{
		Message: func() string { v, _ := getString(m, "message"); return v }(),
		Field:   func() string { v, _ := getString(m, "field"); return v }(),
	}, nil
}

// decodeOption decodes one extension option from a descriptor options message.
// The extension payload is decoded into a dynamic message whose type is the
// extension type declared by the DescriptorSet.
func decodeOption(options protoreflect.ProtoMessage, ext protoreflect.ExtensionDescriptor) (protoreflect.Message, bool, error) {
	if options == nil {
		return nil, false, nil
	}
	raw := options.ProtoReflect().GetUnknown()
	payload, ok := findExtensionBytes(raw, uint64(ext.Number()))
	if !ok {
		return nil, false, nil
	}
	msg := dynamicpb.NewMessage(ext.Message())
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, false, newError(ErrInvalidDescriptor, "cannot decode option %s: %v", ext.FullName(), err)
	}
	return msg, true, nil
}

func findExtensionBytes(raw []byte, number uint64) ([]byte, bool) {
	for len(raw) > 0 {
		tag, n := consumeVarint(raw)
		if n <= 0 {
			return nil, false
		}
		raw = raw[n:]
		fieldNum := tag >> 3
		wireType := tag & 7
		if wireType == 2 { // length-delimited
			size, sn := consumeVarint(raw)
			if sn <= 0 || int(size) > len(raw)-sn {
				return nil, false
			}
			value := raw[sn : sn+int(size)]
			if fieldNum == number {
				return value, true
			}
			raw = raw[sn+int(size):]
			continue
		}
		skip, ok := skipFieldValue(wireType, raw)
		if !ok {
			return nil, false
		}
		raw = raw[skip:]
	}
	return nil, false
}

func consumeVarint(b []byte) (uint64, int) {
	var value uint64
	var shift uint
	for i := 0; i < len(b) && i < 10; i++ {
		c := b[i]
		value |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return value, i + 1
		}
		shift += 7
	}
	return 0, -1
}

func skipFieldValue(wireType uint64, b []byte) (int, bool) {
	switch wireType {
	case 0: // varint
		_, n := consumeVarint(b)
		return n, n > 0
	case 1: // 64-bit
		if len(b) < 8 {
			return 0, false
		}
		return 8, true
	case 2: // length-delimited
		size, n := consumeVarint(b)
		if n <= 0 || int(size) > len(b)-n {
			return 0, false
		}
		return n + int(size), true
	case 5: // 32-bit
		if len(b) < 4 {
			return 0, false
		}
		return 4, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Metadata conversion.
// ---------------------------------------------------------------------------

func convertFieldMeta(m protoreflect.Message) (FieldMeta, error) {
	var fm FieldMeta
	var err error
	if fm.IEI, err = optUint32(m, "iei"); err != nil {
		return fm, err
	}
	if fm.IEIWidthBits, err = optUint32(m, "iei_width_bits"); err != nil {
		return fm, err
	}
	if fm.Format, err = getEnum(m, "format"); err != nil {
		return fm, err
	}
	if fm.Category, err = getEnum(m, "category"); err != nil {
		return fm, err
	}
	if fm.Presence, err = getEnum(m, "presence"); err != nil {
		return fm, err
	}
	if fm.EncodingOrder, err = optUint32(m, "encoding_order"); err != nil {
		return fm, err
	}
	if fm.LengthIndicator, err = getEnum(m, "length_indicator"); err != nil {
		return fm, err
	}
	if fm.ValueMinOctets, err = optUint32(m, "value_min_octets"); err != nil {
		return fm, err
	}
	if fm.ValueMaxOctets, err = optUint32(m, "value_max_octets"); err != nil {
		return fm, err
	}
	if fm.BitOctet, err = optUint32(m, "bit_octet"); err != nil {
		return fm, err
	}
	if fm.BitMSB, err = optUint32(m, "bit_msb"); err != nil {
		return fm, err
	}
	if fm.BitWidth, err = optUint32(m, "bit_width"); err != nil {
		return fm, err
	}
	if fm.SpecClause, err = optString(m, "spec_clause"); err != nil {
		return fm, err
	}
	if fm.SpecTable, err = optString(m, "spec_table"); err != nil {
		return fm, err
	}
	if fm.ConditionRuleID, err = optString(m, "condition_rule_id"); err != nil {
		return fm, err
	}
	if fm.Repetition, err = getEnum(m, "repetition"); err != nil {
		return fm, err
	}
	if fm.ElementLayoutRuleID, err = optString(m, "element_layout_rule_id"); err != nil {
		return fm, err
	}
	if fm.CountSourceField, err = optString(m, "count_source_field"); err != nil {
		return fm, err
	}
	if fm.ValueSource, err = optString(m, "value_source"); err != nil {
		return fm, err
	}
	if fm.SpecDelegation, err = optString(m, "spec_delegation"); err != nil {
		return fm, err
	}
	if fm.Discriminator, err = optUint32(m, "discriminator"); err != nil {
		return fm, err
	}
	if fm.DiscriminatorKind, err = getEnum(m, "discriminator_kind"); err != nil {
		return fm, err
	}
	if fm.VariablePosition, err = optBool(m, "variable_position"); err != nil {
		return fm, err
	}
	if fm.PlacementRuleID, err = optString(m, "placement_rule_id"); err != nil {
		return fm, err
	}
	if fm.ValueMin, err = optUint64(m, "value_min"); err != nil {
		return fm, err
	}
	if fm.ValueMax, err = optUint64(m, "value_max"); err != nil {
		return fm, err
	}
	if fm.ValueBits, err = optUint32(m, "value_bits"); err != nil {
		return fm, err
	}
	if fm.LengthWidthRuleID, err = optString(m, "length_width_rule_id"); err != nil {
		return fm, err
	}
	if fm.DiscriminatorSourceKind, err = getEnum(m, "discriminator_source_kind"); err != nil {
		return fm, err
	}
	if fm.DiscriminatorSourceField, err = optString(m, "discriminator_source_field"); err != nil {
		return fm, err
	}
	if fm.DiscriminatorSourceMessage, err = optString(m, "discriminator_source_message"); err != nil {
		return fm, err
	}
	if fm.CountRuleID, err = optString(m, "count_rule_id"); err != nil {
		return fm, err
	}
	if fm.LengthDerivationRuleID, err = optString(m, "length_derivation_rule_id"); err != nil {
		return fm, err
	}
	if fm.DelegationRuleID, err = optString(m, "delegation_rule_id"); err != nil {
		return fm, err
	}
	if fm.ConsistencyRuleID, err = optString(m, "consistency_rule_id"); err != nil {
		return fm, err
	}
	if fm.DecoderOnly, err = optBool(m, "decoder_only"); err != nil {
		return fm, err
	}
	altFD, err := lookupMsgField(m, "alternate_iei")
	if err != nil {
		return fm, err
	}
	if m.Has(altFD) {
		list := m.Get(altFD).List()
		for i := 0; i < list.Len(); i++ {
			item := list.Get(i).Message()
			iei, err := getUint32(item, "iei")
			if err != nil {
				return fm, err
			}
			width, err := getUint32(item, "iei_width_bits")
			if err != nil {
				return fm, err
			}
			cond, err := getString(item, "condition_rule_id")
			if err != nil {
				return fm, err
			}
			ref, err := getString(item, "spec_ref")
			if err != nil {
				return fm, err
			}
			fm.AlternateIEIs = append(fm.AlternateIEIs, AlternateIEI{IEI: iei, IEIWidthBits: width, ConditionRuleID: cond, SpecRef: ref})
		}
	}
	return fm, nil
}

func convertMessageMeta(m protoreflect.Message) (MessageMeta, error) {
	var mm MessageMeta
	var err error
	mm.Name, err = getString(m, "name")
	if err != nil {
		return mm, err
	}
	mm.Specification, err = getString(m, "specification")
	if err != nil {
		return mm, err
	}
	mm.Clause, err = getString(m, "clause")
	if err != nil {
		return mm, err
	}
	mm.Table, err = optString(m, "table")
	if err != nil {
		return mm, err
	}
	mm.MessageTypeCode, err = getUint32(m, "message_type_code")
	if err != nil {
		return mm, err
	}
	mm.ExtendedProtocolDiscriminator, err = getUint32(m, "extended_protocol_discriminator")
	if err != nil {
		return mm, err
	}
	mm.Direction, err = getString(m, "direction")
	if err != nil {
		return mm, err
	}
	mm.Significance, err = getString(m, "significance")
	if err != nil {
		return mm, err
	}
	mm.MandatoryIECount, err = getUint32(m, "mandatory_ie_count")
	if err != nil {
		return mm, err
	}
	mm.OptionalIECount, err = getUint32(m, "optional_ie_count")
	if err != nil {
		return mm, err
	}
	mm.SchemaVersion, err = getString(m, "schema_version")
	if err != nil {
		return mm, err
	}
	mm.FieldNumberPolicy, err = getString(m, "field_number_policy")
	if err != nil {
		return mm, err
	}
	mm.MandatoryHeaderPresencePolicy, err = optString(m, "mandatory_header_presence_policy")
	if err != nil {
		return mm, err
	}
	return mm, nil
}

func convertIEMeta(m protoreflect.Message) (IEMeta, error) {
	var im IEMeta
	var err error
	im.Name, err = getString(m, "name")
	if err != nil {
		return im, err
	}
	im.Specification, err = getString(m, "specification")
	if err != nil {
		return im, err
	}
	im.Clause, err = getString(m, "clause")
	if err != nil {
		return im, err
	}
	im.Table, err = optString(m, "table")
	if err != nil {
		return im, err
	}
	if im.ValueMinOctets, err = optUint32(m, "value_min_octets"); err != nil {
		return im, err
	}
	if im.ValueMaxOctets, err = optUint32(m, "value_max_octets"); err != nil {
		return im, err
	}
	if im.Repetition, err = getEnum(m, "repetition"); err != nil {
		return im, err
	}
	if im.ValueLayoutRuleID, err = optString(m, "value_layout_rule_id"); err != nil {
		return im, err
	}
	return im, nil
}

func convertWireMeta(m protoreflect.Message) (WireMeta, error) {
	var wm WireMeta
	fd, err := lookupMsgField(m, "fixed_bit_regions")
	if err != nil {
		return wm, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var region FixedBitRegion
		region.BitOctet, err = getUint32(item, "bit_octet")
		if err != nil {
			return wm, err
		}
		region.BitMSB, err = getUint32(item, "bit_msb")
		if err != nil {
			return wm, err
		}
		region.BitWidth, err = getUint32(item, "bit_width")
		if err != nil {
			return wm, err
		}
		region.Value, err = getUint64(item, "value")
		if err != nil {
			return wm, err
		}
		region.SpecRef, err = optString(item, "spec_ref")
		if err != nil {
			return wm, err
		}
		wm.FixedBitRegions = append(wm.FixedBitRegions, region)
	}
	if wm.ValueOctets, err = optUint32(m, "value_octets"); err != nil {
		return wm, err
	}
	if wm.LayoutRuleID, err = optString(m, "layout_rule_id"); err != nil {
		return wm, err
	}
	return wm, nil
}

func convertFileMeta(m protoreflect.Message) (FileMeta, error) {
	var fm FileMeta
	var err error
	fm.SchemaVersion, err = getString(m, "schema_version")
	if err != nil {
		return fm, err
	}
	fm.Specification, err = getString(m, "specification")
	if err != nil {
		return fm, err
	}
	fm.SchemaIdentity, err = getString(m, "schema_identity")
	if err != nil {
		return fm, err
	}
	fm.FieldNumberPolicy, err = getString(m, "field_number_policy")
	if err != nil {
		return fm, err
	}
	fm.IEIMappingPolicy, err = getString(m, "iei_mapping_policy")
	if err != nil {
		return fm, err
	}
	fm.RulesRegistryVersion, err = getUint32(m, "rules_registry_version")
	if err != nil {
		return fm, err
	}
	fm.RulesRegistryDescription, err = getString(m, "rules_registry_description")
	if err != nil {
		return fm, err
	}
	rulesFD, err := lookupMsgField(m, "rules")
	if err != nil {
		return fm, err
	}
	fm.RuleCount = m.Get(rulesFD).List().Len()
	return fm, nil
}

// ---------------------------------------------------------------------------
// Rule conversion.
// ---------------------------------------------------------------------------

func convertRule(m protoreflect.Message) (*Rule, error) {
	var r Rule
	var err error
	r.ID, err = getString(m, "id")
	if err != nil {
		return nil, err
	}
	if r.Kind, err = getEnum(m, "kind"); err != nil {
		return nil, err
	}
	if r.Readiness, err = getEnum(m, "readiness"); err != nil {
		return nil, err
	}
	if r.SpecRef, err = getString(m, "spec_ref"); err != nil {
		return nil, err
	}
	if r.Summary, err = getString(m, "summary"); err != nil {
		return nil, err
	}

	switch r.Kind {
	case ruleKindConditional:
		payload, ok, err := subMessage(m, "condition")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "conditional rule %s has no condition payload", r.ID)
		}
		r.Condition, err = convertConditionRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindElementLayout:
		payload, ok, err := subMessage(m, "element_layout")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "element-layout rule %s has no payload", r.ID)
		}
		r.ElementLayout, err = convertElementLayoutRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindPlacement:
		payload, ok, err := subMessage(m, "placement")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "placement rule %s has no payload", r.ID)
		}
		r.Placement, err = convertPlacementRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindLengthWidth:
		payload, ok, err := subMessage(m, "length_width")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "length-width rule %s has no payload", r.ID)
		}
		r.LengthWidth, err = convertLengthWidthRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindAlternateIEI:
		payload, ok, err := subMessage(m, "alternate_iei")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "alternate-iei rule %s has no payload", r.ID)
		}
		r.AlternateIEI, err = convertAlternateIEIRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindCount:
		payload, ok, err := subMessage(m, "count")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "count rule %s has no payload", r.ID)
		}
		r.Count, err = convertCountRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindLengthDerivation:
		payload, ok, err := subMessage(m, "length_derivation")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "length-derivation rule %s has no payload", r.ID)
		}
		r.LengthDeriv, err = convertLengthDerivationRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindConsistency:
		payload, ok, err := subMessage(m, "consistency")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "consistency rule %s has no payload", r.ID)
		}
		r.Consistency, err = convertConsistencyRule(payload)
		if err != nil {
			return nil, err
		}
	case ruleKindDelegatedStructure:
		payload, ok, err := subMessage(m, "delegated")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "delegated-structure rule %s has no payload", r.ID)
		}
		r.Delegated, err = convertDelegatedRule(payload)
		if err != nil {
			return nil, err
		}
	default:
		return nil, newError(ErrInvalidDescriptor, "rule %s declares unknown kind %d", r.ID, r.Kind)
	}
	return &r, nil
}

func convertConditionRule(m protoreflect.Message) (*ConditionRule, error) {
	out := &ConditionRule{}
	var err error
	if out.ContextDescription, err = optString(m, "context_description"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "bindings")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var b ConditionBinding
		fieldMsg, ok, err := subMessage(item, "field")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "condition binding has no field reference")
		}
		if b.Field, err = fieldRef(fieldMsg); err != nil {
			return nil, err
		}
		if b.Scope, err = getEnum(item, "scope"); err != nil {
			return nil, err
		}
		exprMsg, ok, err := subMessage(item, "expression")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "condition binding has no expression")
		}
		if b.Expr, err = convertConditionExpr(exprMsg); err != nil {
			return nil, err
		}
		out.Bindings = append(out.Bindings, b)
	}
	return out, nil
}

func convertConditionExpr(m protoreflect.Message) (*ConditionExpr, error) {
	out := &ConditionExpr{}
	oneof := m.Descriptor().Oneofs().ByName("node")
	if oneof == nil {
		return nil, newError(ErrInvalidDescriptor, "condition expression has no node oneof")
	}
	selected := m.WhichOneof(oneof)
	if selected == nil {
		return nil, newError(ErrInvalidDescriptor, "condition expression has no selected node")
	}
	value := m.Get(selected)
	switch selected.Name() {
	case "operand":
		op := value.Message()
		var err error
		if out.Operand == nil {
			out.Operand = &ConditionOperand{}
		}
		if out.Operand.Kind, err = getEnum(op, "kind"); err != nil {
			return nil, err
		}
		if out.Operand.Operator, err = getEnum(op, "operator"); err != nil {
			return nil, err
		}
		if out.Operand.ContextKey, err = getString(op, "context_key"); err != nil {
			return nil, err
		}
		fieldMsg, ok, err := subMessage(op, "field")
		if err != nil {
			return nil, err
		}
		if ok {
			if out.Operand.Field, err = fieldRef(fieldMsg); err != nil {
				return nil, err
			}
		}
		if out.Operand.Integers, err = repeatedInt64(op, "integer_values"); err != nil {
			return nil, err
		}
		if out.Operand.EnumValues, err = repeatedString(op, "enum_values"); err != nil {
			return nil, err
		}
		directions, err := repeatedUint32Check(op, "directions")
		if err != nil {
			return nil, err
		}
		for _, d := range directions {
			out.Operand.Directions = append(out.Operand.Directions, int32(d))
		}
	case "all_of":
		operands, err := nestedExpressions(value.Message(), "operands")
		if err != nil {
			return nil, err
		}
		out.AllOf = operands
	case "any_of":
		operands, err := nestedExpressions(value.Message(), "operands")
		if err != nil {
			return nil, err
		}
		out.AnyOf = operands
	case "not":
		nested, err := convertConditionExpr(value.Message())
		if err != nil {
			return nil, err
		}
		out.Not = nested
	default:
		return nil, newError(ErrInvalidDescriptor, "unknown condition expression node %q", selected.Name())
	}
	return out, nil
}

func nestedExpressions(m protoreflect.Message, name string) ([]*ConditionExpr, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]*ConditionExpr, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		nested, err := convertConditionExpr(list.Get(i).Message())
		if err != nil {
			return nil, err
		}
		out = append(out, nested)
	}
	return out, nil
}

func repeatedUint32Check(m protoreflect.Message, name string) ([]uint32, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]uint32, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		out = append(out, uint32(list.Get(i).Enum()))
	}
	return out, nil
}

func convertElementLayoutRule(m protoreflect.Message) (*ElementLayoutRule, error) {
	out := &ElementLayoutRule{}
	var err error
	if out.ElementMessage, err = getString(m, "element_message"); err != nil {
		return nil, err
	}
	if out.Steps, err = convertLayoutSteps(m, "steps"); err != nil {
		return nil, err
	}
	return out, nil
}

func convertLayoutSteps(m protoreflect.Message, name string) ([]LayoutStep, error) {
	fd, err := lookupMsgField(m, name)
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	out := make([]LayoutStep, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		step, err := convertLayoutStep(list.Get(i).Message())
		if err != nil {
			return nil, err
		}
		out = append(out, step)
	}
	return out, nil
}

func convertLayoutStep(m protoreflect.Message) (LayoutStep, error) {
	var s LayoutStep
	var err error
	if s.ID, err = getString(m, "id"); err != nil {
		return s, err
	}
	if s.Kind, err = getEnum(m, "kind"); err != nil {
		return s, err
	}
	// NasLayoutStep.field and the *_rule_id strings are plain proto3 strings
	// without explicit presence; they are read with getString, not optString.
	if s.Field, err = getString(m, "field"); err != nil {
		return s, err
	}
	if s.Octets, err = getUint32(m, "octets"); err != nil {
		return s, err
	}
	if s.LengthWidth, err = getEnum(m, "length_width"); err != nil {
		return s, err
	}
	if s.LengthDerivationRuleID, err = getString(m, "length_derivation_rule_id"); err != nil {
		return s, err
	}
	if s.ElementLayoutRuleID, err = getString(m, "element_layout_rule_id"); err != nil {
		return s, err
	}
	if s.CountRuleID, err = getString(m, "count_rule_id"); err != nil {
		return s, err
	}
	if s.ConditionRuleID, err = getString(m, "condition_rule_id"); err != nil {
		return s, err
	}
	if s.Termination, err = getEnum(m, "termination"); err != nil {
		return s, err
	}
	if s.TerminatorValues, err = repeatedUint32(m, "terminator_values"); err != nil {
		return s, err
	}
	if s.TerminatorWidthOctets, err = getUint32(m, "terminator_width_octets"); err != nil {
		return s, err
	}
	if s.LengthFromField, err = optString(m, "length_from_field"); err != nil {
		return s, err
	}
	if s.DelegationRuleID, err = optString(m, "delegation_rule_id"); err != nil {
		return s, err
	}
	shares, err := optBool(m, "shares_discriminator_octet")
	if err != nil {
		return s, err
	}
	s.SharesDiscriminatorOctet = shares
	if s.Steps, err = convertLayoutSteps(m, "steps"); err != nil {
		return s, err
	}
	return s, nil
}

func convertPlacementRule(m protoreflect.Message) (*PlacementRule, error) {
	out := &PlacementRule{}
	var err error
	if out.Kind, err = getEnum(m, "kind"); err != nil {
		return nil, err
	}
	if out.AfterBlock, err = getString(m, "after_block"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "segments")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var seg PlacementSegment
		if seg.Segment, err = getUint32(item, "segment"); err != nil {
			return nil, err
		}
		if seg.SharesOctetWithPrevious, err = getBool(item, "shares_octet_with_previous"); err != nil {
			return nil, err
		}
		fieldsFD, err := lookupMsgField(item, "fields")
		if err != nil {
			return nil, err
		}
		fieldsList := item.Get(fieldsFD).List()
		for j := 0; j < fieldsList.Len(); j++ {
			ref, err := fieldRef(fieldsList.Get(j).Message())
			if err != nil {
				return nil, err
			}
			seg.Fields = append(seg.Fields, ref)
		}
		out.Segments = append(out.Segments, seg)
	}
	return out, nil
}

func convertLengthWidthRule(m protoreflect.Message) (*LengthWidthRule, error) {
	out := &LengthWidthRule{}
	var err error
	if out.DefaultWidth, err = getEnum(m, "default_width"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "cases")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var c LengthWidthCase
		if c.DiscriminatorField, err = getString(item, "discriminator_field"); err != nil {
			return nil, err
		}
		if c.WhenValue, err = getUint32(item, "when_value"); err != nil {
			return nil, err
		}
		if c.Width, err = getEnum(item, "width"); err != nil {
			return nil, err
		}
		if c.Direction, err = getEnum(item, "direction"); err != nil {
			return nil, err
		}
		out.Cases = append(out.Cases, c)
	}
	return out, nil
}

func convertAlternateIEIRule(m protoreflect.Message) (*AlternateIEIRule, error) {
	out := &AlternateIEIRule{}
	var err error
	out.PrimaryIEI, err = getUint32(m, "primary_iei")
	if err != nil {
		return nil, err
	}
	out.AlternateIEI, err = getUint32(m, "alternate_iei")
	if err != nil {
		return nil, err
	}
	out.IEIWidthBits, err = getUint32(m, "iei_width_bits")
	if err != nil {
		return nil, err
	}
	out.MessageTypeCode, err = getUint32(m, "message_type_code")
	if err != nil {
		return nil, err
	}
	out.MessageName, err = getString(m, "message_name")
	if err != nil {
		return nil, err
	}
	return out, nil
}

func convertCountRule(m protoreflect.Message) (*CountRule, error) {
	out := &CountRule{}
	var err error
	cf, ok, err := subMessage(m, "count_field")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "count rule has no count_field")
	}
	out.CountField, err = fieldRef(cf)
	if err != nil {
		return nil, err
	}
	lf, ok, err := subMessage(m, "list_field")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "count rule has no list_field")
	}
	out.ListField, err = fieldRef(lf)
	if err != nil {
		return nil, err
	}
	if out.DefaultSource, err = getEnum(m, "default_source"); err != nil {
		return nil, err
	}
	if out.DefaultConstant, err = getUint32(m, "default_constant"); err != nil {
		return nil, err
	}
	df, ok, err := subMessage(m, "discriminator_field")
	if err != nil {
		return nil, err
	}
	if ok {
		ref, err := fieldRef(df)
		if err != nil {
			return nil, err
		}
		out.DiscriminatorField = &ref
	}
	if out.MinCount, err = getUint32(m, "min_count"); err != nil {
		return nil, err
	}
	if out.MaxCount, err = getUint32(m, "max_count"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "cases")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var c CountCase
		if c.WhenValues, err = repeatedInt64(item, "when_value"); err != nil {
			return nil, err
		}
		if c.WhenEnumValues, err = repeatedString(item, "when_enum_value"); err != nil {
			return nil, err
		}
		if c.Source, err = getEnum(item, "source"); err != nil {
			return nil, err
		}
		if c.Constant, err = getUint32(item, "constant"); err != nil {
			return nil, err
		}
		caseList, ok, err := subMessage(item, "list_field")
		if err != nil {
			return nil, err
		}
		if ok {
			ref, err := fieldRef(caseList)
			if err != nil {
				return nil, err
			}
			c.ListField = &ref
		}
		out.Cases = append(out.Cases, c)
	}
	return out, nil
}

func convertLengthDerivationRule(m protoreflect.Message) (*LengthDerivationRule, error) {
	out := &LengthDerivationRule{}
	var err error
	lf, ok, err := subMessage(m, "length_field")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, newError(ErrInvalidDescriptor, "length-derivation rule has no length_field")
	}
	out.LengthField, err = fieldRef(lf)
	if err != nil {
		return nil, err
	}
	if out.DefaultMeasure, err = getEnum(m, "default_measure"); err != nil {
		return nil, err
	}
	mf, ok, err := subMessage(m, "measured_field")
	if err != nil {
		return nil, err
	}
	if ok {
		ref, err := fieldRef(mf)
		if err != nil {
			return nil, err
		}
		out.MeasuredField = &ref
	}
	df, ok, err := subMessage(m, "discriminator_field")
	if err != nil {
		return nil, err
	}
	if ok {
		ref, err := fieldRef(df)
		if err != nil {
			return nil, err
		}
		out.DiscriminatorField = &ref
	}
	if out.LengthWidthRuleID, err = optString(m, "length_width_rule_id"); err != nil {
		return nil, err
	}
	if out.IncludesLengthFieldItself, err = getBool(m, "includes_length_field_itself"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "cases")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		item := list.Get(i).Message()
		var c LengthDerivationCase
		if c.DiscriminatorField, err = getString(item, "discriminator_field"); err != nil {
			return nil, err
		}
		if c.WhenValues, err = repeatedInt64(item, "when_value"); err != nil {
			return nil, err
		}
		if c.WhenEnumValues, err = repeatedString(item, "when_enum_value"); err != nil {
			return nil, err
		}
		if c.Measure, err = getEnum(item, "measure"); err != nil {
			return nil, err
		}
		if c.ConstantOctets, err = getUint32(item, "constant_octets"); err != nil {
			return nil, err
		}
		out.Cases = append(out.Cases, c)
	}
	return out, nil
}

func convertConsistencyRule(m protoreflect.Message) (*ConsistencyRule, error) {
	out := &ConsistencyRule{}
	var err error
	if out.Kind, err = getEnum(m, "kind"); err != nil {
		return nil, err
	}
	fd, err := lookupMsgField(m, "fields")
	if err != nil {
		return nil, err
	}
	list := m.Get(fd).List()
	for i := 0; i < list.Len(); i++ {
		ref, err := fieldRef(list.Get(i).Message())
		if err != nil {
			return nil, err
		}
		out.Fields = append(out.Fields, ref)
	}
	pairing, ok, err := subMessage(m, "sequence_pairing")
	if err != nil {
		return nil, err
	}
	if ok {
		sp := &SequencePairing{}
		lf, ok, err := subMessage(pairing, "list_field")
		if err != nil {
			return nil, err
		}
		if ok {
			sp.ListField, err = fieldRef(lf)
			if err != nil {
				return nil, err
			}
		}
		if sp.DiscriminatorField, err = getString(pairing, "discriminator_field"); err != nil {
			return nil, err
		}
		if sp.FirstValues, err = repeatedInt64(pairing, "first_values"); err != nil {
			return nil, err
		}
		if sp.SecondValues, err = repeatedInt64(pairing, "second_values"); err != nil {
			return nil, err
		}
		if sp.OneToOne, err = getBool(pairing, "one_to_one"); err != nil {
			return nil, err
		}
		if sp.Adjacent, err = getBool(pairing, "adjacent"); err != nil {
			return nil, err
		}
		out.SequencePairing = sp
	}
	return out, nil
}

func convertDelegatedRule(m protoreflect.Message) (*DelegatedRule, error) {
	out := &DelegatedRule{}
	var err error
	if out.Specification, err = getString(m, "specification"); err != nil {
		return nil, err
	}
	if out.Clause, err = getString(m, "clause"); err != nil {
		return nil, err
	}
	if out.Table, err = optString(m, "table"); err != nil {
		return nil, err
	}
	if out.Boundary, err = getEnum(m, "boundary"); err != nil {
		return nil, err
	}
	if out.FixedOctets, err = getUint32(m, "fixed_octets"); err != nil {
		return nil, err
	}
	if out.VariantOctets, err = repeatedUint32(m, "variant_octets"); err != nil {
		return nil, err
	}
	if out.ValueDomainDelegated, err = getBool(m, "value_domain_delegated"); err != nil {
		return nil, err
	}
	if out.BoundaryKnown, err = getBool(m, "boundary_known"); err != nil {
		return nil, err
	}
	if out.BoundarySpecRef, err = optString(m, "boundary_spec_ref"); err != nil {
		return nil, err
	}
	if out.Note, err = optString(m, "note"); err != nil {
		return nil, err
	}
	return out, nil
}

// describeRuleKind renders a stable rule-kind name for diagnostics.
func describeRuleKind(kind int32) string {
	switch kind {
	case ruleKindConditional:
		return "conditional"
	case ruleKindElementLayout:
		return "element-layout"
	case ruleKindPlacement:
		return "placement"
	case ruleKindLengthWidth:
		return "length-width"
	case ruleKindAlternateIEI:
		return "alternate-iei"
	case ruleKindCount:
		return "count"
	case ruleKindLengthDerivation:
		return "length-derivation"
	case ruleKindConsistency:
		return "consistency"
	case ruleKindDelegatedStructure:
		return "delegated-structure"
	}
	return fmt.Sprintf("unknown(%d)", kind)
}
