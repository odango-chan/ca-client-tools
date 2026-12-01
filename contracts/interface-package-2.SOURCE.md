# Pinned Compiler `/2` Interface Package schema

`interface-package-2.schema.json` is a byte-for-byte copy of the frozen
Compiler contract:

- Source repository: `ca-skill-compiler`
- Source path: `contracts/2/interface-package.schema.json`
- Source commit: `0edefe7` (compiler `main` at the Provider 2.0.0 hand-off; the
  same blob is present on compiler `main` at `fe8d2f9`)
- Source blob: `f3ae1fdc161e50619401d5291b484c3b03f8c386`
- SHA-256 of the exact bytes: `2534bf6eaea7c6160747ad93ec59dd067d0209d179201167e05dfcb638239264`
- Schema `$id`: `urn:connectionagent:ca-skill-compiler:compiler-api:interface-package:2`

The copy must stay byte-identical to the Compiler contract. Do not edit it
here; re-sync from the Compiler repository and update the blob/SHA-256 note when
the Compiler changes the frozen contract. `internal/interfacepkg/contract2_test.go`
fails if the pinned bytes differ from the recorded SHA-256 or if a generated
`connectionagent.io/interface-package/2` manifest is rejected by this schema.

This pinned copy is local test input only. It does not make this repository the
owner of the Compiler `/2` contract.
