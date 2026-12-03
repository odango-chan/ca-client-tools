# Work — Lifecycle Codec / CA-SL Reset (2026-12-03)

> **Current main:** 99541d9c987ca867f289b98b6ba009eafe3c23af
> **Published Provider:** v2.0.0, tag commit 2097665f8a2ae939b2b8022835d6bf9f3d8dedfc, published 2026-12-02.
> **Reset authority:** [ca-agent-next#197](https://github.com/odango-chan/ca-agent-next/issues/197)
> **Implementation issues:** [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55), [env-5gc-sim#92](https://github.com/odango-chan/env-5gc-sim/issues/92), [ca-skills#104](https://github.com/odango-chan/ca-skills/issues/104)

## 1. Current status — read this first

The Provider 2.0.0 release is real and published. It contains the first D1-only NAS 5GSM Codec READ and a 3/3 public Capability↔Callable closure. **That implementation is now a historical, superseded product boundary**, not the target for further development.

Current main also contains a separate handwritten protocol/nas5gsm package with partial Create / Modify / Release parsing and encoding. Mock AMF in env-5gc-sim has its own N2 transfer implementation. These are competing implementations and are scheduled for removal after consumers migrate.

No replacement lifecycle Codec has been merged or released yet. Do not report the reset as implemented, and do not add new consumers to the D1-only or handwritten paths.

## 2. One active target

- One Go facade: ca-client-tools/protocol/codec.
- Pinned upstream: github.com/free5gc/nas v1.3.1 and github.com/free5gc/ngap v1.2.0.
- Provider calls the facade in-process; no Python Worker / IPC.
- Mock AMF calls the same facade; no local NAS or N2 parser / encoder.
- Two public family-level READ Capability / Callable pairs:
  - protocol.nas.5gsm.decode — Create C1/C2/C3; Modify C9/CA/CB/CC/CD; Release D1/D2/D3/D4.
  - protocol.ngap.n2-sm-transfer.decode — Setup / Modify / Release Request and Response Transfer roots.
- Capability↔Callable one-to-one is per protocol family, not per message type.
- Encode helpers remain in the same Go facade for trusted Go integration; they are not Agent-facing Mutation Tools.
- Provider Interface Package target: SemVer 3.0.0 / 4 public Capability↔Callable (two query + two Codec). No v2.0.0 D1-only compatibility export or fallback.
- Provider wire protocol v2, private catalog v3, Runtime Bindings v2 and Host Artifact Channel v2 remain unchanged unless the implementation PR proves otherwise.

## 3. Qualification and protocol boundaries

Free5GC parser support does not automatically establish CA qualification. Every NAS message / IE and N2 root must record its own source support, typed projection, unsupported IE, independent vectors, bit consumption, re-encode behavior and qualification status.

The NAS lifecycle inventory includes 12 messages:
- Create: C1 Establishment Request, C2 Accept, C3 Reject.
- Modify: C9 Modification Request, CA Reject, CB Command, CC Complete, CD Command Reject.
- Release: D1 Release Request, D2 Reject, D3 Command, D4 Complete.

The N2 inventory includes:
- PDUSessionResourceSetupRequestTransfer and SetupResponseTransfer.
- PDUSessionResourceModifyRequestTransfer and ModifyResponseTransfer.
- PDUSessionResourceReleaseCommandTransfer and ReleaseResponseTransfer.

0xC9 Requested QoS and 0xCB Authorized QoS remain distinct typed profiles in one NAS Codec. 5QI is authoritative only from 0xCB. ePCO projection is decode-only / NOT_QUALIFIED when Free5GC cannot re-encode losslessly; preserve original N1 bytes and never fall back to the handwritten encoder. N2 extension additions that cannot be preserved must fail closed.

## 4. Cleanup already performed

- Closed / superseded: client issues #18 and #42; old T2 issue #47 is closed and its body now marks the D1-only result as historical.
- Closed / superseded PRs: #33, #38 and #39. PR #39's Go facade and qualification inventory may be revalidated as evidence; its Python Worker / Phase B-C split is not the target.
- Merged historical PRs #26 and #48 have supersession comments. Their tests, raw vectors and review evidence remain historical evidence only.
- Old D1-only schemas and public contract are not to be carried into the new package.
- Central design and repo-level docs are being aligned under ca-agent-next#197.

## 5. Required next implementation

1. Implement the unified Free5GC-backed Go facade and Provider 3.0.0 family-level contract under #55.
2. Preserve the raw NAS/N2 fixtures and OpenAMSM C Oracle as evidence; do not preserve a second executable codec.
3. Migrate env-5gc-sim Mock AMF under #92, then remove protocol/nas5gsm and the local N2 transfer codec.
4. Re-author the three MAS Skills in CA-SL 1.6.0 YAML under ca-skills#104.
5. Run actual Create → Modify → Release with the existing Host / Runtime and Owner MAS 1.6.0. Separate Mock tests from real Owner / SCP E2E.

## 6. Non-claims

- Provider 3.0.0 is not implemented, released or Host-accepted.
- Full NAS lifecycle and N2 root qualification is NOT_RUN.
- The merged D1-only Provider 2.0.0 does not prove Create / Modify / Release support.
- The existence of Free5GC decode functions does not prove every message / IE is qualified.
- Local C Oracle / unit tests do not prove live Owner or real 5GC E2E.
- No env-openamsm upstream files are modified.
