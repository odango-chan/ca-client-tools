# Release process

Status: **v1.1.0 published.** The latest stable release is
[v1.1.0](https://github.com/odango-chan/ca-client-tools/releases/tag/v1.1.0),
tag commit `69541eca7eb1513d6d991b5dd8504702fb29ea44` (tag object `b399abb`); it adds
the generated Compiler Interface Package, the runtime `provider.yaml` and the
standalone interface ZIP. [v1.0.0](https://github.com/odango-chan/ca-client-tools/releases/tag/v1.0.0)
remains the unchanged historical first stable release. Re-check the Git tag and
GitHub Release inventory immediately before any new publication.

This document defines how to build and publish CA Client Tools. The release
scope is limited to the implementation and acceptance scope recorded in
[WORK](WORK.md) and [the release package contract](tool-provider-release-package-vnext.md).

## Release scope

`v1.1.0` contains:

- The resident Provider process using only `ca-client-tools.provider/v2`.
- The single embedded production Catalog: eleven typed OpenAMSM read bindings
  and the fixed typed MAS orchestration closure.
- The canonical public Tool definitions in
  `contracts/provider-bindings/v2/provider-bindings.yaml` and their standalone
  Schema sources.
- The generated CA-SL Interface Package
  (`connectionagent.io/interface-package/v1alpha1`) and the generated runtime
  binding `provider.yaml`.
- The shared SBI transport, typed OpenAMSM adapters and the frozen local CLI v1.
- The generic SBI executor and Payload Engine implementation.
- Host-owned artifact reference/streaming integration conforming to the pinned
  `ca-host.artifact-store/v1` contract.
- The read-only Owner durable receipt / exact-original reconcile Provider
  handlers (`openamsm.smf.mas.receipt.query`, `openamsm.smf.mas.reconcile`).

The Interface Package exports **READ Tools only**. The eleven public Tools are
the eight OpenAMSM SMF MAS context queries and the three AMF/SMF metrics lists,
grouped into two Capabilities. No MUTATION Tool is exported: the Owner publishes
no receipt/commit-proof/reconcile contract for a Provider mutation binding, so a
mutation export would require an invented receipt. The typed MAS mutation
callables stay available as runtime `Development` bindings behind the private
orchestration configuration and are never claimed as production-qualified.

It does **not** claim that every generic SBI operation or every 3GPP NF is
implemented. The production Catalog contains no production genericSBI binding.
Host/Runtime continue to own callable admission, Capability authorization,
execution identity, Outcome, Evidence and Reconcile. A compiled Skill is
`NOT_ADMITTED`; `BUILT` is not a Host admission.

The binary/multipart executor and Host channel are covered by deterministic
fixtures and cross-repository Host acceptance. A real-NF multipart operation
has not been verified and must not be claimed as live-supported.

Issue [#8](https://github.com/odango-chan/ca-client-tools/issues/8) remains
open. It does not affect the current production Catalog because no production
genericSBI binding is shipped. Close it before adding a production
artifact-bearing genericSBI operation whose response media could be mixed or
otherwise non-projectable.

## Release artifacts

> **Historical v1.1.0 record.** The v1.1.0 artifacts below were the published
> v1alpha1/v1alpha5 shape. Current main emits `connectionagent.io/interface-package/2`
> and no longer generates `tool-catalog.yaml`/`capabilities.json`; the next
> release must publish the `/2` package described by the current
> [release package contract](tool-provider-release-package-vnext.md).

### Current `/2` Interface Package layout (Provider 2.0.0 candidate, not released)

A future `v2.0.0` release publishes the `/2` package described by the release
package contract and the [release readiness dossier](provider-2.0.0-release-readiness.md):

```text
interface/
  package.json            # connectionagent.io/interface-package/2, files[]{path} only
  schemas/*.schema.json   # stable Schema exports (no digest/checksum anywhere)
provider.yaml             # private Host runtime binding
runtime-bindings.yaml     # ca.tool-provider-runtime-bindings/v1, pinned Owner MAS 1.6.0
runtime/schemas/*.json    # private Owner Schema exports the v1 sidecar references
```

The `/2` generator emits the Host-facing **v1** Runtime Bindings sidecar from
the pinned Owner MAS 1.6.0 publication: 21 private MUTATION bindings plus the
receipt-query READ, with Owner identity, `hostInvocation`, `commitProof` and
`reconcile` metadata. The sidecar's Schema references are package-local
`runtime/schemas/*` exports covered by the sidecar's `files[]` digests. Those
files are private execution metadata, never public Tools; the release workflow
fails closed if the generated layout drifts from this list. The public
Interface Package stays at the frozen 4/4 READ closure.

`tool-catalog.yaml` and `capabilities.json` are no longer generated, and
`interface-package/v1alpha1` is removed. The archive listings below are the
**historical v1.1.0 record only**; do not use them to predict a current asset layout.

The tag-triggered workflow publishes:

| Target | Archive |
|---|---|
| Windows amd64 | `ca-client-tools_1.1.0_windows_amd64.zip` |
| Linux amd64 | `ca-client-tools_1.1.0_linux_amd64.tar.gz` |
| Linux arm64 | `ca-client-tools_1.1.0_linux_arm64.tar.gz` |
| OS-neutral interface | `ca-client-tools_interface_1.1.0.zip` |
| Checksums | `SHA256SUMS` |

Historical v1.1.0 platform archive layout:

Each platform archive contains:

```text
ca-client-tools_<version>_<os>_<arch>/
  ca-client-tools[.exe]
  provider.yaml
  runtime-bindings.yaml
  runtime/schemas/*.schema.json
  interface/
    package.json
    tool-catalog.yaml
    capabilities.json
    schemas/*.schema.json
  README.md
  CHANGELOG.md
```

Historical v1.1.0 archives also carried a private `runtime/schemas/` tree. The
current `/2` generator restores that private tree for the v1 Runtime Bindings
sidecar: the sidecar's bindings reference `runtime/schemas/*`, and those files
are included in every platform archive but never in the standalone Interface
Package ZIP. These Runtime-only bindings are not public Tools.

The standalone interface ZIP contains only the Interface Package, with
`package.json` at the archive root: `package.json` and `schemas/*.schema.json`.
It never contains the Go executable, `provider.yaml`, `runtime-bindings.yaml`,
the private `runtime/` tree, credentials or private backend bindings.

Requirements enforced by the workflow:

- The Interface Package is generated **once** per tagged release and the same
  directory is copied into every platform staging tree.
- Each archive's `interface/` tree, `provider.yaml`, `runtime-bindings.yaml` and
  private `runtime/` tree are byte-identical to the canonical generation; the
  standalone ZIP's uncompressed bytes are identical to every platform archive's
  `interface/` tree; and the workflow asserts the generated layout.
- `provider.yaml` identity/version/catalog digest match the binary's
  `initialize` response, and every published public binding and every
  Runtime-only binding resolves in `catalog` with the declared Effect.
- `SHA256SUMS` covers every published ZIP/TAR.GZ - the platform archives, the
  standalone interface ZIP, the independent MAS contract candidate archive when
  present - and the MAS runtime compatibility record. A generation, identity or consistency failure
  fails the whole release.

The workflow also downloads the published assets after upload and verifies
`SHA256SUMS` and the presence of all four archives.

Release binaries embed:

- `Version`: the exact semantic version tag, including the leading `v`;
- `GitCommit`: the full commit SHA from which the binary was built;
- `BuildDate`: the UTC build timestamp;
- `ProviderVersion`: the version without the leading `v`, reported by
  `initialize` and equal to `provider.yaml.providerVersion`.

The executable is both the operator CLI and the resident Provider process.
Use `ca-client-tools --version` to inspect the build identity.

## Local verification

Run from the repository root with the Go version declared in `go.mod`:

```bash
test -z "$(gofmt -l .)"
go test ./... -count=1
go test -tags providerfixture ./... -count=1
go vet ./...
go vet -tags providerfixture ./...
go vet -tags acceptance ./scripts/acceptance/
go test -race -count=1 ./internal/artifactchannel/ ./internal/provider/ ./internal/providerapp/ ./internal/sbi/executor/ ./internal/catalog/ ./internal/interfacepkg/
go test -tags providerfixture -race -count=1 ./internal/providerapp/ ./internal/catalog/ ./internal/artifactchannel/
go build ./...
```

Generate and verify the release package (current main emits the Compiler `/2`
Interface Package from the Provider 2.0.0 catalog; `.` is ignored by Git):

```bash
go run ./cmd/ca-client-tools-release generate --catalog contracts/provider-bindings/v3/provider-bindings.yaml --out /tmp/release --version 1.1.0 --provider-version 1.1.0
go run ./cmd/ca-client-tools-release verify   --catalog contracts/provider-bindings/v3/provider-bindings.yaml --out /tmp/release --version 1.1.0 --provider-version 1.1.0
```

Run the real Compiler `/2` link gate. Compiler 3.0.0 is a freeze candidate with
no release binary, so CI checks out the public Compiler repository at a pinned
commit and builds `skillc2` from source; the same command can be run locally
against a Compiler checkout (never fake a PASS):

```bash
(cd /path/to/ca-skill-compiler && go build -o /tmp/skillc2 ./cmd/skillc2)
CA_SKILLC2=/tmp/skillc2 go test ./internal/interfacepkg -run TestCompiler2 -count=1 -v
```

A package that passes `skillc2 check` is **consumable, not qualified**; Provider
2.0.0 acceptance (`G0-06`) stays MISSING. The legacy `ca-skill-compiler v2.1.0`
`build-development` gate was removed with the deleted v1alpha1/v1alpha5 wire.

Live acceptance is separate from these local gates. Use the exact procedures and
pinned inputs in the dated evidence records. Never convert a missing lab,
skipped vector or unavailable GitHub Actions job into PASS.

## Publication procedure

1. Merge the reviewed release-preparation changes into `main`.
2. Re-read this document and [WORK](WORK.md); verify the intended release scope
   and all external contract pins.
3. Confirm the required checks are green. If GitHub Actions is unavailable,
   obtain and record a fresh full local acceptance run on the exact main SHA;
   report the CI limitation separately.
4. Inspect the existing Git tags and GitHub Releases. If the intended version
   already exists, do not move, delete or reuse it; select the next available
   version. Otherwise create the annotated tag on the approved `main` commit and
   push it. Do not tag a feature branch or an unmerged PR.
5. The tag-triggered Release workflow re-runs format, unit, fixture, vet, race
   and build gates; runs the Compiler link gate; cross-compiles the production
   binaries; generates the Interface Package and `provider.yaml`; packages and
   verifies the archives; and publishes the GitHub Release with SHA-256
   checksums.
6. Verify each asset, verify `SHA256SUMS`, and run `--version` on the Windows
   and Linux amd64 binaries before announcing the release.

The release workflow accepts stable `vMAJOR.MINOR.PATCH` annotated tags only,
and rejects a tag whose commit is not already reachable from `origin/main`. It
does not publish prereleases. No tag is created by the preparation PR itself.

## MAS contract archives

Stable runtime tags with MAS packaging build the candidate from the same
tagged commit. The historical `v1.0.0` tag predates MAS packaging.
The contract package has its own version (`0.3.0`) and the stable URI
`wtlab:packages:openamsm:mas-compiler-contract`. The Owner and declared
Publisher ID is `wtlab`. Downloads currently use ca-client-tools GitHub
Release assets. A WTLab HTTPS publication base is unconfirmed and independent
of the stable URI.

- The runtime release carrying the lifecycle candidate uses package
  version `0.3.0` and carries `openamsm-mas-compiler-contract-v0.3.0.zip`.
  It contains a 22-entry draft ToolCatalog and 42 distinct JSON Schemas:
  25 inherited byte-identically from v0.2.0 plus 17 new lifecycle projections.
  It also contains the source map, plan provenance, Schema inheritance record,
  static closure, Owner outcome contract and digest manifests. The earlier
  v0.2.0 archive remains immutable and is still reproducible from its versioned
  source directory.
- Every runtime release carries `mas-runtime-compatibility.json`, which
  records the runtime tag and source commit, along with the independent
  contract version, content digest, archive SHA-256 and the release hosting it.
  `SHA256SUMS` covers this record and the runtime archives. Runtime support
  for the candidate is marked `NOT_QUALIFIED`.
- Release jobs serialize lookup and upload. An existing package version is
  reused only after downloading it and matching its exact generated bytes.
  Preserve the first release and its archive. An ambiguous, incomplete or
  different archive fails the release. If GitHub replaces a queued release
  run, dispatch the workflow again for the existing annotated tag.
- For runtime-only changes, retain the contract version. For changed payloads,
  add a new contract source version, update the generator selection and add
  version-specific validation. Retain existing versioned Schema IDs only
  where their definitions stay byte-identical. v0.3.0 reuses unchanged v0.2.0
  Schema IDs and assigns v0.3.0 IDs only to new lifecycle projections. Keep
  prior archives immutable.

The draft catalog is marked `NOT_LINKABLE` and must not be confused with the
linkable Interface Package published by this release. Exports with formal
mutation semantics require verified runtime receipts and Reconcile support.
Evidence guarantees require verified evidence producers. CapabilityContracts and
EvidenceTrustBindings are Deployment-owned. Deployment must authorize the actual
WTLab publisher principal and bind its verified credentials and scope to the
package and digest before accepting a trusted snapshot.

The archive does not change MAS admission. Host ingress correlation continues
without an extra AMF registration query, CM CONNECTED gate or generic SMF
Session ABSENT gate.

## Repository licensing

The repository is public but currently has no `LICENSE` file. Public
visibility alone does not grant an open-source license. This release does not
imply permission to reuse or redistribute the code under an open-source
license; the repository owner should select an appropriate license separately.
