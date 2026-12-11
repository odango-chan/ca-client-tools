# CA Client Tools architecture

Accepted target for demo/internal infrastructure. Optimize for one Provider protocol, one Catalog and a unified execution stack, with no backward-compatibility requirement. [WORK](WORK.md) records current implementation.

## 1. Purpose

CA Client Tools provides the network client capabilities used by CA-Agent.
Its target architecture includes a reusable Go SBI HTTP/2 client, a trusted
Operation Catalog, a CA-Agent Tool Provider, OpenAMSM-specific adapters and a
stable local CLI.

The repository is not an Agent, Runtime, workflow engine, Provider business
service or OpenAMSM environment manager. Its transport and payload engine are
designed to support individual 3GPP SBI operations, including read and
mutation operations, without making arbitrary HTTP requests available to the
Agent.

The current deployment/source target remains OpenAMSM. Generic SBI transport
does not imply Open5GS compatibility or prove that every 3GPP API is
implemented by OpenAMSM.

Deployment targets are Windows-native, Linux-native, Docker, Kubernetes and
remote 5GC/NF deployments. WSL is not a product dependency or a deployment
target; it appears only in the optional Windows-native acceptance tooling.
Product code and configuration contain no WSL detection, WSL-specific
configuration fields or WSL-specific network handling.

The detailed normative design is
[docs/sbi-client-architecture.md](sbi-client-architecture.md).

## 2. Invocation and ownership

```text
ca-agent Host → resident Provider → trusted Catalog → Provider Runtime
                                                   ├─ typed MAS / metrics handlers
                                                   └─ Generic SBI executor
                                                               ↓
                                          shared transport and Payload Engine → NF

canonical catalog YAML ──► release generator ──► Interface Package (Compiler)
 (public Tools + private                            + provider.yaml (Host runtime)
  bindings + Schemas)
```

See [Host integration](host-integration.md) for repository boundaries and process ownership. The separate local operator CLI uses typed clients under its own contract. The generator is a release tool, not part of the shipped CLI; see [the release package contract](tool-provider-release-package-vnext.md).

## 3. Trusted dispatch

The sole [Provider protocol](provider-protocol-v2.md) resolves a private backend operation ID through the sole [Catalog](provider-backend-binding-catalog-v2.md). Validate nested JSON against the trusted invocation schema and dispatch to the binding's declared handler. The Runtime must connect the [Generic SBI executor](generic-sbi-executor.md), using reviewed wire definitions and trusted service configuration. Keep typed handlers for MAS identity binding and remote semantics, and metrics paging, response shape and error semantics. Keep production Mutation gated under [WORK](WORK.md).

## 4. Transport and payloads

Reuse the [shared transport and Payload Engine](sbi-client-architecture.md). Transport policy is trusted per service through one of two reviewed profiles: `sbi-h2c` (cleartext HTTP/2 prior knowledge, no HTTP/1.1 fallback) and `metrics-http1` (the source-verified OpenAMSM metrics listener path). Both share lifecycle, cancellation, timeout, redirect, proxy and size bounds; the typed metrics decoding and error semantics stay source-specific. P0 accepts nested JSON. P1 uses Host Artifact Store references and invocation-scoped streaming through the pinned [Host contract](host-integration.md): a binary or `multipart/related` response is projected as reference objects only when an `artifactChannel` is configured, and artifact-bearing bindings are `NOT_CONFIGURED` otherwise.

## 6. Tool visibility

The existence of a client method, CLI command or Operation Catalog entry does
not make it Agent-callable. The Host determines the active Skill's toolset;
Runtime owns admission and Capability authorization.

Each operation is independently classified as Agent-callable or
Host/Tool-internal. Sensitive AMF metrics and raw subscriber projections
remain Host-private unless an explicit contract authorizes a safe projection.
A mutation operation is not implicitly exposed merely because its API
definition exists.

## 7. Procedure and lifecycle boundaries

A Tool represents an individual network operation. It does not implement a
multi-step 3GPP workflow, hide multiple independent request/response actions,
wait for asynchronous notifications, maintain pending-operation journals,
register callbacks, resume a Procedure, or create Runtime Evidence/Outcome.

A 202 Accepted response and its declared correlation headers are returned to
the Host. Host/Runtime own pending-operation correlation and continuation.

## 8. Source and deployment evidence

The canonical NF responsibilities and current source availability are in
[docs/nf-capability-map.md](nf-capability-map.md). Exact OpenAMSM endpoint and
wire facts are in [docs/openamsm-interface-inventory.md](openamsm-interface-inventory.md).

3GPP_DEFINED, SOURCE_VERIFIED, CLIENT_IMPLEMENTED, FIXTURE_TESTED,
SOURCE_TESTED and LIVE_ACCEPTED are separate evidence states. Do not promote a
client to source- or live-supported based only on a mock fixture or the
existence of a 3GPP specification.

## 9. Legacy `ca-provider-5gc` migration boundary

`ca-provider-5gc` is a migration source and transitional implementation, not
a permanent parallel 5GC tool plane. New client-side NF callables and
reusable operation-specific protocol codecs (for example NAS/NGAP message
construction) belong in this repository; the old Provider should receive only
the safety fixes needed to keep the bridge working and is retired after the
migration gates pass.

Do not copy the Provider HTTP server, Runtime ObservationSource, Runtime
correlation/Evidence handling, CreatedSession workflow state, PCF/UDM
orchestration, Fabric journals or mutation adapters. A low-level reader or
parser may be reused only after separating transport and source parsing from
Provider/Runtime semantics and verifying its exact compatibility with
OpenAMSM. Package layout uses NF/protocol names (AMF, SMF, NAS, NGAP); do not
create a `fivegc/` namespace or an Open5GS compatibility layer.

## 10. Generic 5GS NAS Codec and ProtoBuf exchange target (2026-12-11)

The published Provider 3.0.0 NAS Codec is the first-stage 5GSM PDU Session lifecycle slice (12 message types); it is not generic NAS coverage. The target is one generic NAS Decode capability covering the 5GMM + 5GSM message types dispatched by pinned Free5GC NAS v1.3.1 (33 GMM + 20 GSM source dispatch cases). This dispatch count is not a claim of complete TS 24.501 IE conformance.

The normative NAS source is 3GPP TS 24.501. The archived TS 29.502 OpenAPI YAML describes SBI operations and carries N1 NAS bytes as application/vnd.3gpp.5gnas; it does not define NAS message internals.

The single authoritative NAS message Schema is ProtoBuf: .proto declarations plus typed NAS Custom Options, compiled to a FileDescriptorSet. ca-schemas owns this shared Schema. Do not create a YAML NAS Schema or a second manually maintained NAS IR. PR [ca-schemas#39](https://github.com/odango-chan/ca-schemas/pull/39) technically validates a PDU Session Modification Request sample, but is still OPEN / Draft, unregistered and unpublished with rights_status=review-required; technical PASS does not authorize release or redistribution.

The existing Free5GC NAS Codec remains the parser/encoder implementation baseline. A deterministic adapter maps its typed Go parse results into generated ProtoBuf message types. The machine-readable decoded result is a typed ProtoBuf Message (using a stable versioned envelope / message union) serialized as ProtoBuf binary. The schema and envelope must cover the generic 5GMM + 5GSM target; exact envelope ABI and field numbers require review before freezing.

Provider v2 JSON/NDJSON remains the control/framing protocol. Carry ProtoBuf binary output through the existing Host Artifact Store binary channel by reference, with explicit format and Schema identity/version metadata. Do not Base64-embed binary in JSON or change the published Provider 3.0.0 contract as part of this design correction.

ProtoBuf serialization is not NAS wire encoding. Original N1 NAS bytes remain separately preserved in the Host Artifact Store; never substitute ProtoBuf bytes for N1 bytes. JSON/YAML may be generated from ProtoBuf messages for debugging or human inspection only; they are derived views, not the authoritative Schema or machine exchange contract.

Free5GC protected 5GMM parsing requires a valid security context for trusted integrity verification / deciphering. A nil-context parse that reports MAC failure is not security-verified. Calls sharing a receive COUNT must be serialized or safely isolated. This scope does not add key management or a separate NAS Security Service.

Keep N2 SM Transfer separate. Consumer adaptation from ProtoBuf messages to frozen CA-SL 1.6.0 / Compiler /2 / Owner 1.6.0 contracts is a separate design problem and must not distort or duplicate the protocol Schema. See [the generic NAS Codec design](generic-nas-codec-design-20261210.md), [#60](https://github.com/odango-chan/ca-client-tools/issues/60), and [ca-agent-next#223](https://github.com/odango-chan/ca-agent-next/issues/223).