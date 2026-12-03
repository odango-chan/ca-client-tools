package codec

// Protocol-family identities fixed by the Provider 3.0.0 public Codec closure.
//
// The NAS 5GSM family covers the twelve PDU Session lifecycle message types;
// the N2 SM Transfer family covers the six PDU Session Resource transfer roots.
// Both families are decoded in this package from the pinned Free5GC modules and
// share one closed result vocabulary. The legacy D1-only API in nas.go /
// status.go is preserved unchanged for callers that still migrate.
const (
	FamilyNAS = "NAS_5GSM"
	FamilyN2  = "NGAP_N2_SM_TRANSFER"
)

// NAS 5GSM message type names fixed by the family-level Output Schema. The
// three legacy names used by the D1 Output Schema are reused unchanged.
const (
	NASMessageTypeEstablishmentRequest  = "PDU_SESSION_ESTABLISHMENT_REQUEST"
	NASMessageTypeEstablishmentAccept   = "PDU_SESSION_ESTABLISHMENT_ACCEPT"
	NASMessageTypeEstablishmentReject   = "PDU_SESSION_ESTABLISHMENT_REJECT"
	NASMessageTypeModificationRequest   = "PDU_SESSION_MODIFICATION_REQUEST"
	NASMessageTypeModificationReject    = "PDU_SESSION_MODIFICATION_REJECT"
	NASMessageTypeModificationCommand   = "PDU_SESSION_MODIFICATION_COMMAND"
	NASMessageTypeModificationComplete  = "PDU_SESSION_MODIFICATION_COMPLETE"
	NASMessageTypeModificationCmdReject = "PDU_SESSION_MODIFICATION_COMMAND_REJECT"
	NASMessageTypeReleaseRequest        = MessageTypeReleaseRequest
	NASMessageTypeReleaseReject         = "PDU_SESSION_RELEASE_REJECT"
	NASMessageTypeReleaseCommand        = "PDU_SESSION_RELEASE_COMMAND"
	NASMessageTypeReleaseComplete       = MessageTypeReleaseComplete
	NASMessageTypeUnknown               = MessageTypeUnknown
)

// NAS 5GSM message type codes of the PDU Session lifecycle.
const (
	NASMessageCodeEstablishmentRequest  = 0xc1
	NASMessageCodeEstablishmentAccept   = 0xc2
	NASMessageCodeEstablishmentReject   = 0xc3
	NASMessageCodeModificationRequest   = 0xc9
	NASMessageCodeModificationReject    = 0xca
	NASMessageCodeModificationCommand   = 0xcb
	NASMessageCodeModificationComplete  = 0xcc
	NASMessageCodeModificationCmdReject = 0xcd
	NASMessageCodeReleaseRequest        = MessageTypeCodeReleaseRequest
	NASMessageCodeReleaseReject         = 0xd2
	NASMessageCodeReleaseCommand        = 0xd3
	NASMessageCodeReleaseComplete       = MessageTypeCodeReleaseComplete
)

// Direction names are fixed by both family-level Output Schemas.
const (
	DirectionUEToNetwork = "UE_TO_NETWORK"
	DirectionNetworkToUE = "NETWORK_TO_UE"
	DirectionRequest     = "REQUEST"
	DirectionResponse    = "RESPONSE"
)

// Lifecycle names are fixed by both family-level Output Schemas.
const (
	LifecycleCreate  = "CREATE"
	LifecycleModify  = "MODIFY"
	LifecycleRelease = "RELEASE"
)

// N2 SM Transfer roots fixed by the N2 family-level Output Schema.
const (
	N2RootSetupRequest    = "PDUSessionResourceSetupRequestTransfer"
	N2RootSetupResponse   = "PDUSessionResourceSetupResponseTransfer"
	N2RootModifyRequest   = "PDUSessionResourceModifyRequestTransfer"
	N2RootModifyResponse  = "PDUSessionResourceModifyResponseTransfer"
	N2RootReleaseCommand  = "PDUSessionResourceReleaseCommandTransfer"
	N2RootReleaseResponse = "PDUSessionResourceReleaseResponseTransfer"
	N2RootUnknownName     = "UNKNOWN"
)

// N2PrivateArgument is the Host-owned private argument that names the root.
// The root never enters the public Input Schema and is never guessed from the
// APER bytes.
const N2PrivateArgument = "n2_root"

// Family diagnostic codes. They are a superset of the legacy D1 set and are
// closed per family-level Output Schema; the two families accept different
// subsets, validated by CheckNASFamilyOutput / CheckN2FamilyOutput.
const (
	DiagNASUnprojectedIE    = "NAS_UNPROJECTED_IE"
	DiagNASMessageOutOfSet  = "NAS_MESSAGE_OUT_OF_EVIDENCE_SET"
	DiagNASDuplicateIE      = "NAS_DUPLICATE_IEI"
	DiagN2RootUnknown       = "NGAP_ROOT_UNKNOWN"
	DiagN2UnknownIE         = "NGAP_UNKNOWN_IE"
	DiagN2ExtensionPresent  = "NGAP_EXTENSION_PRESENT"
	DiagN2RoundTripMismatch = "NGAP_ROUND_TRIP_MISMATCH"
	DiagN2BitConsumption    = "NGAP_BIT_CONSUMPTION_MISMATCH"
	DiagN2NotQualified      = "NGAP_NOT_QUALIFIED"
	DiagN2ContainerInvalid  = "NGAP_CONTAINER_INVALID"
	DiagN2DuplicateIE       = "NGAP_DUPLICATE_IE"
)

// IEEvidence is one auditable per-IE record. ID is the NAS IEI or the NGAP
// IE ID; Name is the pinned Free5GC Go field identity. Status is one of
// DECODED, UNPROJECTED, UNKNOWN, DUPLICATE, TRUNCATED or EXTENSION.
type IEEvidence struct {
	ID        int    `json:"id,omitempty"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Projected bool   `json:"projected"`
}

// FamilyQualification carries the structural, round-trip and projection
// evidence of one family-level decode. SUCCESS never implies Qualified.
type FamilyQualification struct {
	Complete         bool  `json:"complete"`
	Qualified        bool  `json:"qualified"`
	RawPreserved     bool  `json:"rawPreserved"`
	StructuralParse  bool  `json:"structuralParse"`
	ProjectionValid  bool  `json:"projectionValid"`
	ReencodeEligible bool  `json:"reencodeEligible"`
	ReencodeVerified bool  `json:"reencodeVerified"`
	ExtensionRisk    bool  `json:"extensionRisk"`
	ConsumedBits     int   `json:"consumedBits"`
	TotalBits        int   `json:"totalBits"`
	IEToDo           []int `json:"ieToDo"`
}

func newFamilyQualification(totalBits int) FamilyQualification {
	return FamilyQualification{RawPreserved: true, TotalBits: totalBits, IEToDo: []int{}}
}

// familyDiagnostic builds one closed diagnostic. IEI/offset are optional.
func familyDiagnostic(code, message string) Diagnostic {
	return Diagnostic{Code: code, Message: message}
}

func familyDiagnosticIEI(code, message string, iei, offset int) Diagnostic {
	return Diagnostic{Code: code, Message: message, IEI: &iei, Offset: &offset}
}

// nasMessageProfile is the frozen per-message profile of the family decoder.
// Qualified is only true for message types that carry independent CA evidence;
// upstream decodability alone never qualifies a message.
type nasMessageProfile struct {
	Name      string
	Code      int
	Direction string
	Lifecycle string
	Qualified bool
}

var nasMessageProfiles = map[int]nasMessageProfile{
	NASMessageCodeEstablishmentRequest:  {NASMessageTypeEstablishmentRequest, NASMessageCodeEstablishmentRequest, DirectionUEToNetwork, LifecycleCreate, true},
	NASMessageCodeEstablishmentAccept:   {NASMessageTypeEstablishmentAccept, NASMessageCodeEstablishmentAccept, DirectionNetworkToUE, LifecycleCreate, true},
	NASMessageCodeEstablishmentReject:   {NASMessageTypeEstablishmentReject, NASMessageCodeEstablishmentReject, DirectionNetworkToUE, LifecycleCreate, true},
	NASMessageCodeModificationRequest:   {NASMessageTypeModificationRequest, NASMessageCodeModificationRequest, DirectionUEToNetwork, LifecycleModify, true},
	NASMessageCodeModificationReject:    {NASMessageTypeModificationReject, NASMessageCodeModificationReject, DirectionNetworkToUE, LifecycleModify, false},
	NASMessageCodeModificationCommand:   {NASMessageTypeModificationCommand, NASMessageCodeModificationCommand, DirectionNetworkToUE, LifecycleModify, true},
	NASMessageCodeModificationComplete:  {NASMessageTypeModificationComplete, NASMessageCodeModificationComplete, DirectionUEToNetwork, LifecycleModify, false},
	NASMessageCodeModificationCmdReject: {NASMessageTypeModificationCmdReject, NASMessageCodeModificationCmdReject, DirectionUEToNetwork, LifecycleModify, false},
	NASMessageCodeReleaseRequest:        {NASMessageTypeReleaseRequest, NASMessageCodeReleaseRequest, DirectionUEToNetwork, LifecycleRelease, true},
	NASMessageCodeReleaseReject:         {NASMessageTypeReleaseReject, NASMessageCodeReleaseReject, DirectionNetworkToUE, LifecycleRelease, false},
	NASMessageCodeReleaseCommand:        {NASMessageTypeReleaseCommand, NASMessageCodeReleaseCommand, DirectionNetworkToUE, LifecycleRelease, true},
	NASMessageCodeReleaseComplete:       {NASMessageTypeReleaseComplete, NASMessageCodeReleaseComplete, DirectionUEToNetwork, LifecycleRelease, true},
}
