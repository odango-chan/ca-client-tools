# CA Client Tools

CA Client Tools is the OpenAMSM client and Tool Provider integration layer for
CA-Agent. It provides the reusable SBI transport, a trusted Operation Catalog, a
resident Go Tool Provider process, typed OpenAMSM read clients and a stable local
CLI.

The repository targets **OpenAMSM only**. It is not a generic 5GC provider
framework, not an Open5GS compatibility layer, and not the CA Runtime or
CA Agent Host.

## Provider architecture

The internal demo uses **one Provider protocol** (`ca-client-tools.provider/v2`) and
**one embedded trusted Catalog**, with no Provider backward-compatibility path.
Launch `ca-client-tools provider serve`. The four public backend bindings (two
READ dispatchers and the two family-level Codec READs) and the generic SBI
execution path share the trusted service configuration, transport and Payload
Engine. The eleven typed OpenAMSM reads remain private routing values inside
the two dispatchers; they are not public Callables. The former Provider v1 protocol,
Catalog and version-dispatch code are removed; a legacy frame is rejected.
Production mutation dispatch remains gated: the only mutation path is the typed
OpenAMSM MAS orchestration handler, which requires the private orchestration
endpoint and an exact Host occurrence scope and never reports `COMMITTED`.

## Published release package ([v1.1.0](https://github.com/odango-chan/ca-client-tools/releases/tag/v1.1.0))

Since v1.1.0 the release publishes two views generated from the **same**
canonical Go-owned Tool definition
(`contracts/provider-bindings/v2/provider-bindings.yaml`):

- a CA-SL **Interface Package** (`connectionagent.io/interface-package/v1alpha1`)
  with `package.json`, `tool-catalog.yaml`, `capabilities.json` and standalone
  JSON Schemas, linkable by `ca-skill-compiler v2.1.0` and importable by Skill
  Studio, also published as the OS-neutral
  `ca-client-tools_interface_<version>.zip`;
- the Host **runtime binding** `provider.yaml` plus the Provider executable.

Each platform archive contains the binary, `provider.yaml` and the identical
`interface/` tree. The v1.1.0 public interface published the eleven READ Tools
only; no MUTATION Tool is exported because the Owner publishes no receipt,
commit-proof or reconcile contract for a Provider mutation binding.
`ca-client-tools-release generate|verify` produces and checks the package
deterministically. See [the release package contract](docs/tool-provider-release-package-vnext.md).

> **Published Provider 3.0.0 (2026-12-04).** The native Compiler `/2`
> Interface Package is published from `contracts/provider-bindings/v3/` with
> 4 Capability / 4 Callable. The release is immutable:
> [Provider v3.0.0](https://github.com/odango-chan/ca-client-tools/releases/tag/v3.0.0).
> Its NAS Codec is the first-stage **12-message 5GSM PDU Session lifecycle**
> decoder; the separate N2 Codec covers six SM Transfer roots. This is not
> generic 5GS NAS coverage.
>
> **Generic NAS target correction (2026-12-11).** The target is a CA-owned,
> ProtoBuf-schema-driven 5GMM + 5GSM Codec Engine. The normative message and IE
> inventory comes from 3GPP TS 24.501 (with applicable TS 24.007 / delegated
> wire rules), not from Free5GC parser dispatch counts. ca-schemas owns the
> single authoritative .proto + NAS Custom Options + FileDescriptorSet.
> The Engine interprets that DescriptorSet and its embedded typed rule registry
> using reusable generic wire primitives; it has no production/runtime
> dependency on github.com/free5gc/nas and does not hand-maintain per-message
> Go structs or a second IR. Free5GC is optional differential-test evidence
> only, not a required dependency or normative source.
>
> The published Provider 3.0.0 remains unchanged: its current first-stage
> implementation uses Free5GC NAS / NGAP and exposes the 12-message 5GSM
> lifecycle slice plus six N2 roots. Its Codec READ bindings have an input
> artifact slot and no ProtoBuf output slot. Internal ProtoBuf Message /
> ProtoBuf-binary exchange is the target; exposing binary output through a
> public Provider contract requires a separate Interface Package design and
> version. ProtoBuf bytes are not NAS wire bytes; original N1 bytes remain
> separate. JSON/YAML are derived inspection views only.
>
> PR [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39) is a
> technically verified 0xC9 Schema sample, not a registered/released package;
> rights_status=review-required. It does not yet implement a NAS Codec.
> See [#60](https://github.com/odango-chan/ca-client-tools/issues/60) and
> [the schema-driven NAS Codec design](docs/generic-nas-codec-design-20261210.md).
> Existing TS 29.502 OpenAPI YAML describes SBI transport of N1 NAS bytes,
> not the internal NAS message/IE model.

The **Host-owned artifact channel is implemented**, not merely designed.
With the published [Host Artifact Store contract](https://github.com/odango-chan/ca-agent/blob/2c0b07f2eaff3bc1020bfc6775ef9bf09e3052ae/docs/design/host-artifact-store-v1.md),
the Provider accepts invocation-scoped artifact references at declared slots
and streams binary/multipart inputs and outputs through the authenticated
Host-private channel. Its production catalog does **not** contain a deployed
standardized generic SBI binary/multipart binding: end-to-end channel behavior
is verified using acceptance-only `providerfixture` bindings, while real-NF
multipart remains `NOT_VERIFIED`. No artifact bytes travel in NDJSON, and
the Provider does not own an artifact namespace. See
[Host integration](docs/host-integration.md) and the
[P1 closeout evidence](docs/evidence/provider-p1-closeout-20261118.md).

## Codec (Provider 3.0.0 published first-stage)

`protocol/codec` is the only Codec implementation entry for the published Provider 3.0.0. It is a pure Go facade
over the pinned `github.com/free5gc/nas v1.3.1` and `github.com/free5gc/ngap
v1.2.0` modules: decode runs inside the Provider process with no Python worker,
no network I/O and no Owner mutation. This describes the existing immutable release only; it is not the target architecture for the future generic NAS Engine tracked by #60. That Engine will be ProtoBuf-Descriptor-driven and will not depend on `github.com/free5gc/nas`. The N2/NGAP path remains separate. The published closure is four
Capability ↔ Callable pairs (4/4):

| Capability | Callable |
|---|---|
| `protocol.nas.5gsm.decode` | `ca-client-tools.codec.nas.5gsm.decode` |
| `protocol.ngap.n2-sm-transfer.decode` | `ca-client-tools.codec.ngap.n2-sm-transfer.decode` |
| `openamsm.smf.mas.context.read` | `ca-client-tools.openamsm.smf.mas.context.read` |
| `openamsm.nf.metrics.read` | `ca-client-tools.openamsm.nf.metrics.read` |

The current NAS 5GSM family READ covers the twelve PDU Session lifecycle message types
(Establishment, Modification and Release, in both directions). Its raw input is
the Host-owned slot `n1Message` at pointer `/n1_sm`
(`application/vnd.3gpp.5gnas`); the message type is derived from the NAS header
and is not a caller parameter.

**Scope boundary:** this 12-message 5GSM surface is the first-stage lifecycle slice, not the generic NAS product target. Do not add more per-message business projections to it. Generic 5GMM + 5GSM decoding and ProtoBuf message exchange are tracked by [#60](https://github.com/odango-chan/ca-client-tools/issues/60).

The N2 SM Transfer family READ covers the six PDU Session Resource transfer
roots. Its raw input is the Host-owned slot `n2Message` at pointer `/n2_sm`
(`application/vnd.3gpp.ngap`), and the root is the Host-owned private argument
`n2_root`, a closed six-value enum; the Provider never guesses the root from the
APER bytes. Neither the bytes nor the root is a Skill, LLM or caller parameter.

Both families return one closed result vocabulary and never substitute a
re-encoded payload for the Host-retained raw bytes. `SUCCESS` does not imply a
qualified decode; qualification is reported separately.

The D1-only Codec READ of the 2.0.0 candidate
(`protocol.nas.5gsm.release-request.decode` /
`ca-client-tools.codec.nas.5gsm.release-request.decode`) is **historical and
superseded**: it is not part of the 3.0.0 public closure and has no
compatibility alias. Its legacy Output Schema and 32-case conformance fixture
are preserved under `testdata/legacy-d1/` as evidence only. The legacy D1-only
Go API in `protocol/codec/nas.go`, `output.go` and `status.go` is retained
unchanged for migration and is no longer a public MCP/Tool entry.

The `EncodeNAS5GSM` and `EncodeN2Transfer` helpers in the same package are
trusted-Go-only: they are used by test integration code to build N1/N2 messages
and are not Agent-facing Capabilities or Callables.

Start with [AGENTS](AGENTS.md) for repository rules, [WORK](docs/WORK.md) for verified implementation status, and [RELEASE](docs/RELEASE.md) for the release procedure.

v1.0.0 remains the historical first stable release (binaries only). v1.1.0 adds the generated Compiler Interface Package, the runtime `provider.yaml`, the standalone interface ZIP and the typed MAS receipt/reconcile consumer.

## Platform targets and optional WSL tooling

The product targets **Windows-native, Linux-native, Docker, Kubernetes and
remote 5GC/NF deployments**. WSL is **not** a product dependency or a
deployment target: the Go client, shared SBI transport, Payload Engine and
CLI contain no WSL detection, no WSL-specific configuration field and no
WSL-specific network handling. Without WSL, an operator simply configures a
real remote SBI origin.

WSL appears only in the optional Windows-native acceptance tooling for this
laboratory. The acceptance-only forwarder is specific to WSL2 mirrored
networking, binds loopback only (`127.0.0.1`), exposes exactly the three
acceptance services (SMF SBI `17777`, AMF metrics `19090`, SMF metrics
`29090`), is not a general proxy, and is never imported by product code. See
[scripts/acceptance/README.md](scripts/acceptance/README.md).

## Delivered scope (CLI v1)

| Owner | Operation | Command |
|---|---|---|
| AMF | `GET /ue-info` | `ca-client-tools amf ue list` |
| AMF | `GET /gnb-info` | `ca-client-tools amf gnb list` |
| SMF | `GET /pdu-info` | `ca-client-tools smf pdu list` |
| SMF | Eight MAS QueryContext routes | `ca-client-tools smf context query --type <TYPE>` |

The eight SMF context types are `session`, `policy`, `up-node`,
`signaling-session`, `ip-address`, `up-selection`, `charging` and
`session-auth`. Each maps to one existing OpenAMSM v0.10 read-only SBI route.

The same eleven reads remain reachable through the resident Provider machine
interface as two private READ dispatchers, exposed publicly through the 4/4
candidate closure above; the CLI v1 command tree, help surface and JSON
stdin/stdout/stderr contract are unchanged by the Provider addition.

The primary workflow needs no list lookup first. When the Agent already knows
the SUPI and PDU Session ID, it queries the target session context directly:

```bash
export CA_OPENAMSM_SMF_SBI_ORIGIN=http://127.0.0.1:7777
export CA_OPENAMSM_QUERY_TOKEN=...

echo '{
  "supi": "imsi-001010000000001",
  "pduSessionId": 5
}' | ca-client-tools smf context query --type session
```

Identity input is one JSON object on stdin. Supported locating keys are
SUPI + PSI, IMSI + PSI, IPv4, IPv6, and identity + PSI combined with IPv4
and/or IPv6 consistency checks. Subscriber identity is never passed as a
command-line argument. AMF UE List, AMF gNB List and SMF PDU List are
independent auxiliary reads; they are not prerequisites for a context query.

The client binds the response to the request:

- the echoed SUPI must match the requested SUPI (or `imsi-<IMSI>` when the
  request used the IMSI alias);
- the echoed `pduSessionId` must match the requested PSI;
- every requested UE IP lookup key must be echoed and match;
- a missing, extra or different key field is a Protocol Error, not a
  transport error and not `UNAVAILABLE`.

`AVAILABLE` returns the source context. `UNAVAILABLE` is a successful query
with an empty context. HTTP failures keep their status and safe
ProblemDetails `cause`. No context is inferred or fabricated.

## Responsibilities

- Provide the typed OpenAMSM read clients and the fixed local CLI.
- Use cleartext HTTP/2 prior knowledge (h2c) for the SMF SBI listener and the
  existing `X-OpenAMSM-Query-Token` header profile.
- Keep transport details, endpoint configuration and authentication outside
  Skill-authored arguments.
- Keep Runtime authorization, Host policy, business workflow and Evidence
  ownership outside this repository.

See [SBI client architecture](docs/sbi-client-architecture.md) for the transport and Payload Engine.

## Ownership boundaries

| Component | Owns |
|---|---|
| `env-openamsm` | OpenAMSM source snapshot, build, configuration and NF lifecycle |
| `ca-client-tools` | Shared SBI transport, trusted Tool Provider, Payload Engine, typed OpenAMSM clients and fixed local CLI |
| `ca-agent` | Host integration, trusted configuration, Tool registration and exposure policy |
| `ca-runtime` | Callable admission, Capability authorization, execution, Outcome, Evidence and Reconcile |
| `ca-skills` | Business Procedures and declared callable dependencies |

Raw CLI stdout is Host-private because it may contain subscriber identifiers,
IP addresses and topology data. The Host must redact/project results before
returning them to an Agent, and must not treat the presence of a CLI command
as authorization.

## CLI contract

[docs/cli-contract.md](docs/cli-contract.md) is normative for the process
interface: command tree, stdin JSON, JSON stdout/stderr envelopes, exit codes,
cancellation and trusted environment configuration. The CLI is a fixed,
non-interactive local process interface. It is not an arbitrary shell and not
a generic raw HTTP tool.

The initial transport uses h2c (cleartext HTTP/2 prior knowledge), static
service endpoints and a trusted OpenAMSM query-token header profile. The
client does not implement TLS/mTLS or OAuth2; network protection and any
external transport termination belong to deployment infrastructure. The query
token is injected through trusted configuration, never Skill arguments.

## Explicit exclusions

- No UPF `/session-info` client and no server patch in this repository.
- The only OpenAMSM change used for acceptance is a local `env-openamsm`
  build overlay for the query-token lookup; `upstream/openamsm` stays pristine.
- No TLS, mTLS, OAuth2, token refresh or NRF discovery requirement for CLI v1.
- No generic mutation or write operations. The typed OpenAMSM MAS orchestration
  callables are Host-scoped runtime bindings, are not published in the Compiler
  Interface Package, and remain `Development`-capable only.
- No Open5GS-specific compatibility layer.
- No inferred SMF/UPF N4 SEID pair join.
- No Agent-facing MCP server or arbitrary shell execution.
- No Provider Outcome, Runtime state or Evidence authority.

Production access remains read-only under the gate in [WORK](docs/WORK.md).

## Build and version

Build a local executable with the Go toolchain declared in `go.mod`:

```bash
mkdir -p dist
go build -trimpath -o dist/ca-client-tools ./cmd/ca-client-tools
./dist/ca-client-tools --version
```

A local build reports `dev`. Release builds inject the semantic version, source
commit and UTC build time; the same executable provides both the operator CLI
and the resident `provider serve` process.

## Status

See [WORK](docs/WORK.md) for the verified main baseline and known limitations.
See [CHANGELOG](CHANGELOG.md) for release history and [RELEASE](docs/RELEASE.md)
for build and publication instructions.
