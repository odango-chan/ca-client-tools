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

Pin the exact module version recorded in
[ca-client-tools#44](https://github.com/odango-chan/ca-client-tools/issues/44)
and the T0 PR. Do not pin a moving branch:

```go
require github.com/odango-chan/ca-client-tools vX.Y.Z
```

The full contract (constants, error classes and non-goals) is in
[docs/nas5gsm-t0-classifier.md](../../docs/nas5gsm-t0-classifier.md).

## Run

```powershell
go run ./examples/t0-classifier
```