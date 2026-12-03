# CA Client Tools Provider Release Package — vNext design

**Status:** IMPLEMENTED for the Provider 3.0.0 candidate (candidate Interface Package SemVer `3.0.0`; not released, merged or tagged). The canonical YAML now carries the public Tool contracts, the release builds `ca-client-tools_interface_<version>.zip` and the platform archives contain `provider.yaml` plus the identical `interface/` tree. The Interface Package is natively `connectionagent.io/interface-package/2` (`languageTarget=connectionagent.io/v1.6.0`); the legacy `v1alpha1` wire is removed and the Compiler has no compatibility path for it. The concrete implementation boundaries are recorded in §6. The Host consumer side remains [ca-agent-demo#241](https://github.com/odango-chan/ca-agent-demo/issues/241); this repository publishes and verifies the package, it does not implement the Host loader.

**Consumers:** [ca-skill-compiler 3.0.0](https://github.com/odango-chan/ca-skill-compiler) `/2` at Skill build time (`connectionagent.io/compiler-build-request/2`); `ca-agent-demo` v0.5.0 Generic Tool Registry at Host startup and execution. **Implementation tracker:** [ca-agent-demo#241](https://github.com/odango-chan/ca-agent-demo/issues/241).

## 1. Architecture decision

**YAML-first authoring; publish once, consume twice.** The Go Provider owns exactly **one canonical Tool definition source**, extending the existing YAML `contracts/provider-bindings/v2/provider-bindings.yaml` instead of creating a second maintained `tools.yaml`. This source includes the public Callable ID, Schema references, Capability membership and Effect alongside private execution bindings. Standalone input/output schemas can be maintained as referenced `*.schema.yaml` **source assets**; they are not duplicate ToolCatalogs and are deterministically converted into the required Interface Package schema files. Release tooling deterministically emits:

1. **The Compiler interface** in the frozen Compiler `/2` format: `connectionagent.io/interface-package/2` with `languageTarget=connectionagent.io/v1.6.0`, `publisher {id,kind}`, `dependencies[]`, the `/2` export kinds (`capability`, `callable`, `schema`, optional `evidenceGuarantee`) and `files[]{path}`. The manifest carries **no digest, checksum or signature**; exported Schema files are JSON Schema (`dialect: g4`) and every export ID is a stable identity, not a catalog file path.
2. **The Host runtime binding**: a small, generated YAML file, `provider.yaml`, containing the launch protocol/argv, the immutable Interface Package reference/digest, and exact public Callable ID → private `backendOperationId` mappings. It **does not duplicate** the Tool Schema, Effect, Capability definitions or a second ToolCatalog. The `provider.yaml` snapshot digest is a Host runtime-binding value, not a `/2` package field.
3. **The Go executable** containing the implementation and the embedded private backend catalog. Its `initialize` identity/digest and `catalog` response must agree with the packaged runtime binding.

**YAML is the editable source and human-facing deployment format; JSON is generated only where the frozen Compiler interface requires it.** The existing Compiler `interface/package.json` is JSON; Schema exports are JSON. These are two generated **views**, not two separately authored catalogs. A single generation/validation pipeline from one source is mandatory. The Go source uses the embedded private `provider-bindings/v3` Catalog as the canonical public-Tool source; the historical `v2` Catalog remains frozen for the v1.1.0 provider and is **not** an Interface Package generation input.

**No change to frozen Compiler contracts:** this proposal does not require the compiler to parse new file formats. The generated package must validate against the frozen `contracts/2/interface-package.schema.json` (pinned copy: `contracts/interface-package-2.schema.json`) and pass the real Compiler `/2` `check`/`build`/`verify` gate.

**OpenAPI is not a mandatory Tool interface format.** Existing 3GPP/OpenAMSM OpenAPI (3.0 or 3.1, as supplied by the interface owner) may be a *source* for HTTP request/response schemas and private Provider execution details. The generic compiler-visible interface is `ToolCatalog + JSON Schema` in the already released compiler dialect. A non-HTTP Tool must not be forced to invent HTTP paths or fake OpenAPI operations.

## 2. On-disk release contents

Per-platform archive (e.g. future Linux amd64; version/name are examples, not a release claim):

```text
ca-client-tools_<version>_linux_amd64/
  ca-client-tools
  provider.yaml
  interface/
    package.json                 # connectionagent.io/interface-package/2; generated
    schemas/
      <public-input>.schema.json   # generated JSON Schema (dialect g4)
      <public-output>.schema.json  # generated JSON Schema (dialect g4)
  README.md
  CHANGELOG.md

GitHub Release:
  ca-client-tools_<version>_linux_amd64.tar.gz
  ca-client-tools_<version>_linux_arm64.tar.gz
  ca-client-tools_<version>_windows_amd64.zip
  ca-client-tools_interface_<version>.zip   # OS-neutral Studio / Compiler dependency
  SHA256SUMS
```

All compiler-visible files, including any optional `evidenceGuarantee` file, must be included in an immutable Interface Package snapshot and declared in `files[]`. **Do not require Compiler to execute the Go binary, contact a Provider process or fetch schemas over the network.**

For cross-package Schema dependencies, provide the exact external Interface Package snapshots and Dependency Lock to Compiler as separate inputs; do not copy dependent schemas into this package as unrecorded duplicates.

### Independent Interface Package ZIP (Skill Studio / Compiler)

**Required release asset:** `ca-client-tools_interface_<version>.zip` (same release tag; no OS/architecture suffix). This is the **exact same** Interface Package snapshot as each platform archive's `interface/` directory, *not* a second Studio-only ToolCatalog and not a bundle of executable code.

- The standalone ZIP has `package.json` **at the archive root**, followed by all declared `schemas/` files at their exact manifest-relative paths. No `provider.yaml`, Go binary, CLI examples, credentials, private execution binding Catalog or source checkout is required.
- Each generated interface file's **uncompressed bytes are identical** across the standalone ZIP and every platform archive's `interface/` tree, including `package.json`. The `/2` manifest carries no per-file digest; byte identity is proven by re-generation and byte comparison. The archive checksum is separate and is not a package identity.
- Generate the Interface Package **once per tagged release** from the Go-owned canonical YAML Tool definitions, validate it, and then **copy the same output directory** into all platform staging trees while packaging the standalone ZIP. Do **not** rerun a platform-dependent generator or author a Studio-specific schema.
- The independent ZIP is **versioned and immutable**: `<version>` follows the Provider release tag without `v` for asset naming, while `package.json.version` is the explicit Interface Package version; do not assume they must be equal or rewrite snapshot IDs. Both identities and the package digest must be reported faithfully.
- Release workflow includes the standalone ZIP in `dist/SHA256SUMS`, GitHub Release upload glob and release tests. It rejects an absent Interface Package generator, missing export, malformed package shape or any byte mismatch between the standalone ZIP and platform archives. **Do not publish a partial release.**
- Do not confuse this future Compiler-linkable Interface Package with the existing nondeployable `openamsm-mas-compiler-contract-v0.3.0.zip` candidate. The old candidate cannot be silently relabeled as a valid linked dependency.

**Skill Studio imports/remote acquisition:** a user may select the standalone ZIP locally, or Studio may fetch that exact asset from a **pinned GitHub Release tag** and verify its published checksum and Interface Package digest. Studio must unpack safely (bounded size/count, no path traversal, no duplicate names), validate `package.json` + export/hash closure and persist an immutable dependency snapshot/lock under its existing dependency ownership. The UI displays ToolCatalog, Capability and Schema references **read-only**. Any transitive dependency package not included in this snapshot must be provided/pinned separately; no silent network fallback or invented Schema.

**Tracking:** [Publisher release automation #31](https://github.com/odango-chan/ca-client-tools/issues/31) and [Skill Studio importer #261](https://github.com/odango-chan/ca-skill-studio-demo/issues/261).

**Current Studio gap (as checked 2026-11-23):** `ca-skill-studio-demo` currently supports upload/pinned Git of a *single* ToolCatalog YAML/JSON through `contract-acquisition.mjs`; it does not yet import a full Interface Package ZIP or build the Compiler v2.1.0 exact dependency snapshot/lock from it. Studio acquisition support is a **separate implementation task**, not a claim that uploading this ZIP already works.

### Compiler interface (`interface/package.json`)

Use the frozen **`connectionagent.io/interface-package/2`** contract. Its closed
manifest shape is `apiVersion`, `packageId`, `version`,
`languageTarget=connectionagent.io/v1.6.0`, `publisher {id, kind}`,
`dependencies[]`, `exports[]` and `files[]{path}`. There is no digest,
`sha256`, checksum, signature or trust field in the package, and every object is
`additionalProperties:false`. The authoritative definition is the Compiler
contract `contracts/2/interface-package.schema.json`; a byte-identical pinned
copy with a source note lives at `contracts/interface-package-2.schema.json` and
is enforced by `internal/interfacepkg/contract2_test.go`.

Export kinds are `capability {id, owner, callables}`, `callable {id, owner,
callableKind, effect, inputSchemaRef, outputSchemaRef, scopePolicyRef?}`,
`schema {id, owner, dialect, path, pointer?}` and optional
`evidenceGuarantee {id, owner, path}`. A Capability has **exactly one** public
Callable membership and each Callable is claimed by **exactly one** Capability;
an `observation` must have `effect=READ`. A Schema-only package (zero Capability
and zero Callable exports, at least one Schema, no `evidenceGuarantee`) is
legal. Export IDs are stable identities (the exported Schema `$id`), never
catalog file paths. The abbreviated structure of this Provider's package is:

```json
{
  "apiVersion": "connectionagent.io/interface-package/2",
  "packageId": "urn:wtlab:ca-client-tools:openamsm-sbi-interface",
  "version": "<package-version>",
  "languageTarget": "connectionagent.io/v1.6.0",
  "publisher": {"id": "urn:wtlab:ca-client-tools", "kind": "provider"},
  "dependencies": [],
  "exports": [
    {"kind": "callable", "id": "ca-client-tools.openamsm.nf.metrics.read", "owner": "ca-client-tools", "callableKind": "observation", "effect": "READ", "inputSchemaRef": "<schema-id>", "outputSchemaRef": "<schema-id>"},
    {"kind": "capability", "id": "openamsm.nf.metrics.read", "owner": "ca-client-tools", "callables": ["ca-client-tools.openamsm.nf.metrics.read"]},
    {"kind": "schema", "id": "<schema-id>", "owner": "ca-client-tools", "dialect": "g4", "path": "schemas/metrics-read-query.schema.json"}
  ],
  "files": [{"path": "schemas/metrics-read-query.schema.json"}]
}
```

The real generation emits the full closed closure; the fragment above is only a
structural sketch. The Compiler validates the package manifest against
`connectionagent.io/interface-package/2`, requires every declared `files[]` path
to be present in the immutable snapshot, rejects undeclared snapshot files, and
checks the exact dependency identity tuple
`(dependencyId, stablePackageId, version, publisher.id, publisher.kind,
languageTarget)`.
### Host runtime binding (`provider.yaml`)

**Proposed small runtime binding format, not an implemented schema.** Contains **no duplicate** input/output schemas:

```yaml
apiVersion: ca.tool-provider-runtime-binding/v1
providerId: ca-client-tools.sbi
providerVersion: <binary-release-version>
protocol: ca-client-tools.provider/v2
backendCatalogDigest: sha256:<exact-embedded-catalog-digest>
transport:
  type: stdio
  argv: [./ca-client-tools, provider, serve]
interfacePackagePath: interface
interfaceSnapshotDigest: <sha256-of-exact-interface-package-snapshot>
bindings:
  - publicCallableId: example.session.read
    backendOperationId: openamsm.smf.mas.sc.query
```

Public and private IDs in the runtime example are illustrative; actual bindings must be generated with exact reviewed IDs and valid callable identities, not inferred by string concatenation or lowercasing.

`transport.argv` is **process startup**, not one CLI command per Tool invocation. No shell expansion or arbitrary path escape. Connection uses long-lived NDJSON over stdin/stdout. Host owns the selected local package path and process configuration; sensitive credentials and private Host invocation references never appear in the public Schema or ToolCatalog.

At startup Host parses the generated `provider.yaml` with strict YAML validation (duplicate keys/unknown fields rejected), then verifies the interface snapshot digest, Provider handshake identity/version and embedded catalog digest against the generated runtime binding, and calls existing Provider v2 `catalog` with the explicit private IDs already enumerated in `bindings[]`. **No new “list all” wire method is necessary** for discovery when the release package lists exact public/private IDs. Unsupported or not-configured Tool bindings stay unavailable; a Skill requiring them is NOT_READY.

## 3. Compiler and Host consume the same publication

```text
Go canonical Tool definitions + actual handlers
             |
        release generator
             |
     +-------+-----------------+
     |                         |
Interface Package           Runtime Binding + Binary
(connectionagent.io/        (provider.yaml + Go executable)
 interface-package/2,
 JSON Schemas)
     |                         |
Compiler 3.0.0 /2           CA Agent Host deployment
 (static Skill linking)      (Tool registration, READY)
     |                         |
     +----------+--------------+
                |
          Runtime execution
                |
       Go Provider v2 invoke
```

- **Compiler:** accepts CA-SL 1.6.0 source (`connectionagent.io/v1.6.0`) and exact Interface Package `/2` dependency snapshots through `connectionagent.io/compiler-build-request/2`. It does not load the executable, evaluate runtime availability or claim Production Qualification. `build` output is `NOT_ADMITTED` until separate Host admission.
- **Host:** reads only an operator-approved local extracted Provider package, uses its Interface Package's Schema exports for registration/runtime validation, and uses the runtime-binding sidecar to start and dispatch to the Provider. The Host does not re-author Capability/Schema data.
- **Skill selection and authorization:** a registered Tool does not grant an arbitrary Skill access. Exact compiled Skill requirements and the Host's existing Root-scoped authorization still gate the call. Schema mismatch, unavailable binding and unsupported Effect fail clearly and are repaired in the next Provider release.
- **Version pinning:** the Compiler artifact records the Interface Package dependency identity tuple (no digest); the Host must load a matching installed package or refuse admission. No version solver, automatic download, Plugin manager, governance platform or duplicate catalog is needed.

## 4. Acceptance gates before calling the format implemented

1. The Go generator emits a native `connectionagent.io/interface-package/2` manifest and standalone schemas deterministically **from the same canonical YAML source**; the manifest validates against the frozen `contracts/2/interface-package.schema.json` and declares no digest/checksum/signature.
2. The real Compiler 3.0.0 `/2` (`skillc2 check`/`build`/`verify`) **actually** links a CA-SL 1.6.0 Skill against the generated Interface Package snapshot, and a legacy `v1alpha1` manifest fails closed with `API_VERSION_MISMATCH`. Compiler 3.0.0 is a freeze candidate; until its release exists this gate is **NOT_RUN** in CI.
3. The release archive includes the Go binary, both generated interface/runtime views, valid checksums; provider `initialize/catalog` agrees with `provider.yaml`. The **independent** `ca-client-tools_interface_<version>.zip` is auto-generated in the same tagged workflow, present in the GitHub Release and `SHA256SUMS`, and its uncompressed Interface Package bytes match each platform archive exactly.
4. The built Host wheel registers all selected available Tools **using the published package alone** and validates calls/outputs without Python MAS maps or manual `ToolImplementationCatalog` objects.
5. A new Tool added to the Go-owned canonical YAML catalog and released + Skill recompiled produces an unchanged Host wheel that loads it; missing Schema, duplicate ID, Effect mismatch or ungranted operation fail, not silently repaired.
6. Existing READ regression passes; Scheme C Mutation Create/Modify/Release requires an independently verified new Go Provider release with true Owner outcomes, private Run scopes and admission. Do not turn the READ-only public interface into an implied mutation-capable release.
7. Cleanly remove old Host-authored Tool catalogs/manual registration/MAS-specific Python adapters **at final Tool cutover** (ca-agent-demo#241); no lasting compatibility path.
8. Skill Studio independently imports the ZIP as a read-only locked Interface Package or fetches the exact pinned release asset; unsupported ZIP import must report unavailable rather than accidentally interpreting it as a single YAML ToolCatalog.

## 5. Non-goals

Not an OpenAPI-only interface, general-purpose schema registry, duplicate ToolCatalog, new Compiler API, runtime-capability trust authority, Plugin system, MCP transport, automatic installation platform or production-qualification proof.

## 6. Implemented boundaries (Provider 3.0.0 candidate)

The `/2` format is implemented in the Provider 3.0.0 candidate with these exact boundaries:

- **Canonical source.** `contracts/provider-bindings/v3/provider-bindings.yaml` declares the private Catalog identity `ca-client-tools.provider-bindings/v3`, `metadata.interface` with the `/2` publisher identity (`publisherId`, `publisherKind`), `spec.schemaFiles` and `spec.tools`. A Tool entry carries the public Callable ID, private `backendOperationId`, kind (`operation`/`observation`), Effect, Owner outcomes, Capability membership and Schema `$ref`s; a MUTATION entry must additionally carry `receiptSchema` and `mutation.commitProof`. `internal/catalog` validates all of it strictly.
- **Generator.** `internal/interfacepkg` and `cmd/ca-client-tools-release` emit `interface/package.json` (`connectionagent.io/interface-package/2`) and `interface/schemas/*.schema.json`, plus `provider.yaml`. JSON uses sorted keys and fixed indentation; export order and file lists are sorted. The legacy `v1alpha1` generation branch, the `ToolCatalog`/`CapabilityCatalog` wire files and the `TEST_FIXTURE_ONLY` marker were removed, not kept as a dual track. `verify` re-generates and byte-compares a staged package.
- **Published scope.** The Interface Package exports the four READ observations (`ca-client-tools.codec.nas.5gsm.decode`, `ca-client-tools.codec.ngap.n2-sm-transfer.decode`, `ca-client-tools.openamsm.nf.metrics.read`, `ca-client-tools.openamsm.smf.mas.context.read`), four one-to-one Capabilities and 8 standalone Schema sources (one query and one output Schema per Callable). The two Codec Callables are the family-level NAS 5GSM lifecycle READ and the family-level N2 SM Transfer READ from `protocol/codec`; the D1-only Codec READ of the 2.0.0 candidate is superseded, and its legacy Output Schema and 32-case conformance fixture are preserved under `testdata/legacy-d1/` as evidence only. **No MUTATION Tool is exported**: the Owner publishes no receipt/commit-proof/reconcile contract for a Provider mutation binding, so exporting one would require inventing the receipt. The typed MAS mutation callables remain Provider-runtime `Development` bindings and are documented as such, not silently qualified.
- **Provider manifest.** `provider.yaml` reports the Provider ID, the release version injected into the binary, `ca-client-tools.provider/v2`, the stdio argv, the interface path/snapshot digest, the extended backend catalog digest the running binary reports, and the exact public → private binding map. A process-level test starts the real binary and compares `initialize` identity/version/digest and the `catalog` response with `provider.yaml`.
- **Compatibility and parser boundary.** No legacy CA-SL 1.6.0 version dispatch exists; a v1alpha1 Interface Package fails `API_VERSION_MISMATCH` and a v1alpha5 BuildRequest is rejected by the Compiler. The generated package is validated against the pinned frozen `/2` schema in `internal/interfacepkg/contract2_test.go`.
- **Release workflow.** Generates the `/2` package once, stages the identical `interface/` tree into all three platform archives, publishes the standalone interface ZIP, verifies archive/ZIP identity and includes every asset in `SHA256SUMS`. The real Compiler `/2` link gate is a local/`CA_SKILLC2` gate, **NOT_RUN** in CI until Compiler 3.0.0 releases; the legacy Compiler v2.1.0 gate was removed with the deleted v1alpha1 wire.
- **Not implemented here.** Host-side package loading/registration is `ca-agent-demo#241`; Skill Studio ZIP import is `ca-skill-studio-demo#261`. This repository does not claim either. A package that passes `skillc2 check` is **consumable, not qualified**; Provider 3.0.0 formal acceptance (G0-06) is **MISSING/NOT_RUN**, and Provider 3.0.0 publication is **NOT_RUN**.

**Release boundary:** no tag, binary publish, SDK behavior or compiler compatibility claim without the exact generated assets and the Compiler `/2` gate.