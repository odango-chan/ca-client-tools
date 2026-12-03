# Retired: handwritten scoped 5GSM Codec

> **Status: SUPERSEDED / NOT AN ACTIVE API (2026-12-03).**
>
> This document formerly described the handwritten protocol/nas5gsm package. That package is not the target implementation and is not a compatibility commitment. It is scheduled for removal after env-5gc-sim migrates to the unified facade.

The only active target is the Free5GC-backed Go facade in ca-client-tools/protocol/codec, shared in-process by the Provider and Mock AMF.

The replacement exposes two family-level READ Capability / Callable pairs:
- NAS 5GSM Decode: Create C1/C2/C3, Modify C9/CA/CB/CC/CD, Release D1/D2/D3/D4.
- N2 SM Transfer Decode: Setup / Modify / Release Request and Response roots.

Do not create a separate Tool for 0xC1, 0xC9, 0xCB, 0xD1 or individual N2 roots. Capability↔Callable one-to-one is at the protocol-family level.

The replacement uses pinned Free5GC NAS v1.3.1 and NGAP v1.2.0. Provider calls the Go facade in-process; Mock AMF uses the same facade. There is no Python Worker, handwritten fallback encoder, local N2 APER codec or second Runtime.

The old implementation's raw bytes, test vectors, OpenAMSM C Oracle and historical review evidence may remain as test / audit material. They must not be used as a second executable parser or encoder.

Important semantic facts retained in the new Codec:
- 0xC9 is Requested QoS and does not provide authoritative 5QI.
- 0xCB is Authorized QoS and is the authoritative 5QI source.
- These are different typed message profiles in one NAS family-level Codec, not separate public Tools.
- ePCO projection is not re-encode eligible when Free5GC cannot round-trip it losslessly. Preserve original bytes; do not fall back to the old encoder.

See [central SR-026](https://github.com/odango-chan/ca-agent-next/blob/main/docs/SR/SR-026-Codec%E5%85%AC%E5%BC%80%E5%B7%A5%E5%85%B7%E5%8F%91%E5%B8%83.md), [ca-client-tools#55](https://github.com/odango-chan/ca-client-tools/issues/55), [env-5gc-sim#92](https://github.com/odango-chan/env-5gc-sim/issues/92) and [ca-agent-next#197](https://github.com/odango-chan/ca-agent-next/issues/197).
