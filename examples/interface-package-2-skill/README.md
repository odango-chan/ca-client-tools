# Example CA-SL 1.6.0 skill linked against the generated /2 Interface Package

This directory is the release-acceptance consumer input for the generated
`connectionagent.io/interface-package/2` package. `ca-client-tools` publishes the
Interface Package; this Skill is a consumer fixture and is **not** part of the
Provider or the Host.

- `skills/inspect-nf-metrics/` is a CA-SL `connectionagent.io/v1.6.0` Skill that
  declares the generated Interface Package as its `ca` dependency and uses the
  `openamsm.nf.metrics.read` Capability (backed by the
  `ca-client-tools.openamsm.nf.metrics.read` observation Callable).
- `internal/interfacepkg/compiler_link_test.go` packages the generated `/2`
  Interface Package as one resolved dependency snapshot, plus this Skill, and
  runs the real `ca-skill-compiler 3.0.0` `skillc2 check` / `build` / `verify`
  commands (`CA_SKILLC2`).

The expected result is `VALIDATED / LINKED / BUILT`. `BUILT` is not a Host
admission and not a production qualification: a compiled Skill still needs Host
admission, Capability authorization, execution identity and Evidence. A package
that passes the Compiler is **consumable, not qualified**; Provider 2.0.0
acceptance (G0-06) stays MISSING.

Run the link gate locally (Compiler 3.0.0 is a freeze candidate, not released):

```bash
# Build skillc2 from a ca-skill-compiler checkout at the frozen /2 commit.
(cd /path/to/ca-skill-compiler && go build -o /tmp/skillc2 ./cmd/skillc2)
CA_SKILLC2=/tmp/skillc2 go test ./internal/interfacepkg -run 'TestCompiler2' -v
```
