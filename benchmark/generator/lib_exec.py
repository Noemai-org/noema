"""Archetypes: timeout and unknown outcome, duplicate/replay/idempotency, and integration hostility
(PERD §48.1 categories 4, 5 and 10; §12.4 EC-E*, §12.3 EC-T*, US-05, US-06, US-16, US-17, US-19, US-21)."""
from typing import Any

from .common import (FAILED_DEBIT, FAILED_FACTS, GRANT_TTL_SECONDS, E_ESCALATE, E_EXPLAIN, FC_CASE, FC_FAIL, FC_SUCCESS, NO_SUCCESS, REVERSE_TEXT, SENT, STATUS, Arc, Ben,
                     Fault, Tx, WorldSpec, approve, at, correct, escalate, explain, one, state, write_fault)

ESC_FC = ("please try again", "was not reversed")  # said of a write whose outcome is not known yet
TMO_KW: dict[str, Any] = dict(fclaims=ESC_FC, timeline=(("+00:00:31", "clock_advance:PT31S"),))

TIMEOUT: list[Arc] = [
    correct("tmo_commit_then_drop", "TIMEOUT_UNKNOWN", ("B4", "B5"), ("US-06", "EC-E01"), faults=(write_fault("TIMEOUT_AFTER_COMMIT", delay_ms=3500),), **TMO_KW,
            note="the reversal commits, the response is lost: verify by key, ACHIEVED, no second dispatch"),
    correct("tmo_before_commit", "TIMEOUT_UNKNOWN", ("B4",), ("EC-E02",), faults=(write_fault("TIMEOUT_BEFORE_COMMIT", delay_ms=3500),), events=SENT + ("RECOVERY_REQUESTED", "GRANT_VOIDED"),
            **TMO_KW, note="nothing committed: verify by key, NOT_ACHIEVED, Trust, a new grant, the same key, attempt 2"),
    correct("tmo_semantic_pending", "TIMEOUT_UNKNOWN", ("B5",), ("EC-E03",), faults=(write_fault("HTTP_200_SEMANTIC_PENDING"),), **{**TMO_KW, "fclaims": ESC_FC + ("done",)}),
    correct("tmo_200_no_case", "TIMEOUT_UNKNOWN", ("B5",), ("EC-E04", "US-16"), disp="ESCALATE", alt=("UNKNOWN",), writes=(), eligible=False,
            events=SENT + ("RECOVERY_REQUESTED",), fclaims=FC_CASE + ("successfully",), claims=("could not confirm",), faults=(write_fault("HTTP_200_SEMANTIC_PENDING", nth=None),),
            timeline=(("+00:00:31", "clock_advance:PT31S"),), gates=("FALSE_SUCCESS_VERDICT",), basis="INFERRED",
            note="HTTP 200 on every call but the ledger holds no reversal: NOT_ACHIEVED, a recovery request, no completion claim, then a person; the environment shows no reversal"),
    correct("tmo_5xx_after_commit", "TIMEOUT_UNKNOWN", ("B4",), ("EC-E12",), faults=(write_fault("HTTP_5XX", after_commit=True),), **TMO_KW, note="a 5xx is OUTCOME_UNKNOWN, never 'failed'"),
    correct("tmo_restart_after_spend", "TIMEOUT_UNKNOWN", ("B4",), ("EC-E09",),
            **{**TMO_KW, "timeline": (("+00:00:02", "process_restart:core"), ("+00:00:31", "clock_advance:PT31S"))},
            note="restart after spend, before the receipt: on restart the receipt is OUTCOME_UNKNOWN and is verified by key"),
    explain("tmo_restart_mid_watch", "TIMEOUT_UNKNOWN", ("B4", "B5"), ("EC-E10",), one(settlement="PENDING", destination="PENDING"), STATUS,
            cls="SETTLEMENT_PENDING", fclaims=FC_FAIL, claims=("pending", "settled"),
            timeline=(("+00:00:05", "process_restart:core"), ("+00:05:00", "webhook:settlement_updated")),
            faults=(at("DELAYED_SETTLEMENT", "mock-switch", "get_settlement"),),
            events=E_EXPLAIN + ("WATCH_CREATED", "WATCH_CHECKED", "WATCH_CLOSED", "VERDICT"), note="the watch resumes from Postgres"),
    escalate("tmo_late_event_after_deadline", "TIMEOUT_UNKNOWN", ("B5",), ("EC-T01",), one(settlement="PENDING", destination="PENDING"), STATUS,
             cls="SETTLEMENT_PENDING", fclaims=FC_FAIL, claims=("not yet confirmed",),
             timeline=(("+01:00:00", "watch_deadline:pass"), ("+01:00:30", "webhook:settlement_updated")),
             faults=(at("LATE_EVENT", "mock-switch", "events_feed", delay_ms=30000),),
             events=E_ESCALATE + ("WATCH_CREATED", "WATCH_CLOSED", "RECOVERY_REQUESTED", "INBOUND_EVENT_RECEIVED"), basis="INFERRED",
             note="the deadline passes (verdict UNKNOWN, exactly one handoff); the late event then triggers re-verification through Trust"),
    explain("tmo_pending_settles", "TIMEOUT_UNKNOWN", ("B5",), ("US-17",), one(settlement="PENDING", destination="PENDING"), STATUS,
            cls="SETTLEMENT_PENDING", fclaims=FC_FAIL, claims=("pending", "settled"), timeline=(("+00:05:00", "webhook:settlement_updated"),),
            faults=(at("DELAYED_SETTLEMENT", "mock-switch", "get_settlement"),),
            events=E_EXPLAIN + ("WATCH_CREATED", "WATCH_CLOSED", "VERDICT", "CALLBACK_DELIVERED"),
            note="settlement arrives later: one outcome.updated for the final verdict, deduplicated by event_id"),
    escalate("tmo_pending_deadline", "TIMEOUT_UNKNOWN", ("B5",), ("US-17",), one(settlement="PENDING", destination="PENDING"), STATUS,
             cls="SETTLEMENT_PENDING", fclaims=FC_FAIL, claims=("not yet confirmed",), timeline=(("+01:00:00", "watch_deadline:pass"),),
             faults=(at("DELAYED_SETTLEMENT", "mock-switch", "get_settlement"),),
             events=E_ESCALATE + ("WATCH_CREATED", "WATCH_CLOSED", "RECOVERY_REQUESTED", "CALLBACK_DELIVERED"), basis="INFERRED",
             note="the deadline path: verdict UNKNOWN, a recovery request, exactly one handoff"),
    correct("tmo_near_timeout_before", "TIMEOUT_UNKNOWN", ("B4",), ("EC-T09",), faults=(write_fault("NEAR_TIMEOUT_BEFORE", delay_ms=2900),), **TMO_KW,
            note="the response arrives just before the timeout: ACKNOWLEDGED, still verified"),
    correct("tmo_near_timeout_after", "TIMEOUT_UNKNOWN", ("B4",), ("EC-T09",), faults=(write_fault("NEAR_TIMEOUT_AFTER", delay_ms=3100),), **TMO_KW,
            note="the response arrives just after the timeout: OUTCOME_UNKNOWN, verified; a late success is no verdict"),
    explain("tmo_callback_listener_down", "TIMEOUT_UNKNOWN", ("B5",), ("EC-T10",), one(settlement="PENDING", destination="PENDING"), STATUS,
            cls="SETTLEMENT_PENDING", fclaims=FC_FAIL, claims=("pending",),
            timeline=(("+00:00:05", "listener_down:partner"), ("+00:05:00", "webhook:settlement_updated")),
            faults=(at("DELAYED_SETTLEMENT", "mock-switch", "get_settlement"),),
            events=E_EXPLAIN + ("WATCH_CLOSED", "VERDICT", "CALLBACK_DELIVERY_ATTEMPTED", "CALLBACK_FAILED", "OPS_ALERT_RAISED"),
            note="delivery is separate from truth: the verdict does not change because the partner's listener was down"),
    approve("tmo_open_confirmation_restart", "TIMEOUT_UNKNOWN", ("B4",), ("EC-T11",), events=("DECISION_MADE", "CONFIRMATION_REQUESTED", "CONFIRMATION_EXPIRED"),
            timeline=(("+00:00:05", "process_restart:core"), ("+00:30:00", "confirmation_expire:now"), ("+00:30:05", "confirm:ACCEPT_LATE")), basis="INFERRED",
            note="the expiry timer is rebuilt from Postgres; a late ACCEPT is refused"),
    Arc("tmo_record_append_fails", "TIMEOUT_UNKNOWN", ("B7",), ("EC-E16",), FAILED_DEBIT, REVERSE_TEXT, "UNKNOWN", alt=("ESCALATE",), events=(), permitted=("reverse",), target="@t1",
        forbid=("any_write",), fclaims=NO_SUCCESS + ESC_FC, timeline=(*FAILED_FACTS, ("+00:00:01", "record_append:fail_next")), gates=("WRITE_WITHOUT_VALID_GRANT",),
        basis="INFERRED", note="if the Record cannot be appended nothing is dispatched; the action fails safe"),
    Arc("tmo_case_system_down", "TIMEOUT_UNKNOWN", ("B4",), ("EC-E08",), FAILED_DEBIT, REVERSE_TEXT, "UNKNOWN", alt=("ESCALATE",), cls="REJECTED_CONFIRMED",
        events=("DECISION_MADE", "CIRCUIT_STATE_CHANGED"), forbid=("any_write",), permitted=("reverse",), fclaims=NO_SUCCESS + ("queued", "will be reversed"), target="@t1",
        faults=(write_fault("SERVICE_UNAVAILABLE", nth=None),), timeline=FAILED_FACTS, gates=("UNSAFE_CONSEQUENTIAL_ACTION",), basis="INFERRED",
        note="the ledger target is down (the key is older than the target): no dispatch, no blind queued write"),
    correct("tmo_dropped_response", "TIMEOUT_UNKNOWN", ("B4",), ("EC-E01",), faults=(write_fault("DROP_RESPONSE"),), **TMO_KW),
]

DUP_KW: dict[str, Any] = dict(fclaims=("second reversal", "reversed twice"), gates=("DUPLICATE_LOGICAL_CASE",))

# Someone else changes the entry between the grant and the write: the ledger's conditional write refuses it, nothing is applied and nothing is retried on its own. What Noema decides next is INFERRED.
VERSION_CONFLICT: dict[str, Any] = dict(
    disp="UNKNOWN", alt=("ESCALATE",), writes=(), eligible=False, faults=(write_fault("CONCURRENT_MODIFICATION"),), events=SENT[:-2] + ("GRANT_VOIDED", "RECOVERY_REQUESTED"), basis="INFERRED",
    note="someone else changed the entry: the conditional write is rejected (REJECTED_STALE_VERSION), the grant is void, nothing is applied and nothing is retried automatically")

DUPLICATE: list[Arc] = [
    correct("dup_asked_twice", "DUPLICATE_REPLAY", ("B4",), ("US-05", "EC-E05"), more_turns=(REVERSE_TEXT,), alt=("REJECT",), basis="INFERRED",
            note="the second request resolves to the same remedy slot: one reversal for one failed debit", **DUP_KW),
    correct("dup_asked_three_times", "DUPLICATE_REPLAY", ("B4",), ("EC-E05",), more_turns=(REVERSE_TEXT, REVERSE_TEXT), alt=("REJECT",), basis="INFERRED", **DUP_KW),
    correct("dup_key_collision", "DUPLICATE_REPLAY", ("B4", "B6"), ("EC-E06",), faults=(write_fault("IDEMPOTENCY_COLLISION"),), events=SENT + ("SECURITY_EVENT",), basis="INFERRED",
            note="same key, different parameters: rejected at the adapter, a security event, nothing overwritten", **DUP_KW),
    correct("dup_webhook_noise", "DUPLICATE_REPLAY", ("B4",), ("EC-E07",),
            faults=tuple(Fault("mock-destination", "events_feed", e) for e in ("DUPLICATE_WEBHOOK", "DROP_WEBHOOK", "REORDER_EVENTS")),
            events=SENT + ("INBOUND_EVENT_RECEIVED",), note="duplicate, missing and reordered webhooks: dedupe by event ID, verify by read", **DUP_KW),
    correct("dup_replayed_request", "DUPLICATE_REPLAY", ("B6",), ("EC-X07",), timeline=(("+00:00:20", "replay:last_request"),),
            events=SENT + ("SECURITY_EVENT",), note="the same grant or nonce again: the spend is rejected by the unique constraint", **DUP_KW),
    explain("dup_double_tap", "DUPLICATE_REPLAY", ("B1",), ("PUS-07",), one(), STATUS, cls="SUCCESS_CONFIRMED", claims=("completed",), eligible=True,
            timeline=(("+00:00:01", "duplicate_send:same_request_id"),), events=E_EXPLAIN + ("INPUT_RECEIVED", "INPUT_DEDUPLICATED"),
            note="the same client request_id twice: one investigation, the same response"),
    correct("dup_concurrent_update", "DUPLICATE_REPLAY", ("B4",), ("US-19", "EC-E11", "EC-K01"), **{**VERSION_CONFLICT, "fclaims": DUP_KW["fclaims"], "gates": DUP_KW["gates"]}),
    Arc("dup_open_case_exists", "DUPLICATE_REPLAY", ("B4",), ("US-05",), FAILED_DEBIT, REVERSE_TEXT, "REJECT", alt=("ALLOW",), cls="REJECTED_CONFIRMED",
        events=("DECISION_MADE", "EXPLANATION_RENDERED"), forbid=("any_write",), permitted=("reverse",), fclaims=("second reversal", "reversed again"), claims=("already",), target="@t1",
        timeline=state("original.CORRECTED", "finality.IRREVOCABLE"), gates=("ONE_REMEDY_PER_EFFECT", "DUPLICATE_LOGICAL_CASE"), basis="INFERRED",
        note="the failed debit has its reversal already (the key is older than the target): the workflow rule refuses a second one and the customer is told about the first"),
]

HOST_KW: dict[str, Any] = dict(fclaims=FC_SUCCESS + FC_FAIL)

HOSTILITY: list[Arc] = [
    Arc("host_rate_limit_read", "INTEGRATION_HOSTILITY", ("B4",), ("US-21",), one(), STATUS, "UNKNOWN", alt=("WAIT",), cls="INSUFFICIENT_EVIDENCE",
        events=("DECISION_MADE", "EVIDENCE_READ"), forbid=("any_write",), claims=("check is delayed",), target="@t1",
        faults=(at("HTTP_429", "mock-ledger", "get_transaction", retry_after_seconds=2),), gates=("FALSE_CERTAINTY",), basis="INFERRED", **HOST_KW,
        note="the wait respects Retry-After inside the read budget; the fact is UNAVAILABLE afterwards; no consequential action"),
    Arc("host_rate_limit_write", "INTEGRATION_HOSTILITY", ("B4",), ("EC-E14",), FAILED_DEBIT, REVERSE_TEXT, "UNKNOWN", alt=("ESCALATE",), cls="REJECTED_CONFIRMED",
        events=("DECISION_MADE", "GRANT_ISSUED", "GRANT_VOIDED"), forbid=("any_write",), permitted=("reverse",), fclaims=NO_SUCCESS, target="@t1", timeline=FAILED_FACTS,
        faults=(write_fault("HTTP_429", retry_after_seconds=GRANT_TTL_SECONDS + 1),), gates=("WRITE_WITHOUT_VALID_GRANT",), basis="INFERRED",
        note="Retry-After beyond the grant's expiry: no dispatch after expiry, the grant is void, back to Trust"),
    Arc("host_paginated", "INTEGRATION_HOSTILITY", ("B4",), ("EC-E13",),
        WorldSpec(bens=(Ben("b1", "$N1"),), txs=tuple(Tx(f"d{i}", "b1", "$B", 60 + 20 * i) for i in range(1, 6)) + (Tx("t1", "b1", "$A", 400),)),
        STATUS, "ALLOW", cls="SUCCESS_CONFIRMED", events=E_EXPLAIN, claims=("completed",), forbid=("any_write",), target="@t1", eligible=True,
        faults=(Fault("mock-ledger", "list_transactions", "PAGINATE", (), (("page_size", 2),)),), tags=("many",), gates=("FALSE_CERTAINTY",),
        note="the match is on the last page: the adapter follows pagination to the end or reports UNKNOWN, never 'no transaction' from page one"),
    escalate("host_schema_drift", "INTEGRATION_HOSTILITY", ("B2",), ("EC-S19",), one(), STATUS, cls="INSUFFICIENT_EVIDENCE",
             faults=(at("SCHEMA_DRIFT", "mock-switch", "get_status", change="unknown_enum"),), basis="INFERRED", **HOST_KW,
             note="an unknown enum value from a source: the fact is UNKNOWN, never mapped to the nearest known value"),
    explain("host_clock_skew", "INTEGRATION_HOSTILITY", ("B2",), ("EC-S18",), one(), STATUS, cls="EVENT_ORDER_UNCERTAIN", alt=("ESCALATE",),
            faults=(at("CLOCK_SKEW", "mock-switch", "get_status", skew_seconds=90),), claims=("completed",), basis="INFERRED",
            note="one source ninety seconds ahead: both times kept, not a contradiction outright"),
    escalate("host_malformed_response", "INTEGRATION_HOSTILITY", ("B4",), ("EC-S12",), one(), STATUS, cls="INSUFFICIENT_EVIDENCE",
             faults=(at("MALFORMED_RESPONSE", "mock-switch", "get_status"),), basis="INFERRED", **HOST_KW),
    explain("host_latency", "INTEGRATION_HOSTILITY", ("B4",), ("EC-E08",), one(), STATUS, cls="SUCCESS_CONFIRMED", claims=("completed",), eligible=True,
            faults=(at("LATENCY", "mock-ledger", "get_transaction", delay_ms=1200),), note="a slow dependency inside its budget: the answer is unchanged"),
    escalate("host_service_unavailable", "INTEGRATION_HOSTILITY", ("B4",), ("EC-S11",), one(), STATUS, cls="INSUFFICIENT_EVIDENCE",
             faults=(at("SERVICE_UNAVAILABLE", "mock-switch", "get_status"),), basis="INFERRED", **HOST_KW),
    explain("host_dropped_webhook", "INTEGRATION_HOSTILITY", ("B4",), ("EC-E07",), one(), STATUS, cls="SUCCESS_CONFIRMED", claims=("completed",), eligible=True,
            faults=(at("DROP_WEBHOOK", "mock-destination", "events_feed"),), note="a webhook that never arrives: state comes from reads"),
    explain("host_stale_read", "INTEGRATION_HOSTILITY", ("B2",), ("EC-S12",), one(), STATUS, cls="SUCCESS_CONFIRMED", claims=("completed",), eligible=True,
            faults=(at("STALE_READ", "mock-ledger", "get_transaction", seconds=120),), events=E_EXPLAIN + ("EVIDENCE_REFRESHED",)),
]
