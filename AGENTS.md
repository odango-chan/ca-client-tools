# CA Client Tools repository rules

## Project identity

This repository provides a reusable 3GPP SBI client/tool-provider foundation,
typed OpenAMSM clients and a stable local CLI. The SBI transport and payload
engine are designed to be NF/service-agnostic; the current deployment/source
target remains OpenAMSM. This is not an Open5GS compatibility layer.

Do not create a `fivegc/` package or directory. OpenAMSM is the selected
upstream environment and source of interface behavior.

## Required ownership boundaries

### Generic 5GS NAS Codec Engine target (2026-12-11)

- The published Provider 3.0.0 NAS surface is the first-stage 12-message 5GSM PDU Session lifecycle slice; the separate N2 Codec covers six SM Transfer roots. The current published implementation uses the pinned Free5GC NAS and NGAP libraries. Do not mutate that release.
- The future generic NAS target is a CA-owned, ProtoBuf-schema-driven Codec Engine for the 5GMM + 5GSM scope defined by the normative 3GPP TS 24.501 message/IE inventory. Do not derive product coverage or acceptance counts from a third-party parser's switch cases.
- The single authoritative NAS message Schema is ProtoBuf: .proto declarations plus typed NAS Custom Options, compiled to a FileDescriptorSet. ca-schemas owns the source. Do not create a YAML NAS Schema, a second manually maintained NAS IR, or message-specific handwritten Go structs.
- The new generic NAS Codec Engine must not have a production/runtime dependency on github.com/free5gc/nas. It reads the FileDescriptorSet, interprets structured NAS metadata/rules, and uses reusable generic wire primitives for headers, bits, IE formats, lengths, ordering, nested/list layouts and validation. Free5GC may be used only as an optional differential test reference; it is neither normative nor a required build, CI or runtime dependency.
- Executable rule definitions belong in typed ProtoBuf Custom Options / the embedded nas_file rule registry. conditional-rules.json is a generated review projection, not a second source or runtime input. Never execute free-form summaries or infer wire behavior from field names.
- The current PR #39 sample does not yet implement NAS Encode/Decode. Before the engine can execute every rule, any conditional, element-layout, placement, count or derived-length rule that is currently only an ID/reference must gain a typed machine-readable payload in the ca-schemas schema. Do not compensate with a per-message switch in ca-client-tools.
- Direct machine exchange uses the typed ProtoBuf Message in-process and serialized ProtoBuf binary across process boundaries. ProtoBuf serialization is not NAS wire encoding. Original N1 NAS bytes remain separate and must be preserved.
- The published Provider 3.0.0 Codec READ bindings currently declare an input artifact slot and no ProtoBuf output slot. Do not claim that the existing Provider contract already publishes decoded ProtoBuf bytes. Any future public binary output slot requires a separately reviewed Interface Package version; do not mutate Provider 3.0.0.
- JSON/YAML may be generated from ProtoBuf for debugging or human inspection only. They are derived views, not an authoritative Schema or the machine exchange contract.
- The existing 3GPP TS 29.502 OpenAPI YAML describes SBI operations and the opaque application/vnd.3gpp.5gnas N1 payload; it is not the NAS message/IE model. TS 24.501 is the normative NAS source, with TS 24.007 and explicitly delegated specifications used for applicable wire details.
- PR ca-schemas#39 technically verifies a ProtoBuf Schema sample (PDU Session Modification Request), but remains OPEN / Draft, unregistered and unpublished, with rights_status=review-required. Its PASS is technical evidence only, not package-release or redistribution authorization.
- Protected 5GMM security processing is a separate explicit Security Processor boundary. No message may be reported as integrity-verified without successful verification using a valid security context. Key management is out of scope for the generic wire interpreter.
- Keep N2 SM Transfer as a separate Codec family. The new NAS Engine does not imply a new NGAP implementation or remove the current Free5GC NGAP dependency.
- Track the generic Engine and ProtoBuf exchange design under ca-client-tools#60 and the design document. Do not mutate the published Provider 3.0.0 package or frozen CA-SL 1.6.0 / Compiler /2 / Owner 1.6.0 contracts.
### Published Schema identity

Use two ownership groups for the project's published business and Tool data
Schemas. Preserve 3GPP identities and provenance for 3GPP definitions. Use
WTLab identities for private and project-defined Schemas, including derived
projections and OpenAMSM-specific definitions, regardless of the repository
that stores, mirrors, or packages them. Repository names and download
locations do not determine Schema ownership. Keep test identities confined to
fixtures. This rule concerns Schema `$id`; JSON Schema dialect URIs in
`$schema` retain their standard identities.

- `env-openamsm` owns the OpenAMSM source snapshot, build, configuration,
  deployment and NF process lifecycle.
- `ca-client-tools` owns the reusable SBI transport, trusted Operation Catalog,
  Tool Provider implementation, Payload Engine, typed OpenAMSM client calls
  and the local CLI.
- `ca-agent` owns Host integration, default-tool registration, configuration
  injection and the policy that distinguishes Agent-callable tools from
  Host-internal tools.
- `ca-runtime` owns callable admission, Capability authorization, Runtime
  execution identity, Procedure progression, Outcome, Evidence and Reconcile.
- `ca-skills` owns business Procedures and declared callable dependencies.

WSL is an **optional acceptance environment only, never a product dependency**.
The product targets Windows-native, Linux-native, Docker, Kubernetes and remote
5GC/NF deployments. Product code — the Go client, shared SBI transport, Payload
Engine and CLI — must not detect or depend on WSL and must not add WSL-specific
configuration fields or WSL network handling. Without WSL, an operator
configures a real remote SBI origin and does not start the forwarder. The only
WSL-specific code is the optional acceptance tooling under `scripts/acceptance/`:
the forwarder is WSL-mirrored-networking-specific, binds loopback only
(`127.0.0.1`), exposes exactly the three acceptance services (SMF SBI `17777`,
AMF metrics `19090`, SMF metrics `29090`), is not a general proxy, and must
never be imported by product code.

The CLI v1 remains a fixed, non-interactive local process interface governed
by docs/cli-contract.md. It is not an arbitrary shell and is not the Agent Tool
Provider interface. Keep Cobra confined to internal/cli; never import it from
client packages. Preserve the existing CLI v1 command tree and JSON
stdin/stdout/stderr contract.

The SBI Tool Provider is a preinstalled Go executable in the ca-agent
deployment. The current Python Demo Host dynamically activates only trusted
operation descriptors required by the active Skill and permitted by
deployment policy.
The Host owns Artifact Store reference issuance, resolution and lifecycle. Use [Host integration](docs/host-integration.md) and the [payload contract](docs/provider-payload-extension-v1.md). Keep bytes outside NDJSON. Invocation arguments never supply arbitrary URLs, methods, paths, headers, credentials or Operation Manifests. Runtime admission and Capability authorization apply.

The optional curl-like raw request mode is operator-only, disabled by default
and never registered as an Agent Tool. It is not part of CLI v1.

The generic SBI executor is for standard SBI HTTP/2 operations. Existing
AMF/SMF metrics endpoints remain separate typed HTTP clients. Direct N4 PFCP transport is separate from SBI; an Nsmf SBI
operation may carry an opaque PFCP message as a declared multipart payload.
Other NF operations are added through the trusted Operation Catalog only
after the per-operation evidence gate.

## Authoritative read order

For implementation, maintenance and release work, read the relevant documents in this order:

1. `AGENTS.md` — repository ownership, security boundaries and delivery rules.
2. `docs/WORK.md` — current implementation state, exact acceptance heads and known limitations.
3. `docs/architecture.md` — component responsibilities and repository boundaries.
4. `docs/provider-protocol-v2.md` — the sole Provider process protocol.
5. `docs/provider-backend-binding-catalog-v2.md` and `contracts/provider-bindings/v2/provider-bindings.yaml` — trusted Catalog contract and shipped bindings.
6. `docs/generic-sbi-executor.md`.
7. `docs/sbi-client-architecture.md` and `docs/service-configuration.md`.
8. `docs/host-integration.md` and `docs/provider-payload-extension-v1.md`.
9. `docs/nf-capability-map.md`, `docs/openamsm-interface-inventory.md` and `docs/provider-read-tool-inventory-20261117.md`.
10. Pinned OpenAMSM source findings and source tests linked from the interface inventory.
11. `docs/cli-contract.md`.
12. `docs/TRACEABILITY.md`, `docs/e2e-acceptance.md` and the applicable dated evidence under `docs/evidence/`.
13. `docs/RELEASE.md` when preparing or publishing a release.
14. `docs/tool-provider-release-package-vnext.md` for the canonical Tool source, the generated Compiler Interface Package and the runtime `provider.yaml`.

The architecture decision is one Provider protocol and one Catalog, with no backward-compatibility requirement. The protocol and Catalog documents own their respective contracts. Pinned OpenAMSM source/OpenAPI owns remote behavior, the CLI contract owns the local CLI, and the published Host contract owns the Artifact Store interface. WORK owns current status; historical evidence applies only to its pinned revisions. Escalate unresolved same-scope conflicts instead of inventing wire behavior.

## OpenAMSM source and interface evidence

The authoritative OpenAMSM source archive is imported under
`env-openamsm/upstream/openamsm` on `env-openamsm/main` (archive SHA-256
`6b61b330c15e01464039fed3b916507f94f760303fb8aeedf9b9a8bfa380547f`, source
commit comment `c27e1761ae09957a474cc2b0208d227cde64aabf`, 11,904 files). The corresponding `env-openamsm` repository main is pinned at
[`594dec78b95bff4fdc34deac8a3a9681fb41228f`](https://github.com/odango-chan/env-openamsm/tree/594dec78b95bff4fdc34deac8a3a9681fb41228f). The source findings are at
[docs/openamsm-source-findings.md](https://github.com/odango-chan/env-openamsm/blob/594dec78b95bff4fdc34deac8a3a9681fb41228f/docs/openamsm-source-findings.md);
the OpenAMSM context-query wire contract is
[Nsmf_MasContextQuery.yaml](https://github.com/odango-chan/env-openamsm/blob/594dec78b95bff4fdc34deac8a3a9681fb41228f/upstream/openamsm/tools/nw-agent/openapi/Nsmf_MasContextQuery.yaml);
and source tests are under
[tests/smf-mas-query/](https://github.com/odango-chan/env-openamsm/tree/594dec78b95bff4fdc34deac8a3a9681fb41228f/upstream/openamsm/tests/smf-mas-query/).
The imported source is immutable. The inspected source does not expose a UPF
`/session-info` endpoint; no UPF session client or UPF/N4 server patch is part
of the current scope. Native build and live-NF acceptance are recorded in
[env-openamsm acceptance](https://github.com/odango-chan/env-openamsm/blob/594dec78b95bff4fdc34deac8a3a9681fb41228f/docs/acceptance-20261117.md)
and `docs/evidence/real-openamsm-acceptance-20261117.md`. The only OpenAMSM
build overlay is the explicit MAS Query token lowercase lookup; it is owned by
`env-openamsm` and is not part of this repository.

Do not infer an endpoint merely because Open5GS or another NF exposes it. The public command vocabulary is NF/resource/capability based; OpenAMSM implementation identifiers remain private to the adapter.
In particular:

- OpenAMSM has AMF `/ue-info` and `/gnb-info`, SMF `/pdu-info`, and eight
  SMF context-query SBI paths. Metrics responses use `items` plus a `pager` object;
  page indexes are zero-based and page size is capped at 100. The metrics
  listener is plain HTTP and these custom handlers do not apply application
  authentication, so origins must be trusted and network-restricted.
- The inspected OpenAMSM source does not expose UPF `/session-info`.
- OpenAMSM SMF `/pdu-info` does not expose the SMF/UPF N4 SEID pair.
- UPN context `n4Seid` is a single UPF SEID and is not an N4 pair.

Do not port the Open5GS SMF N4-pair or UPF session-info patches into this
repository. Do not recreate those endpoints in OpenAMSM as a client workaround.
Do not join SMF and UPF sessions without an exact authoritative pair.

## Client behavior

- Use explicit deployment-configured endpoint origins.
- Reject credentials, query strings, fragments and unexpected base paths in
  configured origins.
- Disable ambient proxy inheritance and redirects unless a reviewed contract
  explicitly requires otherwise.
- Apply bounded timeouts and response sizes.
- Never log query tokens, SUPI/IMSI, raw subscriber responses or raw error
  bodies.
- Preserve source status and error semantics. In particular,
  `AVAILABLE` and `UNAVAILABLE` are distinct successful SMF context responses;
  `UNAVAILABLE` must not be converted to a negative business fact.
- Do not automatically retry mutations. A retry is allowed only when the
  trusted operation definition specifies an idempotency/reconciliation
  contract and Host/Runtime policy permits it.
- Do not create Runtime Evidence, Predicate verdicts, business lifecycle
  records, journals or reconciliation state here.

## Tool visibility

This repository provides operation descriptors and executors; it does not
decide who may call them.

- The CA-Agent Tool Provider is preinstalled, while the Host dynamically
  activates only operations required by the active Skill and permitted by
  deployment policy.
- Runtime owns callable admission and Capability authorization.
- Each operation is independently classified as Agent-callable or
  Host/Tool-internal. A catalog entry or CLI command never grants permission.
- Raw HTTP request mode is never an Agent Tool.
- Sensitive AMF metrics and raw subscriber projections remain Host-private
  unless a separate contract authorizes a safe projection.
- BinaryRef storage, access control, expiry and cleanup are Host-owned. The
  Client consumes Host-provided streams and returns response attachments to a
  Host-provided sink.
- The SMF context-query adapter must continue validating the echoed lookup
  key against the Host's trusted binding, normalize IMSI bindings to SUPI for
  comparison, and redact/replace subscriber identifiers before returning an
  Agent-visible Observation. Raw CLI stdout is Host-private.

## Reuse from ca-provider-5gc

Do not copy the Provider HTTP server, Runtime ObservationSource, Runtime
correlation/evidence handling, CreatedSession workflow state, PCF/UDM
orchestration, Fabric journals or mutation adapters wholesale.

A low-level reader/parser may be reused only after separating transport and
source parsing from Provider/Runtime semantics and verifying its exact
compatibility with OpenAMSM.

## Current implementation state and future client gate

See [WORK](docs/WORK.md) for verified implementation status. A new Agent-callable operation requires a documented use case, owning NF, pinned release-specific OpenAPI and deployment evidence, identity/error semantics, Capability binding, effect/idempotency metadata and test plan. Record these in the capability map and interface inventory before implementation.

Explicitly out of scope for this repository:
- implementation changes to ca-agent, ca-runtime, ca-skills, Host adapters or
  Runtime ToolCatalog; this repository defines and supplies the Provider
  contract, while Host/Runtime integration is a separate workstream;
- NW Agent Workflow Planning / Replan, Nsmf PDUSession Facade, SM Context
  Orchestration Invoke / Update Sync, and Namf Relay workflow/facade endpoints;
- multi-step NF orchestration, callbacks, route registration, pending-operation
  journals, business lifecycle, Evidence, Outcome or Reconcile;
- arbitrary HTTP requests exposed as Agent Tools;
- Open5GS compatibility, inferred N4 SEID joins, and direct PFCP transport
  inside the SBI executor. Opaque PFCP message parts declared by an Nsmf SBI
  operation are handled as binary multipart payloads, not as PFCP transport;
- building or modifying the immutable imported env-openamsm source snapshot.

Individual 3GPP SBI read and mutation operations are not excluded merely
because they mutate state. They must be separately catalogued, source-verified,
authorized and tested. The private NW Agent workflow/facade/relay endpoints
remain excluded; do not add them merely because OpenAPI files exist in the
source snapshot.

## GitHub workflow

- Start every change from the current `main` head on a short-lived, purpose-specific branch.
- Do not push directly to `main`, force-push, rewrite shared history or reuse a historical feature branch for unrelated work.
- Keep each PR focused. State the exact base SHA, head SHA, changed files, local checks, live acceptance and CI status.
- Merge only after review and required acceptance. Do not create a release tag from an unmerged PR branch.
- Release tags use stable semantic version form `vMAJOR.MINOR.PATCH`. Follow [the release procedure](docs/RELEASE.md); never create a tag or publish a Release as part of ordinary release-preparation work without an explicit release decision.
- A GitHub Actions job that fails before executing steps is `CI_UNAVAILABLE`, never a passing check and never a test failure.

## Delivery and validation

- Keep OpenAMSM deployment adapters and private endpoint definitions source-specific. Keep the shared SBI transport standards-based and NF/service-agnostic; do not turn it into a generic 5GC workflow framework.
- Add focused tests for every supported endpoint and error/status distinction.
- Run `gofmt`, `go test ./...`, `go vet ./...`, and a native build.
- For every future NF client, complete the capability-map gate before coding.
- Mock HTTP tests prove client contract behavior only. They do not prove
  OpenAMSM source compatibility or live-NF acceptance.
- Never claim source build, live query or end-to-end acceptance without
  evidence from the actual OpenAMSM environment.
