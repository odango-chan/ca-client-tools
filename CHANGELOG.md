# Changelog

All notable changes to CA Client Tools are documented here. Provider protocol
versioning and the local CLI contract are separate; this changelog records
product releases, not wire-protocol compatibility promises.

## [Unreleased] — Provider 2.0.0 candidate: native `/2` Interface Package

### Changed

- The release generator now emits the Compiler `/2` Interface Package
  `connectionagent.io/interface-package/2`
  (`languageTarget=connectionagent.io/v1.6.0`) natively from
  `contracts/provider-bindings/v3/provider-bindings.yaml`: one closed manifest
  (`package.json`) plus standalone JSON Schema exports. The `/2` export kinds
  are `capability`, `callable`, `schema` and optional `evidenceGuarantee`, with
  `publisher {id, kind}` and `files[]{path}`.
- The package carries **no** digest, `sha256`, checksum, signature or trust
  field; export IDs are stable Schema/Callable/Capability identities, not
  catalog file paths.
- The legacy `connectionagent.io/interface-package/v1alpha1` generator branch,
  the `tool-catalog.yaml`/`capabilities.json` wire files and the
  `TEST_FIXTURE_ONLY` marker/`--test-fixture-only` flag were **removed**. The
  Compiler has no v1alpha1 compatibility path, so a legacy manifest fails
  `API_VERSION_MISMATCH`.
- The v3 Catalog `metadata.interface` now declares the `/2` Publisher identity
  (`publisherId: urn:wtlab:ca-client-tools`, `publisherKind: provider`).
- `provider.yaml` remains the Host runtime binding (version, protocol, snapshot
  digest, public→private binding map); its digest is not a `/2` package field.

### Added

- Pinned frozen Compiler `/2` schema copy
  `contracts/interface-package-2.schema.json` (source note with compiler commit
  `0edefe7` and exact SHA-256) validated with
  `github.com/santhosh-tekuri/jsonschema/v6`.
- Contract/schema-conformance and negative tests (digest rejection, Capability/
  Callable cardinality, observation⇒READ, Schema-only package rules) and a real
  Compiler `/2` `skillc2 check`/`build`/`verify` gate (`CA_SKILLC2`) plus a
  v1alpha1 `API_VERSION_MISMATCH` negative.
- `examples/interface-package-2-skill/` CA-SL 1.6.0 consumer fixture replacing
  the removed v1alpha5 example.

### Deliberate limitations

- Compiler 3.0.0 is a freeze candidate without a release binary, so CI checks
  out the public Compiler repository at a pinned commit
  (`996b536bae8583ac1481b8ad18680b0445d44740`) and builds `skillc2` from source
  to run the real `/2` link gate on linux and windows. A package that passes
  `skillc2 check` is consumable, not qualified: Provider 2.0.0 acceptance
  (`G0-06`) stays MISSING.
- No Provider 2.0.0 tag, release or merge is created by this change.

## [1.1.0] — Compiler Interface Package and runtime binding

### Included

- Single canonical Go-owned Tool definition: the public Callable ID, Schema
  references, Effect, Owner outcomes, Capability membership and private backend
  binding now live in `contracts/provider-bindings/v2/provider-bindings.yaml`
  with standalone YAML Schema sources.
- Deterministic release generator (`ca-client-tools-release generate|verify`)
  emitting a frozen `connectionagent.io/interface-package/v1alpha1` package
  (`package.json`, `tool-catalog.yaml`, `capabilities.json`, standalone JSON
  Schemas) and the Host runtime binding `provider.yaml`.
- Eleven public READ Tools in two Capabilities (`openamsm.smf.mas.context.read`,
  `openamsm.nf.metrics.read`); linkable by `ca-skill-compiler v2.1.0`.
- New release asset `ca-client-tools_interface_<version>.zip`. Every platform
  archive now contains `provider.yaml` and the byte-identical `interface/` tree.
- Read-only Owner durable receipt and exact-original reconcile Provider handlers
  (`openamsm.smf.mas.receipt.query`, `openamsm.smf.mas.reconcile`).
- `providerVersion` is injected from the release tag and agrees with
  `provider.yaml` and the running binary's `initialize` response.

### Deliberate limitations

- The Interface Package exports no MUTATION Tool: the Owner publishes no
  receipt/commit-proof/reconcile contract for a mutation binding, so a mutation
  export would require an invented receipt. The typed MAS mutation callables
  remain runtime `Development` bindings and are not production-qualified.
- Host-side generic package loading remains `ca-agent-demo#241`; Skill Studio
  ZIP import remains `ca-skill-studio-demo#261`.
- Production genericSBI mutation dispatch stays disabled; no production
  genericSBI binding is shipped.
- Real-NF multipart remains unverified.

## [1.0.0] — first stable release

This release baseline is limited to the eleven production read bindings and
the verified Provider/Host integration scope below.

### Included

- One resident Provider process protocol: `ca-client-tools.provider/v2`.
- One embedded trusted Provider Catalog with eleven typed OpenAMSM read
  bindings.
- Reusable SBI transport with explicit HTTP/2 prior-knowledge and metrics
  HTTP/1.1 profiles.
- Typed AMF/SMF read clients and the non-interactive CLI v1 process contract.
- Generic SBI executor and JSON/binary/multipart Payload Engine foundations.
- Host-owned Artifact Store reference and streaming integration under the
  pinned `ca-host.artifact-store/v1` contract.
- Windows amd64 and Linux amd64/arm64 release build targets.

### Deliberate limitations

- Production Mutation dispatch remains disabled.
- No production genericSBI operation is shipped in the embedded Catalog.
- Real-NF multipart remains unverified because the pinned deployment exposes no
  source-verified deployed multipart operation.
- Issue #8 remains a prerequisite before adding artifact-bearing production
  genericSBI bindings with mixed or otherwise non-projectable response media.
- Runtime admission, Capability authorization and business Outcome/Evidence
  remain owned by Host/Runtime, not this repository.

## [Unreleased]

Changes after the first stable release will be recorded here.
