| step | verdict | detail |
|---|---|---|
| session_create | PASS | createStatus=201 state=UPDATE_ACKNOWLEDGED smContextRef=1 |
| provider_start | PASS | providerId=ca-client-tools.sbi providerVersion=1.1.0-dev catalogVersion=3 |
| provider_owner_read | PASS | Owner UPN context status=AVAILABLE |
| receipt_scope_generation | INFO | scope.sessionGeneration=0 |
| mutation_provider_http | PASS | httpStatus=200 |
| mutation_observation | PASS | qos_delta_state=APPLIED n1n2_dispatched=1 qfi=1 five_qi=9 gfbr=200000/400000 mfbr=500000/1000000 |
| receipt_schema | PASS | Owner mutation-receipt/v1 + commit-proof JSON Schema |
| receipt_phase_state | PASS | phase=TERMINAL state=COMMITTED receiptId=sha256:26862f82ee7a9ad147832f485cb408a9a2660de3c4724cb788bcad8d8f83720d |
| commit_proof | PASS | commitState=COMMITTED originalInvocationId=occ-provider-live-upn-modify-qos-delta-final-01 |
| receipt_identity | PASS | owner.buildIdentity=sha256:5837a9a097a7bf0b5116199f2f9f5e2ddca0e2c2ae7fc19f2fc1ee87b55fe35b |
| owner_durable_receipt_read | PASS | direct Owner READ receiptId=sha256:26862f82ee7a9ad147832f485cb408a9a2660de3c4724cb788bcad8d8f83720d state=COMMITTED |
| provider_receipt_query_read | FAIL | MAS.RECEIPT_QUERY evidence READ: Owner 1.6.0 READ requires ue_identity/psi; Provider sends only the exact occurrence -> Owner 400 -> REMOTE_TRANSPORT_ERROR |
| provider_receipt_query_read_fixed_build_919ceac | FAIL | fixed build dd927636...: wire invoke rejected BACKEND_ARGUMENTS_INVALID before I/O (catalog binding still declares only occurrence args); Owner direct h2c read PASS receiptId=sha256:26862f82... state=COMMITTED; see receipt-query-fixed/ |
| pfcp_update_qer_52_53 | PASS | ['PFCP Session Modification Request (52)', 'PFCP Session Modification Response (53)'] QER id=1 GBR UL=200 DL=400 kbps MBR UL=500 DL=1000 kbps |
| smf_pdu_info_pre | PASS | pdu_state=active [qfi=1 5qi=9] n3_upf_teid=11938 |
| smf_pdu_info_post_modified_qos | PASS | pdu_state=active [qfi=1 5qi=9 gbr=200000/400000 mbr=500000/1000000] n3_upf_teid=11938 |
| upf_session_count_post | PASS | fivegs_upffunction_upf_sessionnbr=1 |
| release_binding | PASS | callable=UPN.DELETE_UP_SESSION httpStatus=200 code=WIRE_OK receipt_state=COMMITTED commitState=COMMITTED commitBasis=PFCP_DELETE |
| release_receipt_schema | PASS | receiptSchema=True commitProof=True |
| release_pfcp_delete_54_55 | PASS | PFCP message types=['54', '55'] |
| smf_pdu_info_after_release | INFO | pdu_state=active [qfi=1 5qi=9 gbr=200000/400000 mbr=500000/1000000] n3_upf_teid=11938 |
| upf_session_count_after_release | PASS | fivegs_upffunction_upf_sessionnbr=0 |
