# T0 classifier consumer example

This example imports the published T0 pre-selection discriminator:

```go
import "github.com/odango-chan/ca-client-tools/protocol/nas5gsm"

messageType, err := nas5gsm.ClassifyMessageType(n1)
```

`n1` is the original N1/5GSM byte slice. The function returns the message type
of a minimally valid four-octet 5GSM header without mutating or retaining the
input.

## Pin

Verified pin for the T0 code commit:

```go
require github.com/odango-chan/ca-client-tools v1.2.1-0.20261130033715-1dbeee53c888
```

That resolves commit `1dbeee53c888012ef3448800daf04eddbc43f675`. After merge and
release, use the first stable tag containing it. Do not pin a moving branch or
`v1.2.0` (it predates `ClassifyMessageType`).

The full contract (constants, error classes and non-goals) is in
[docs/nas5gsm-t0-classifier.md](../../docs/nas5gsm-t0-classifier.md).

## Run

```powershell
go run ./examples/t0-classifier
```