# Earlier qualification attempts (NOT the claimed run)

These two attempts are preserved as raw evidence of the real debugging path.
Both are **fail-closed negatives**: the Owner returned a TERMINAL receipt with
`state=UNKNOWN` and no commit proof, and no `COMMITTED` claim was made. The
claimed PASS run is the top-level evidence set produced by
`run-provider-live.sh`.

## attempt-01-wrong-bitrate-units

* What was sent: `UPN.MODIFY_QOS_DELTA` with `gfbr_ul=200`, `gfbr_dl=400`,
  `mfbr_ul=500`, `mfbr_dl=1000` (kbps-style decimal strings).
* Owner contract expects **bit/s** strings: 200/400 kbps GFBR and 500/1000 kbps
  MFBR are `200000`/`400000`/`500000`/`1000000` (Owner source comment on the
  QoS-delta input profile: `<bits/s>`).
* With values below 1000 the Owner's NAS bitrate encoder emits GFBR 0 in the N1
  PDU Session Modification Command; the Mock AMF (test peer) rejects the N1/N2
  correlation leg with `MODIFY_COMMAND_CORRELATION_FAILED`
  (`authorizedQosFlows[0].gfbrUplinkBps: bitrate 0 bps is not a representable
  parameter`).
* The Owner keeps the already-applied PFCP `Update QER` (no rollback after the
  N1/N2 leg fails, by design) but answers 502 and writes a TERMINAL `UNKNOWN`
  receipt — the correct fail-closed shape, and correctly NOT committed.
* Files: `mutation-response.json` (OWNER_ERROR/502),
  `owner-read-response.json`, `provider-*-*.json`, `pdu-info-pre.json`,
  `d63e6102…json` (Owner receipt, `state=UNKNOWN`, no `commit`), SMF window
  offsets.

## attempt-02-stale-mock-transaction

* Correct bit/s values, but the Mock AMF still held the rejected `tx-1-1`
  N1N2 transfer from attempt-01 and answered `SESSION_CONFLICT`
  (`imsi-999700000000001/6 already holds an N1N2 transfer for transaction
  tx-1-1`) before decoding the corrected command.
* A fresh lab session (and a fresh mock peer) was required; the final run does
  that.
* Files: `mutation-response.json` (OWNER_ERROR/502), `provider-*-*.json`,
  `pdu-info-pre*.json`.
