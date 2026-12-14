package nasengine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

// PinnedDescriptorSHA256 is the SHA-256 of the canonical FileDescriptorSet this
// Phase B engine was validated against (ca-schemas PR #41 content head
// 2d31ebdfc7157f27525d50dbc388474c32918e53, the P1 follow-up correction based on
// PR #40 head ca77838eec86ca7e130afec888aa9285a4ed7be6, schema 2.1.0, rule
// registry 4).
//
// The value is a provenance pin, not a protocol model. It is stored as a
// side-car value exactly like the ca-schemas identity record: the descriptor set
// never contains its own digest.
const PinnedDescriptorSHA256 = "fc032a71e96dab7a2268b8d28cce2550d2c0da20561e97d7df7994ea520461fa"

// PinnedSchemaVersion is the schema version understood by this engine build.
const PinnedSchemaVersion = "2.1.0"

// PinnedRulesRegistryVersion is the embedded rule registry version understood by
// this engine build. A different version is rejected instead of interpreted.
const PinnedRulesRegistryVersion uint32 = 4

// LoadOptions controls descriptor loading and schema identity verification.
// Zero values select the pinned Phase B identity.
type LoadOptions struct {
	// ExpectedSHA256 is the expected hex SHA-256 of the descriptor set bytes.
	// Empty selects PinnedDescriptorSHA256.
	ExpectedSHA256 string
	// SupportedSchemaVersions is the accepted schema version set. Empty selects
	// {PinnedSchemaVersion}.
	SupportedSchemaVersions []string
	// SupportedRegistryVersions is the accepted embedded registry version set.
	// Empty selects {PinnedRulesRegistryVersion}.
	SupportedRegistryVersions []uint32
}

// Schema is a loaded, validated NAS schema. It is immutable after loading and
// safe for concurrent Decode/Encode calls.
type Schema struct {
	raw             []byte
	sha256          string
	files           *protoregistry.Files
	filesMeta       map[string]*FileMeta
	spec            string
	schemaVersion   string
	registryVersion uint32

	exts extSet

	rules     map[string]*Rule
	messages  map[protoreflect.FullName]*MessageType
	epdGroups map[uint32]*epdGroup
	ieMeta    map[protoreflect.FullName]*IEMeta
	wireMeta  map[protoreflect.FullName]*WireMeta

	ieRuleCache map[protoreflect.FullName][]*Rule

	// fieldsByMessage is the derived field metadata plan for every message in
	// the descriptor set (NAS messages, IE value structures and nested element
	// messages). It is a cache derived from the DescriptorSet.
	fieldsByMessage map[protoreflect.FullName][]*Field
	fieldByName     map[protoreflect.FullName]map[protoreflect.Name]*Field
}

type extSet struct {
	file    protoreflect.ExtensionDescriptor
	message protoreflect.ExtensionDescriptor
	ie      protoreflect.ExtensionDescriptor
	wire    protoreflect.ExtensionDescriptor
	field   protoreflect.ExtensionDescriptor
}

// MessageType is one NAS message descriptor with its decoded metadata.
type MessageType struct {
	Desc        protoreflect.MessageDescriptor
	Meta        MessageMeta
	Wire        *WireMeta
	Fields      []*Field
	Header      []*Field
	Optional    []*Field
	FieldByName map[protoreflect.Name]*Field
	Selector    *Field
	// SelectorOffset is the octet offset of the message-type selector inside
	// the plain NAS header.
	SelectorOffset int
}

type epdGroup struct {
	epd            uint32
	selectorOffset int
	selectorWidth  int
	messages       map[uint32]*MessageType
}

// Load parses and validates the FileDescriptorSet bytes and returns the derived
// execution schema. The returned Schema contains an internal execution cache
// derived entirely from the DescriptorSet; it is not an authored model.
func Load(descriptorSet []byte, opts LoadOptions) (*Schema, error) {
	if len(descriptorSet) == 0 {
		return nil, newError(ErrInvalidDescriptor, "empty FileDescriptorSet")
	}
	sum := sha256.Sum256(descriptorSet)
	digest := hex.EncodeToString(sum[:])
	expected := opts.ExpectedSHA256
	if expected == "" {
		expected = PinnedDescriptorSHA256
	}
	if !strings.EqualFold(expected, digest) {
		return nil, newError(ErrDescriptorDigestMismatch, "descriptor SHA-256 is %s, expected %s", digest, expected)
	}

	fds := &descriptorpb.FileDescriptorSet{}
	if err := proto.Unmarshal(descriptorSet, fds); err != nil {
		return nil, newError(ErrInvalidDescriptor, "cannot unmarshal FileDescriptorSet: %v", err)
	}
	files, err := protodesc.NewFiles(fds)
	if err != nil {
		return nil, newError(ErrInvalidDescriptor, "cannot build proto registry: %v", err)
	}

	s := &Schema{
		raw:             descriptorSet,
		sha256:          digest,
		files:           files,
		filesMeta:       map[string]*FileMeta{},
		rules:           map[string]*Rule{},
		messages:        map[protoreflect.FullName]*MessageType{},
		epdGroups:       map[uint32]*epdGroup{},
		ieMeta:          map[protoreflect.FullName]*IEMeta{},
		wireMeta:        map[protoreflect.FullName]*WireMeta{},
		ieRuleCache:     map[protoreflect.FullName][]*Rule{},
		fieldsByMessage: map[protoreflect.FullName][]*Field{},
		fieldByName:     map[protoreflect.FullName]map[protoreflect.Name]*Field{},
	}

	if err := s.resolveExtensions(); err != nil {
		return nil, err
	}
	if err := s.loadFileMetadata(opts); err != nil {
		return nil, err
	}
	if err := s.loadRuleRegistry(); err != nil {
		return nil, err
	}
	if err := s.scanDescriptors(); err != nil {
		return nil, err
	}
	if err := s.buildMessages(); err != nil {
		return nil, err
	}
	return s, nil
}

// DescriptorSHA256 returns the verified SHA-256 of the loaded descriptor set.
func (s *Schema) DescriptorSHA256() string { return s.sha256 }

// SchemaVersion returns the schema version declared by the descriptor set.
func (s *Schema) SchemaVersion() string { return s.schemaVersion }

// RulesRegistryVersion returns the embedded rule registry version.
func (s *Schema) RulesRegistryVersion() uint32 { return s.registryVersion }

// Specification returns the pinned normative specification string.
func (s *Schema) Specification() string { return s.spec }

// Messages returns the indexed NAS message types keyed by their ProtoBuf full
// name. The returned map must not be modified.
func (s *Schema) Messages() map[protoreflect.FullName]*MessageType { return s.messages }

// MessageByFullName resolves a NAS message type from a ProtoBuf message
// descriptor full name.
func (s *Schema) MessageByFullName(name protoreflect.FullName) (*MessageType, bool) {
	mt, ok := s.messages[name]
	return mt, ok
}

// Rule returns one rule by id.
func (s *Schema) Rule(id string) (*Rule, bool) {
	r, ok := s.rules[id]
	return r, ok
}

// allFiles returns the descriptor files of the set in a stable order.
func (s *Schema) allFiles() []protoreflect.FileDescriptor {
	var files []protoreflect.FileDescriptor
	s.files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		files = append(files, fd)
		return true
	})
	return files
}

func (s *Schema) resolveExtensions() error {
	find := func(name string) (protoreflect.ExtensionDescriptor, error) {
		d, err := s.files.FindDescriptorByName(protoreflect.FullName(name))
		if err != nil {
			return nil, newError(ErrInvalidDescriptor, "required NAS option %q is not present: %v", name, err)
		}
		ext, ok := d.(protoreflect.ExtensionDescriptor)
		if !ok {
			return nil, newError(ErrInvalidDescriptor, "%q is not a proto extension", name)
		}
		return ext, nil
	}
	var err error
	if s.exts.file, err = find("ca.protocol.nas.v1.nas_file"); err != nil {
		return err
	}
	if s.exts.message, err = find("ca.protocol.nas.v1.nas_message"); err != nil {
		return err
	}
	if s.exts.ie, err = find("ca.protocol.nas.v1.nas_ie"); err != nil {
		return err
	}
	if s.exts.wire, err = find("ca.protocol.nas.v1.nas_wire"); err != nil {
		return err
	}
	if s.exts.field, err = find("ca.protocol.nas.v1.nas"); err != nil {
		return err
	}
	return nil
}

func (s *Schema) loadFileMetadata(opts LoadOptions) error {
	var schemaVersions []string
	var registryVersions []uint32
	identities := map[string]bool{}
	for _, fd := range s.allFiles() {
		meta, ok, err := decodeOption(fd.Options(), s.exts.file)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		fm, err := convertFileMeta(meta)
		if err != nil {
			return err
		}
		s.filesMeta[fd.Path()] = &fm
		schemaVersions = append(schemaVersions, fm.SchemaVersion)
		// Only the file that carries the embedded rule registry declares the
		// registry version; other schema files leave it unset.
		if fm.RulesRegistryVersion != 0 || fm.RuleCount != 0 {
			registryVersions = append(registryVersions, fm.RulesRegistryVersion)
		}
		if fm.SchemaIdentity != "" {
			if identities[fm.SchemaIdentity] {
				return newError(ErrInvalidDescriptor, "duplicate schema identity %q", fm.SchemaIdentity)
			}
			identities[fm.SchemaIdentity] = true
		}
		if s.spec == "" {
			s.spec = fm.Specification
		}
	}
	if len(schemaVersions) == 0 {
		return newError(ErrInvalidDescriptor, "descriptor set declares no CA NAS schema file option")
	}
	for _, v := range schemaVersions {
		if v != schemaVersions[0] {
			return newError(ErrInvalidDescriptor, "schema files declare inconsistent schema versions: %v", schemaVersions)
		}
	}
	for _, v := range registryVersions {
		if v != registryVersions[0] {
			return newError(ErrInvalidDescriptor, "schema files declare inconsistent rule registry versions: %v", registryVersions)
		}
	}
	if len(registryVersions) == 0 {
		return newError(ErrInvalidDescriptor, "descriptor set declares no embedded rule registry version")
	}
	s.schemaVersion = schemaVersions[0]
	s.registryVersion = registryVersions[0]

	acceptedSchemas := opts.SupportedSchemaVersions
	if len(acceptedSchemas) == 0 {
		acceptedSchemas = []string{PinnedSchemaVersion}
	}
	acceptedRegistry := opts.SupportedRegistryVersions
	if len(acceptedRegistry) == 0 {
		acceptedRegistry = []uint32{PinnedRulesRegistryVersion}
	}
	if !containsString(acceptedSchemas, s.schemaVersion) {
		return &Error{Code: ErrUnsupportedSchemaVersion, Offset: -1,
			Message: fmt.Sprintf("schema version %q is not supported by this engine build (supported %v)", s.schemaVersion, acceptedSchemas)}
	}
	if !containsUint32(acceptedRegistry, s.registryVersion) {
		return &Error{Code: ErrUnsupportedRegistryVersion, Offset: -1,
			Message: fmt.Sprintf("rule registry version %d is not supported by this engine build (supported %v)", s.registryVersion, acceptedRegistry)}
	}
	return nil
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func containsUint32(values []uint32, want uint32) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func (s *Schema) loadRuleRegistry() error {
	// The registry travels in the file option of the schema files; locate the
	// file(s) that carry rules rather than relying on a hard-coded path.
	decoded := 0
	for path := range s.filesMeta {
		fd, err := s.files.FindFileByPath(path)
		if err != nil {
			return newError(ErrInvalidDescriptor, "cannot resolve file %q: %v", path, err)
		}
		meta, ok, err := decodeOption(fd.Options(), s.exts.file)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		rulesFD, err := lookupMsgField(meta, "rules")
		if err != nil {
			return err
		}
		list := meta.Get(rulesFD).List()
		for i := 0; i < list.Len(); i++ {
			rule, err := convertRule(list.Get(i).Message())
			if err != nil {
				return err
			}
			if rule.ID == "" {
				return newError(ErrInvalidDescriptor, "rule registry contains an empty rule id")
			}
			if _, exists := s.rules[rule.ID]; exists {
				return newError(ErrInvalidDescriptor, "duplicate rule id %q", rule.ID)
			}
			s.rules[rule.ID] = rule
			decoded++
		}
	}
	if decoded == 0 {
		return newError(ErrInvalidDescriptor, "embedded rule registry is empty")
	}
	for _, fm := range s.filesMeta {
		if fm.RuleCount != 0 && fm.RuleCount != decoded {
			return newError(ErrInvalidDescriptor, "declared rule count %d differs from decoded registry %d", fm.RuleCount, decoded)
		}
	}
	return nil
}

func (s *Schema) scanDescriptors() error {
	var walk func(msgs protoreflect.MessageDescriptors) error
	walk = func(msgs protoreflect.MessageDescriptors) error {
		for i := 0; i < msgs.Len(); i++ {
			md := msgs.Get(i)
			if md.Options() != nil {
				if meta, ok, err := decodeOption(md.Options(), s.exts.ie); err != nil {
					return err
				} else if ok {
					im, err := convertIEMeta(meta)
					if err != nil {
						return err
					}
					copied := im
					s.ieMeta[md.FullName()] = &copied
				}
				if meta, ok, err := decodeOption(md.Options(), s.exts.wire); err != nil {
					return err
				} else if ok {
					wm, err := convertWireMeta(meta)
					if err != nil {
						return err
					}
					copied := wm
					s.wireMeta[md.FullName()] = &copied
				}
			}
			if err := s.buildFieldPlan(md); err != nil {
				return err
			}
			if md.Messages().Len() > 0 {
				if err := walk(md.Messages()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, fd := range s.allFiles() {
		if err := walk(fd.Messages()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) buildMessages() error {
	var walk func(msgs protoreflect.MessageDescriptors) error
	walk = func(msgs protoreflect.MessageDescriptors) error {
		for i := 0; i < msgs.Len(); i++ {
			md := msgs.Get(i)
			meta, ok, err := decodeOption(md.Options(), s.exts.message)
			if err != nil {
				return err
			}
			if ok {
				mm, err := convertMessageMeta(meta)
				if err != nil {
					return err
				}
				mt, err := s.buildMessageType(md, mm)
				if err != nil {
					return err
				}
				if _, exists := s.messages[md.FullName()]; exists {
					return newError(ErrInvalidDescriptor, "duplicate NAS message %s", md.FullName())
				}
				s.messages[md.FullName()] = mt
			}
			if err := s.buildFieldPlan(md); err != nil {
				return err
			}
			if md.Messages().Len() > 0 {
				if err := walk(md.Messages()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, fd := range s.allFiles() {
		if err := walk(fd.Messages()); err != nil {
			return err
		}
	}
	return nil
}
