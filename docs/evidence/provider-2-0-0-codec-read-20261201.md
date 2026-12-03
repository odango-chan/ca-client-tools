# Historical evidence: Provider 2.0.0 D1-only Codec READ (2026-12-01)

> **2026-12-03 status: HISTORICAL / SUPERSEDED.** Provider v2.0.0 was subsequently published on 2026-12-02, but its D1-only Codec public boundary is no longer the target. The D1 implementation and these exact tests remain historical evidence only. The active replacement is ca-client-tools#55 under central ca-agent-next#197: one NAS 5GSM family-level Decode Capability plus one N2 SM Transfer family-level Decode Capability, Provider Interface Package 3.0.0 / 4 Capability↔Callable. No D1-only compatibility export or fallback will be retained.

**Issue:** [ca-client-tools#47](https://github.com/odango-chan/ca-client-tools/issues/47)
([SR-026][T2], first 0xD1 PDU Session Release Request Codec READ slice)

**Status:** IMPLEMENTED CANDIDATE / local gates PASS / formal Provider 2.0.0
Package and Host acceptance **NOT_RUN**.

**Note (2026-12-01, Issue #45):** this record documents the pre-`/2` fixture
shape (`TEST_FIXTURE_ONLY` marker, `--test-fixture-only`, v1alpha1 package).
Current main removes that generator path and emits
`connectionagent.io/interface-package/2`; see
[/2 emission evidence](issue-45-interface-package-2-20261201.md). The NOT_RUN and
non-claim statements below remain accurate.

**Branch:** `feat/issue-47-codec-read-20261201`

**Base:** `30b01a4bb442c1714edf06e8da3fa3d1945a7ee3` (`origin/main` at the
rebase; the Issue's fixed design base is
`7328778524786ab4ce995d3b5de1e156704a8757`)

**Functional head:** `9fc37ec543e76aa1ae5dcef61f1ffbc703c7dbb6`; the evidence
document, its `WORK.md` pointer and the `providerfixture` no-hash channel
migration follow in later commits on the same branch (see the PR for the exact
final head).

## 1. Authorization and fixed design inputs

Issue #47 is CLOSED / SUPERSEDED and remains the historical T2 implementation record; it
explicitly does not reuse #44 (T0) or #45 (Owner Publisher). The design was
re-verified against the merged Next design inputs:

| Input | Expected | Local value |
|---|---|---|
| Codec Output Schema | `049dda975713085f2055e43fe3efb9d2a3f3df89` | same Git blob |
| artifactSlots Schema | `ff78e05725f2e6b537b3e7869e9c146ded841a37` | same Git blob |
| Codec conformance fixture | design copy | `9da9f8e78f5935d3636a06b1c8774afc0ea19beb` |
| artifactSlots conformance fixture | design copy | `0e254a141659a6371d2425c21cadbe056704f9cf` |

The two normative Schemas and both conformance fixtures are byte-identical to
the design repository copies (`git hash-object` equality). The exported Codec
Output Schema in the staged Package is also byte-identical:
SHA-256 `3ae226587514205d1c303aeff747e1375a666030da87955fed8bd69320ae5e80`.

## 2. Implemented scope

- `protocol/codec`: NAS-only facade over pinned `github.com/free5gc/nas v1.3.1`
  for exactly one 5GSM message, PDU Session Release Request 0xD1. No NGAP/N2
  import, no Python worker, no remote SBI, no Owner mutation, no Encode.
- Closed normative Output Schema mapping with the seven statuses and the
  frozen diagnostic codes.
- Private Catalog v3 `ca-client-tools.provider-bindings/v3`: 3/3 public
  closure, with `artifactSlots.inputs = [{slot:n1Message, pointer:/n1_sm,
  mediaType:application/vnd.3gpp.5gnas, required:true}]` and `outputs = []`.
- Host Artifact Channel v2: seven-field closed bootstrap
  (`apiVersion=ca-host.artifact-store/v2`), `/v2/artifacts` GET/POST, no
  SHA-256/digest wire field, v1 rejected.
- Runtime Bindings v2 sidecar
  `ca.tool-provider-runtime-bindings/v2`.
- Provider `catalog` descriptor now projects `artifactSlots` for the typed
  Codec READ binding (not only for `genericSBI`), so the Host can compare
  `backendOperationId`, Effect and slots before invoke.
- The acceptance-only `providerfixture` channel double was migrated to the
  no-hash v2 channel (`/v2/artifacts`, no digest header); the integrity check
  asserted there is the exact declared Content-Length and bounds.

## 3. Test evidence

Environment: Windows 11 native (Go 1.26.6 windows/amd64) and WSL2 Ubuntu
26.04 (Go 1.26.8 linux/amd64).

### 3.1 Windows

```text
gofmt -l protocol internal cmd   -> no output
go vet ./...                     -> PASS
go test ./... -count=1           -> PASS (all packages)
native provider build            -> PASS (2.0.0-rc.1)
```

### 3.2 Linux

```text
gofmt -l .                       -> no output
go test ./... -count=1           -> PASS (all packages)
go test -tags providerfixture ./... -count=1                  -> PASS
go vet ./...  |  go vet -tags providerfixture ./...           -> PASS
go vet -tags acceptance ./scripts/acceptance/                 -> PASS
go test -race ... (artifactchannel/provider/providerapp/executor/catalog) -> PASS
go test -tags providerfixture -race ...                       -> PASS
go build ./...                                                -> PASS
CGO_ENABLED=0 provider build                                  -> PASS
ca-skill-compiler v2.1.0 interface link gate (SHA-256 verified) -> PASS
cross-build windows/amd64, linux/amd64, linux/arm64 + --version metadata -> PASS
```

### 3.3 Conformance case counts

- `TestOutputSchemaConformance`: **32/32** cases from the normative Codec
  fixture, with separate Schema and Producer-invariant verdicts.
- `TestArtifactSlotsConformance`: **15/15** cases from the normative
  artifactSlots fixture.
- Independent design-repo Python `jsonschema` runners:
  `validate_codec_output_conformance.py` -> `all 32 conformance cases passed`;
  `validate_artifact_slots_conformance.py` -> `all 15 artifactSlots
  conformance cases passed`.

### 3.4 Provider process tests

- `TestProviderProcessCodecReadWithArtifactChannelV2` starts the real
  `ca-client-tools provider serve` OS process. It asserts:
  - initialize identity/version and `backendBindingCatalogDigest` match the
    generated `provider.yaml`;
  - the seven-field v2 channel is accepted and the catalog resolves **3/3**
    public bindings;
  - the Codec descriptor reports the exact `artifactSlots` object;
  - invoke with Host-injected `n1_sm` returns SUCCESS/209, qualified,
    `consumedBits=32`, with no `raw`/`bytes`/`n1_sm` field in the observation;
  - exactly one Host artifact GET and no Host artifact POST; every SBI and
    metrics origin points at a closed loopback port, so any remote call would
    fail the invocation.
- `TestProviderCodecCatalogAndInvoke` covers the same initialize/catalog/invoke
  path in-process against the provider server for fast cross-platform runs.

### 3.5 Staged Package candidate

Directory: `dist/provider-2.0.0-rc.1` (Git-ignored)

```text
ca-client-tools-release generate --out dist/provider-2.0.0-rc.1 \
  --version 2.0.0-rc.1 --provider-version 2.0.0-rc.1 \
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml \
  --test-fixture-only                                  -> PASS
ca-client-tools-release verify ... (same inputs)        -> PASS, byte-identical

packageId:               urn:wtlab:ca-client-tools:openamsm-sbi-interface
interfaceSnapshotDigest: sha256:5afb241421ca0e64fae30cc2465401799d2a00ac858d0052767c40f14481b5fe
backendCatalogDigest:    sha256:72b59d64eef99a9d73711796dae5f86a08aab510c53fd388250cd2d1eb42226f
TEST_FIXTURE_ONLY marker: present and verified
```

The candidate contains the generated Interface Package (9 files),
`provider.yaml`, `runtime-bindings.yaml`, the marker, and built Provider
binaries:

| File | SHA-256 |
|---|---|
| `ca-client-tools.exe` | `5376ed5a459738f02efb4728dc7d6fe1ca94997d4fb800c444274b14afd6e994` |
| `ca-client-tools-linux-amd64` | `52ba1a16cb60d0f248f06c99708ae2c53ff5c70fe1016307a41a2a5c906842e7` |

A direct `initialize` against the built Windows binary reports
`providerVersion=2.0.0-rc.1`, `catalogVersion=3`,
`buildDigest=sha256:5376ed5a…` and
`backendBindingCatalogDigest=sha256:72b59d64…`, matching `provider.yaml`.

## 4. Explicit non-claims

- Formal Compiler `/2` Interface Package Build/Verify/Release: **NOT_RUN**.
  The staged package keeps the frozen `connectionagent.io/interface-package/v1alpha1`
  fixture shape and carries `TEST_FIXTURE_ONLY`; it is not a formally linkable
  CA-SL 1.6.0 Package and is not a Provider 2.0.0 release PASS.
- Provider 2.0.0 publication/tag, G0-06/G0-07 PASS: **NOT CLAIMED**.
- Host SR-010 real end-to-end integration and official Provider 2.0.0
  interoperability (AC-026-03): **NOT_RUN**.
- Live OpenAMSM / real-NF acceptance: **NOT_RUN**; this Codec READ performs no
  remote SBI by design.
- 0xC9 Modify, NGAP/N2, Encode, Python worker and v1 artifact compatibility
  are out of scope.

## 5. Reproduce

```powershell
$env:GOWORK = "off"
gofmt -l protocol internal cmd
go vet ./...
go test ./... -count=1
go run ./cmd/ca-client-tools-release generate --out dist/provider-2.0.0-rc.1 `
  --version 2.0.0-rc.1 --provider-version 2.0.0-rc.1 `
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml `
  --test-fixture-only
go run ./cmd/ca-client-tools-release verify --out dist/provider-2.0.0-rc.1 `
  --version 2.0.0-rc.1 --provider-version 2.0.0-rc.1 `
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml `
  --test-fixture-only
```