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

Target module release: `v1.3.0`, after merge and required Linux/Windows CI.
Interim pin after merge: the merged commit or its Go module pseudo-version.
Do not pin an unmerged PR branch.

The candidate commit `1dbeee53c888012ef3448800daf04eddbc43f675`
(pseudo-version `v1.2.1-0.20261130033715-1dbeee53c888`) was used only to verify
the external import in a scratch module. `v1.2.0` predates
`ClassifyMessageType` and must not be used.

The full contract (constants, error classes and non-goals) is in
[docs/nas5gsm-t0-classifier.md](../../docs/nas5gsm-t0-classifier.md).

## Run

```powershell
go run ./examples/t0-classifier
```