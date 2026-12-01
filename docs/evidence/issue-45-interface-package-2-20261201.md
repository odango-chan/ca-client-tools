# `/2` Interface Package emission evidence (2026-12-01)

**Issues:** [ca-client-tools#45](https://github.com/odango-chan/ca-client-tools/issues/45)
(Publisher native `connectionagent.io/interface-package/2`)
**Branch:** `feat/issue-45-interface-package-2-20261201`
**Base:** `origin/main` `950067baee55e32ef7f57c92518ee6163bd8f333` (Issue #47 candidate merged as PR #48)

**Status:** IMPLEMENTED CANDIDATE / local gates PASS / CI Compiler `/2` gate
**PASS** (pinned Compiler commit built from source, linux + windows) /
Provider 2.0.0 acceptance (`G0-06`) **MISSING** / no tag, release or merge.

## 1. Frozen contract pin

The generated package is validated against the frozen Compiler `/2` schema:

| Item | Value |
|---|---|
| Source | `ca-skill-compiler` `contracts/2/interface-package.schema.json` |
| Source commit | `0edefe7` (compiler `main` at the Provider 2.0.0 hand-off; same blob on `main` at `fe8d2f9`) |
| Source blob | `f3ae1fdc161e50619401d5291b484c3b03f8c386` |
| Pinned copy | `contracts/interface-package-2.schema.json` |
| SHA-256 (exact bytes) | `2534bf6eaea7c6160747ad93ec59dd067d0209d179201167e05dfcb638239264` |
| Validator | `github.com/santhosh-tekuri/jsonschema/v6 v6.0.3` (Draft 2020-12) |

The byte identity and SHA-256 are asserted by
`internal/interfacepkg/contract2_test.go::TestGeneratedPackageMatchesFrozenContractSchema`
and the pinned-copy hash check.

## 2. Generated package (local, `dist/` is Git-ignored)

```bash
go run ./cmd/ca-client-tools-release generate \
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml \
  --out dist/interface-package-2 \
  --version 2.0.0-rc.1 --provider-version 2.0.0-rc.1
go run ./cmd/ca-client-tools-release verify \
  --catalog contracts/provider-bindings/v3/provider-bindings.yaml \
  --out dist/interface-package-2 \
  --version 2.0.0-rc.1 --provider-version 2.0.0-rc.1
```

Result: `PASS`. `dist/interface-package-2/interface/` contains exactly 7 files:
`package.json` plus six `schemas/*.schema.json`; no `tool-catalog.yaml`,
`capabilities.json`, `TEST_FIXTURE_ONLY` marker or digest field. Manifest:
`apiVersion=connectionagent.io/interface-package/2`,
`languageTarget=connectionagent.io/v1.6.0`,
`publisher={id: urn:wtlab:ca-client-tools, kind: provider}`, 3 Capability
exports, 3 Callable exports (all `observation`/`READ`), 6 Schema exports
(`dialect: g4`), `dependencies: []`, `files[]` with `{path}` only.

## 3. Test evidence

| Command | Result |
|---|---|
| `GOWORK=off go test ./... -count=1` | PASS (every package; see §4) |
| `GOWORK=off go vet ./...` | PASS |
| `GOWORK=off go build ./...` | PASS |
| `GOWORK=off gofmt -l .` | clean |

Interface Package contract tests (`internal/interfacepkg`):

- deterministic generation and exact `/2` closed shape (top-level fields,
  publisher, explicit empty dependencies, `files[]{path}`, no
  `sha256`/`digest`/`checksum`/`signature`/`trust` anywhere, export
  cardinality 3/3/6, one Callable per Capability, stable Schema identities);
- v2 Catalog rejected: the legacy v1alpha1 emission path was removed;
- validator negatives: digest field rejected, zero/two/duplicate Capability
  Callable membership rejected, observation with `MUTATION` rejected, unresolved
  Schema refs rejected, Schema-only rules (legal schema-only accepted; empty,
  evidence-only and schema+evidence rejected), publisher identity required;
- frozen-schema conformance of a generated package;
- tamper detection by `verify`.

## 4. Real Compiler `/2` gate (local `CA_SKILLC2`)

Compiler 3.0.0 has no release binary (freeze candidate), so the gate was run
against a throwaway build of the Compiler checkout's `origin/main` (`fe8d2f9`),
extracted with `git archive` outside both repositories:

```bash
git -C /path/to/ca-skill-compiler archive --format=zip --output=/tmp/c/skillc2-src.zip origin/main
# extract, then:
(cd /tmp/c/main && go build -o /tmp/c/skillc2 ./cmd/skillc2)
CA_SKILLC2=/tmp/c/skillc2 go test ./internal/interfacepkg -run TestCompiler2 -count=1 -v
```

Result: `PASS` — `skillc2 check` returns `success:true` with zero diagnostics on
the generated package, `skillc2 build` produces
`skills/inspect-nf-metrics/compiled/procedure.json`, and `skillc2 verify` accepts
the same artifact. The negative test patches only the manifest `apiVersion` to
`connectionagent.io/interface-package/v1alpha1` and the Compiler fails closed
with `API_VERSION_MISMATCH`.

**Non-claim:** a package that passes `Check`/`Build`/`Verify` is **consumable,
not qualified**. This is not Provider 2.0.0 acceptance and not G0-06 evidence;
G0-06 stays MISSING until the Provider release exists and Compiler 3.0.0
consumes the real released package.

## 5. Exact commands run in this repository

```bash
# Windows-native, GOWORK=off because a parent go.work excludes this tree.
GOWORK=off gofmt -l .
GOWORK=off go vet ./...
GOWORK=off go build ./...
GOWORK=off go test ./... -count=1
GOWORK=off go test ./internal/interfacepkg -count=1 -v
CA_SKILLC2=<skillc2> GOWORK=off go test ./internal/interfacepkg -run TestCompiler2 -count=1 -v
```

## 6. What is NOT_RUN / not claimed

- Compiler `/2` gate in GitHub Actions CI: **PASS** in both linux and windows
  jobs. `ci.yml`/`release.yml` check out the public Compiler repository at the
  pinned commit `996b536bae8583ac1481b8ad18680b0445d44740`, build `skillc2` from
  source and run `TestCompiler2` (`check`/`build`/`verify` plus the v1alpha1
  `API_VERSION_MISMATCH` negative). Compiler 3.0.0 still has no release binary;
  the pin is what makes the gate reproducible. The removed legacy Compiler
  v2.1.0 step is **not** reported as PASS.
- Provider 2.0.0 tag, release publication, PR merge: **NOT_DONE**.
- Host SR-010 integration and official Provider 2.0.0 interoperability:
  **NOT_RUN**.
- Owner package publication and Host-Context package publication: not in this
  repository's scope; no `/2` Owner or Host-Context package exists yet.
- `G0-06` Provider release acceptance: **MISSING**.
- Compiler 3.0.0 contracts are a **FREEZE_CANDIDATE**, not a released
  consumption contract; independent review (SR-013) remains open.

## 7. Design decisions

1. **`/2` is the only Interface Package wire.** The generator rejects the frozen
   v2 Catalog and emits `/2` only from the Provider 2.0.0 v3 Catalog. Keeping a
   v1alpha1 generator for the historical v1.1.0 catalog would be a dual-track
   compatibility wire the Compiler does not consume, so it was removed with its
   tests, example skill and CI step.
2. **Publisher identity is catalog data.** `/2` needs `publisher {id, kind}`;
   the v3 Catalog now declares `metadata.interface.publisherId` and
   `publisherKind` (required for v3, rejected for the frozen v2 Catalog) instead
   of the generator inventing an identity from the package id.
3. **Observation input Schema = query-context Schema.** The v3 Catalog declares
   `observation` Tools with `queryContextSchema` (there is no `inputSchema`), so
   the `/2` `inputSchemaRef` is the query-context Schema `$id`; the output is the
   declared output Schema `$id`. Non-observation Tools would use `inputSchema`.
4. **Dialect `g4`.** The exported schemas are JSON Schema Draft 2020-12, which is
   the `/2` `g4` dialect; `openapi-3.0` is not used by this package.
5. **No digest in the package.** `files[]` carries only `{path}`. The
   `provider.yaml` `interfaceSnapshotDigest` is a Host runtime-binding value
   computed over the staged bytes; it is not part of the `/2` manifest and no
   `/2` field was invented to carry it.
6. **Scope policy / evidence guarantee omitted.** The v3 Catalog declares no
   scope-policy or evidence-guarantee file for this package, so the optional
   `/2` fields/exports are omitted rather than fabricated.
