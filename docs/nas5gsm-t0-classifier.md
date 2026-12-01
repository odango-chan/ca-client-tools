# T0 5GSM message-type discriminator

Status: implemented on the T0 branch; merged/published version not yet assigned
Tracking: [ca-client-tools#44](https://github.com/odango-chan/ca-client-tools/issues/44)
Consumer: `ca-openamsm-plugin` SR-009 AC-009-04

This is a library-level pre-selection helper only. It is **not** an Agent Tool,
Capability, Provider Callable or full NAS decoder. The T2 `0xD1` release-request
Codec READ remains a separate Interface Package concern (SR-026).

## Import and API

```go
import "github.com/odango-chan/ca-client-tools/protocol/nas5gsm"

func ClassifyMessageType(n1 []byte) (uint8, error)
```

Supported discriminator constants (already published in the package):

```go
const (
    MessageTypePDUSessionModificationRequest = 0xc9
    MessageTypePDUSessionReleaseRequest      = 0xd1
    MessageTypePDUSessionReleaseComplete     = 0xd4
)
```

The 5GSM extended protocol discriminator constant is
`nas5gsm.ExtendedProtocolDiscriminator5GSM` (`0x2e`).

The returned `uint8` is the value of the input octet 3. Callers select which
supported type their event path accepts; the classifier does not.

## Input contract

1. `n1` must contain at least four octets.
2. `n1[0]` must equal `0x2e`.
3. Only `n1[3]` is read as the message type.
4. Supported message types are `0xC9`, `0xD1` and `0xD4`.
5. Short input and a wrong EPD return an error wrapping `ErrMalformed`.
6. Any other message type returns an error wrapping `ErrUnsupported`.
7. The function does not mutate, copy or retain `n1`.
8. It does not decode NAS IEs, produce business fields, call Owner/Provider or
   cause any mutation.

Both error sentinels are compatible with `errors.Is`:

```go
if _, err := nas5gsm.ClassifyMessageType(n1); errors.Is(err, nas5gsm.ErrMalformed) {
    // short input or wrong EPD
}
```

Error text is diagnostic only. Callers must use `errors.Is` and must not parse
the error string.

The function is not a substitute for retaining the original N1 bytes. Host
ingress must keep the exact bytes; the discriminator is a normalized pre-check.

## Verification

```powershell
go test ./protocol/nas5gsm -run ClassifyMessageType -count=1 -v
go test ./... -count=1
go vet ./...
```

Covered cases:

- lengths 0, 1, 2 and 3 octets (`ErrMalformed`);
- normal `0xC9`, `0xD1`, `0xD4` vectors;
- `0xD4` remains identifiable even where a downstream T2 operation rejects it;
- wrong EPD values (`ErrMalformed`, not `ErrUnsupported`);
- unknown/unsupported message types, including `0xC1` (`ErrUnsupported`);
- trailing IE octets do not affect the discriminator;
- input bytes are unchanged;
- the returned value does not alias the input buffer;
- `errors.Is` distinguishes the two sentinel classes.

Linux and Windows `go test` must both pass before the API is merged or pinned.

## Version pin

Target module release: **`v1.3.0`** (Owner decision on #44), after merge and
the required Linux/Windows CI.

Interim pin after merge, before the release exists: use the merged commit or
its Go module pseudo-version. Do not pin an unmerged PR branch.

Verification only: the candidate code commit
`1dbeee53c888012ef3448800daf04eddbc43f675` was imported in a scratch module as
pseudo-version `v1.2.1-0.20261130033715-1dbeee53c888`; the program returned
`209` for `2e 05 01 d1`. That candidate is not the production pin until the
commit is merged. `v1.2.0` predates this API.

The exact import path and API above are the complete symbol contract;
consumers do not need to guess private symbols or a pseudo-package.