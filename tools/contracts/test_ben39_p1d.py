"""BEN-39 P1d (A1490 D3, D7, D13, D14; OD-P-228, A1507, A1518; A1089; REQ-AUD-001; AGENT-15): record-event.v6, the Mode 2 event types.
Each test names the rule it proves. SYNTHETIC values only (AGENT-25)."""
import copy
import hashlib
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
V5_SHA256 = "c010e4dffc529b0412cee7ec3b862dce3488d095b1b55d1263fed3352d473827"
# A1828: a new record-event.v4 minor is copied byte for byte into v5 and v6 as an additive minor in the same pull request. v5's pin stays the
# same hash: the test strips this reviewed list from v5 and compares what is left to V5_SHA256. Each entry names its minor, its ruling, the JSON
# Pointer it touches and exactly what the minor added there (see strip_additive_minors). Nothing else may differ from the pinned bytes.
V5_ADDITIVE_MINORS = (
    ("kind", "REC-07, REQ-AUD-007", "/$defs/SecurityKind/enum", "item", "ANCHOR_CORRECTED"),
    ("4.7", "A1530, A1586, A1828", "/description", "text",
     " Minor 4.7 (A1530, A1586; AGENT-15, in place; [REC] until a decision record adopts it): GrantVoidedPayload gains the optional principal_ref,"
     " a PrincipalId, the verified principal a void belongs to, so that a rule that counts distinct principals never counts a service or a session;"
     " the writer of GRANT_VOIDED now writes 4.7. A GRANT_VOIDED event of 4.5 has no principal_ref and stays valid. The 4.0 to 4.6 content is unchanged."),
    ("4.7", "A1530, A1586, A1828", "/$defs/GrantVoidedPayload/description", "text", ", minor 4.7 for principal_ref"),
    ("4.7", "A1530, A1586, A1828", "/$defs/GrantVoidedPayload/description", "text",
     "Minor 4.7 (A1530, A1586; AGENT-15): principal_ref is the verified principal the grant was issued for, a PrincipalId as the enterprise's IdP"
     " session asserted it (INV-12); it is never a session, never a service and never the event's writer, which is why the event's own actor, a"
     " service, cannot stand in for it. It is optional: a 4.5 event has none and stays valid, and a tripwire rule that reads a GRANT_VOIDED event"
     " with none does not fire (A1530). "),
    ("4.7", "A1530, A1586, A1828", "/$defs/GrantVoidedPayload/properties/principal_ref", "member",
     {"$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"}),
    ("4.8", "A1548, A1828", "/description", "text",
     " Minor 4.8 (A1548; AGENT-15, in place): the payload of CIRCUIT_STATE_CHANGED (the tenant is the event's own tenant_id), as the"
     " definition CircuitStateChangedPayload, with the definitions CircuitState and CircuitChangeReason (a closed enum of the five"
     " changes a circuit breaker makes); a writer of the type puts 4.8 on its event. The 4.0 to 4.7 content is unchanged. record-event.v5"
     " carries the same three definitions byte for byte (A1062)."),
    ("4.8", "A1548, A1828", "/$defs/CircuitState", "member", json.loads(r'''{
         "description": "The state of one circuit breaker of a capability of a tenant (PERD REQ-CAP-003; SoT §43.8): CLOSED lets calls through and counts them, OPEN lets none through, HALF_OPEN lets one probe through. Minor 4.8 of record-event.v4 (A1548).",
         "type": "string",
         "enum": [
             "CLOSED",
             "OPEN",
             "HALF_OPEN"
         ]
     }''')),
    ("4.8", "A1548, A1828", "/$defs/CircuitChangeReason", "member", json.loads(r'''{
         "description": "Why a circuit changed state; carried by CIRCUIT_STATE_CHANGED only. A closed enum (A1548): one value per change the breaker makes, and no other. ERROR_RATE_REACHED: CLOSED to OPEN, the calls settled in the window reached the minimum number of calls and their failure ratio reached the capability's declared error rate. COOLDOWN_ELAPSED: OPEN to HALF_OPEN, the cooldown passed and one probe may go. PROBE_SUCCEEDED: HALF_OPEN to CLOSED, the probe succeeded. PROBE_FAILED: HALF_OPEN to OPEN, the probe failed. CHANGE_NOT_RECORDED: HALF_OPEN or CLOSED to OPEN, the change into the state named in from_state could not be appended to the Record, so it was undone before it let any call through (fail closed); from_state is that unrecorded state. Minor 4.8 of record-event.v4 (A1548).",
         "type": "string",
         "enum": [
             "ERROR_RATE_REACHED",
             "COOLDOWN_ELAPSED",
             "PROBE_SUCCEEDED",
             "PROBE_FAILED",
             "CHANGE_NOT_RECORDED"
         ]
     }''')),
    ("4.8", "A1548, A1828", "/$defs/CircuitStateChangedPayload", "member", json.loads(r'''{
         "description": "The payload of a CIRCUIT_STATE_CHANGED event: the circuit breaker of one capability of one tenant changed state (A1548; PERD REQ-CAP-003, EC-E08; SoT §43.8). Minor 4.8 of record-event.v4 (AGENT-15; the payload is not part of the hashed event body, only its hash is, so no event that exists stops validating). The tenant is the event's own tenant_id, which every event carries in its signed body; the payload does not repeat it, because a tenant_id inside a served payload is never served (A1110, SR's condition 2). capability_id is the capability whose descriptor limits the breaker uses (one breaker per tenant and capability, write or read). from_state and to_state are the change and reason names it (CircuitChangeReason); each reason admits only its own change. window_calls and window_failures are the calls the change counted and how many of them failed: for ERROR_RATE_REACHED the calls settled in the window when it opened (at least one failed, and window_failures is never more than window_calls); for a probe, the one probe (1 and 0 when it succeeded, 1 and 1 when it failed); 0 and 0 for COOLDOWN_ELAPSED and CHANGE_NOT_RECORDED, which count no call. The breaker's state is held in memory and is protection, not a fact: Postgres stays the only authority (INV-30), and this event is the history of the changes, not their source. No target data is carried: no target identifier, address, error text, request or response (A1548; AGENT-09, AGENT-13), and no amount or currency (INV-05).",
         "type": "object",
         "properties": {
             "capability_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
             },
             "from_state": {
                 "$ref": "#/$defs/CircuitState"
             },
             "to_state": {
                 "$ref": "#/$defs/CircuitState"
             },
             "reason": {
                 "$ref": "#/$defs/CircuitChangeReason"
             },
             "window_calls": {
                 "description": "The number of calls the change counted (see the definition).",
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             },
             "window_failures": {
                 "description": "How many of window_calls failed (see the definition).",
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             }
         },
         "required": [
             "capability_id",
             "from_state",
             "to_state",
             "reason",
             "window_calls",
             "window_failures"
         ],
         "additionalProperties": false,
         "allOf": [
             {
                 "if": {
                     "properties": {
                         "reason": {
                             "const": "ERROR_RATE_REACHED"
                         }
                     },
                     "required": [
                         "reason"
                     ]
                 },
                 "then": {
                     "properties": {
                         "from_state": {
                             "const": "CLOSED"
                         },
                         "to_state": {
                             "const": "OPEN"
                         },
                         "window_calls": {
                             "minimum": 1
                         },
                         "window_failures": {
                             "minimum": 1
                         }
                     }
                 }
             },
             {
                 "if": {
                     "properties": {
                         "reason": {
                             "const": "COOLDOWN_ELAPSED"
                         }
                     },
                     "required": [
                         "reason"
                     ]
                 },
                 "then": {
                     "properties": {
                         "from_state": {
                             "const": "OPEN"
                         },
                         "to_state": {
                             "const": "HALF_OPEN"
                         },
                         "window_calls": {
                             "const": 0
                         },
                         "window_failures": {
                             "const": 0
                         }
                     }
                 }
             },
             {
                 "if": {
                     "properties": {
                         "reason": {
                             "const": "PROBE_SUCCEEDED"
                         }
                     },
                     "required": [
                         "reason"
                     ]
                 },
                 "then": {
                     "properties": {
                         "from_state": {
                             "const": "HALF_OPEN"
                         },
                         "to_state": {
                             "const": "CLOSED"
                         },
                         "window_calls": {
                             "const": 1
                         },
                         "window_failures": {
                             "const": 0
                         }
                     }
                 }
             },
             {
                 "if": {
                     "properties": {
                         "reason": {
                             "const": "PROBE_FAILED"
                         }
                     },
                     "required": [
                         "reason"
                     ]
                 },
                 "then": {
                     "properties": {
                         "from_state": {
                             "const": "HALF_OPEN"
                         },
                         "to_state": {
                             "const": "OPEN"
                         },
                         "window_calls": {
                             "const": 1
                         },
                         "window_failures": {
                             "const": 1
                         }
                     }
                 }
             },
             {
                 "if": {
                     "properties": {
                         "reason": {
                             "const": "CHANGE_NOT_RECORDED"
                         }
                     },
                     "required": [
                         "reason"
                     ]
                 },
                 "then": {
                     "properties": {
                         "from_state": {
                             "enum": [
                                 "HALF_OPEN",
                                 "CLOSED"
                             ]
                         },
                         "to_state": {
                             "const": "OPEN"
                         },
                         "window_calls": {
                             "const": 0
                         },
                         "window_failures": {
                             "const": 0
                         }
                     }
                 }
             }
         ]
     }''')),
    ("4.9", "A1768, A1828", "/description", "text",
     " Minor 4.9 (A1768, Interim; AGENT-15, additive; EXE-13): a new event type, TRIPWIRE_FIRED, the last of RecordEventType, with its"
     " payload TripwireFiredPayload. A tripwire rule of the pack fired and Execution engaged its brake scope (REQ-EXE-008, REQ-OPS-002);"
     " INCIDENT_OPENED is not stretched to carry it (A1768). The event carries the rule id, the signal, the scope kind and reference, the"
     " verified principal where the scope is a principal, and the hash of the rules document; the time is the event's own at and the"
     " tenant its own tenant_id. No threshold, count or window is carried (AGENT-16). The type is not in record-event.v3, so no v3 event"
     " changes; no event of the type existed before, so no stored event is invalidated. record-event.v5 carries the same type and"
     " definition byte for byte (A1062)."),
    ("4.9", "A1768, A1828", "/$defs/RecordEventType/enum", "item", "TRIPWIRE_FIRED"),
    ("4.9", "A1768, A1828", "/$defs/TripwireFiredPayload", "member", json.loads(r'''{
         "description": "The payload of a TRIPWIRE_FIRED event: a tripwire rule of the pack fired and its brake scope was engaged (EXE-13; REQ-EXE-008, REQ-OPS-002; A1768, Interim; A1721, A1529, A1530). Minor 4.9 of record-event.v4 (AGENT-15). Written by Execution (core-execution, A1002), after the engage: a brake that could not be recorded stays engaged, and the tripwire never clears one (A799). rule_id is the id of the rule in the pack's tripwire document; signal is the signal the rule counts, one a verified session carries (A1721); scope_kind and scope_ref name the scope engaged, a capability (scope_ref is its id) or a principal (scope_ref is its brake key), never the tenant (A1529); principal_ref is the verified principal, a PrincipalId as the enterprise's IdP session asserted it (INV-12), present exactly when the scope is a principal (a principal-scoped rule is still refused at load, A1768, so no writer reaches that form today); rules_hash is the sha256 of the tripwire document the rule was loaded from, as the pack manifest pinned it. The time is the event's own at and the tenant the event's own tenant_id, both in its signed body, so the payload repeats neither. No threshold, count, window or number of principals (AGENT-16, A1768). No free text.",
         "type": "object",
         "properties": {
             "rule_id": {
                 "description": "The rule's id in the pack's tripwire document (packs/schemas/tripwires.v1.json).",
                 "type": "string",
                 "pattern": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$",
                 "maxLength": 80
             },
             "signal": {
                 "description": "The signal the rule counts: only a signal whose events name a verified principal (A1721, A1530); today the stale-version void.",
                 "type": "string",
                 "enum": [
                     "STALE_VERSION_REJECTIONS"
                 ]
             },
             "scope_kind": {
                 "description": "The kind of the scope engaged: a capability or a principal, never the tenant (A1529).",
                 "type": "string",
                 "enum": [
                     "CAPABILITY",
                     "PRINCIPAL"
                 ]
             },
             "scope_ref": {
                 "description": "The scope's reference: a capability id for CAPABILITY, a PrincipalId for PRINCIPAL.",
                 "type": "string",
                 "pattern": "^([a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+|usr_[0-9A-Za-z]{2,32})$",
                 "maxLength": 80
             },
             "principal_ref": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"
             },
             "rules_hash": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
             }
         },
         "required": [
             "rule_id",
             "signal",
             "scope_kind",
             "scope_ref",
             "rules_hash"
         ],
         "if": {
             "properties": {
                 "scope_kind": {
                     "const": "PRINCIPAL"
                 }
             },
             "required": [
                 "scope_kind"
             ]
         },
         "then": {
             "required": [
                 "principal_ref"
             ]
         },
         "else": {
             "not": {
                 "anyOf": [
                     {
                         "required": [
                             "principal_ref"
                         ]
                     }
                 ]
             }
         },
         "additionalProperties": false
     }''')),
    ("4.10", "A1593, A1828", "/description", "text",
     " Minor 4.10 (A1593, A1546, A1752, A1754, Interim; AGENT-15, additive; TRU-08): the payload of POLICY_EVALUATED, as the definition"
     " PolicyEvaluatedPayload. The type is in record-event since v1 and no minor defined what it carries. One event stands for one policy"
     " version the decision applied: the policy, its version, the IDs of the rules of that version that applied and the reasons those"
     " rules state (REQ-TRU-005, REQ-AUD-001; INV-09). No event type is added. The payload is not part of the hashed event body, only its"
     " hash is, so an event of the type recorded as 3.0 stays valid. record-event.v5 carries the same definition byte for byte (A1062)."),
    ("4.10", "A1593, A1828", "/$defs/PolicyEvaluatedPayload", "member", json.loads(r'''{
         "description": "The payload of a POLICY_EVALUATED event: the rules of one policy version that the decision applied (TRU-08; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09; A1593, A1546, A1752, A1754, Interim). Minor 4.10 of record-event.v4 (AGENT-15): the payload is not part of the hashed event body, only its hash is, so no event that exists stops validating. Written by Trust (core-trust) in the decision's own transaction, before DECISION_MADE; the decision is the event's own object_ref. One event stands for one policy version, so a decision that applied rules of two versions has two events and no reader guesses which rule came from which version; a decision that applied no rule has none. policy_id is the policy; policy_version is that policy's version, written \"<policy_id>@<version>\" as the Decision Record and the grant write it; rule_ids are the rules of that version that applied, at least one; reason_codes are the reasons those rules state, never the decision's own reasons, and the member is absent when no rule states one. The writer sorts both lists and names its own policy_id in policy_version; JSON Schema cannot say either, so the writer's tests do. No outcome (DECISION_MADE carries it), no time and no tenant (the event's own), no free text (AGENT-09, AGENT-13).",
         "type": "object",
         "properties": {
             "policy_id": {
                 "description": "The policy (policy-version.v1 policy_id).",
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
             },
             "policy_version": {
                 "description": "The policy version the rules are of, \"<policy_id>@<version>\" (decision-record.v3 policy_version).",
                 "type": "string",
                 "pattern": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)*@[0-9]+\\.[0-9]+(\\.[0-9]+)?$"
             },
             "rule_ids": {
                 "description": "The IDs of the rules of this version that applied (policy-rule.v2 rule_id), at least one, each once.",
                 "type": "array",
                 "items": {
                     "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
                 },
                 "minItems": 1,
                 "uniqueItems": true
             },
             "reason_codes": {
                 "description": "The reasons those rules state (policy-rule.v2 reason_code), each once; absent when none states one.",
                 "type": "array",
                 "items": {
                     "description": "Tier 1: a core code (closed list). Tier 2: a pack code <vertical>.reason.<name> from the pack's catalogue. A pack code can never equal a core code, because core codes are upper-case. Whether a pack code is in the catalogue and in the pack's namespace is checked by core and packcheck.",
                     "oneOf": [
                         {
                             "$ref": "https://contracts.noema.invalid/enums.v3.json#/$defs/CoreReasonCode"
                         },
                         {
                             "type": "string",
                             "pattern": "^[a-z][a-z0-9]*\\.reason\\.[a-z][a-z0-9_]*$"
                         }
                     ]
                 },
                 "minItems": 1,
                 "uniqueItems": true
             }
         },
         "required": [
             "policy_id",
             "policy_version",
             "rule_ids"
         ],
         "additionalProperties": false
     }''')),
    ("4.11", "A205, A1828", "/description", "text",
     " Minor 4.11 (A205 Q4, Interim; AGENT-15, additive; TRU-14): a new event type, TRUST_REFUSED, the last of RecordEventType, with its"
     " payload TrustRefusedPayload. Trust refused the request: the decision that refused and its reason codes (REQ-TRU-001, REQ-TRU-002)."
     " It stands beside DECISION_MADE in the decision's own transaction and never in place of it. The type is not in record-event.v3, so"
     " no v3 event changes; no event of the type existed before, so no stored event is invalidated. record-event.v5 carries the same type"
     " and definition byte for byte (A1062)."),
    ("4.11", "A205, A1828", "/$defs/RecordEventType/enum", "item", "TRUST_REFUSED"),
    # the definition as 4.14 (A2285) left it: its reason list is that of enums.v5
    ("4.11", "A205, A1828", "/$defs/TrustRefusedPayload", "member", json.loads(r'''{
         "description": "The payload of a TRUST_REFUSED event: Trust refused the request (TRU-14; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; A205 Q4, Interim). Minor 4.11 of record-event.v4 (AGENT-15); its reason list is that of minor 4.14 (A2285). Written by Trust (core-trust) in the decision's own transaction, beside DECISION_MADE and never in place of it, once for each recorded decision whose outcome is REJECT, the outcome PERD 23.1 defines as not permitted; no other outcome has one. decision_id is that decision, the event's own object_ref; reason_codes are its reasons. No source names the members, so they are the minimum: no gate step, no outcome (DECISION_MADE carries it), no principal, target or capability, no time and no tenant (the event's own), no free text (AGENT-09, AGENT-13).",
         "type": "object",
         "properties": {
             "decision_id": {
                 "description": "The decision that refused (decision-record.v3 decision_id).",
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/DecisionId"
             },
             "reason_codes": {
                 "description": "The reasons of the refusal, as the Decision Record and DECISION_MADE state them (decision-record.v3 reason_codes): at least one, each once.",
                 "type": "array",
                 "items": {
                     "description": "Tier 1: a core code (closed list). Tier 2: a pack code <vertical>.reason.<name> from the pack's catalogue. A pack code can never equal a core code, because core codes are upper-case. Whether a pack code is in the catalogue and in the pack's namespace is checked by core and packcheck.",
                     "oneOf": [
                         {
                             "$ref": "https://contracts.noema.invalid/enums.v5.json#/$defs/CoreReasonCode"
                         },
                         {
                             "type": "string",
                             "pattern": "^[a-z][a-z0-9]*\\.reason\\.[a-z][a-z0-9_]*$"
                         }
                     ]
                 },
                 "minItems": 1,
                 "uniqueItems": true
             }
         },
         "required": [
             "decision_id",
             "reason_codes"
         ],
         "additionalProperties": false
     }''')),
    ("4.12", "A1862, A1828", "/description", "text",
     " Minor 4.12 (A1862, A1887, Interim; AGENT-15, additive; TRU-06): the payload of SLA_EVALUATED, as the definition"
     " SlaEvaluatedPayload, which is sla-evaluated-payload.v2: the clock, its label, its phase and its times, and no owner queue,"
     " priority or re-route (REQ-TRU-006, REQ-AUD-001). The type is in record-event since v1 and no minor defined what it carries. No"
     " event type is added. The payload is not part of the hashed event body, only its hash is, so an event of the type recorded as 3.0"
     " stays valid. record-event.v5 carries the same definition byte for byte (A1062)."),
    ("4.12", "A1862, A1828", "/$defs/SlaEvaluatedPayload", "member", json.loads(r'''{
         "description": "The payload of an SLA_EVALUATED event: one evaluation of one clock (TRU-06; REQ-TRU-006, REQ-AUD-001; INV-16; A1862, A1887, Interim). Minor 4.12 of record-event.v4 (AGENT-15): the payload is not part of the hashed event body, only its hash is, so no event that exists stops validating. It is sla-evaluated-payload.v2. Written by Trust (core-trust), one event for each clock the decision evaluated, in the decision's own transaction and before DECISION_MADE; the event's own object_ref is the correlation. It names no owner queue, no priority and no re-route: priority routing stays in the pack and is not recorded. Times are Unix seconds. A clock whose anchor event has not happened (NOT_STARTED) has elapsed 0 and no started_at, deadline_at or remaining; any other phase has all three. label says SYNTHETIC until counsel validates the clock (SoT 50.2, AGENT-25).",
         "type": "object",
         "properties": {
             "clock_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
             },
             "label": {
                 "type": "string",
                 "enum": [
                     "SYNTHETIC",
                     "VALIDATED"
                 ]
             },
             "phase": {
                 "type": "string",
                 "enum": [
                     "NOT_STARTED",
                     "RUNNING",
                     "AT_RISK",
                     "BREACHED"
                 ]
             },
             "started_at": {
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             },
             "deadline_at": {
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             },
             "elapsed": {
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             },
             "remaining": {
                 "type": "integer",
                 "minimum": 0,
                 "maximum": 9007199254740991
             }
         },
         "required": [
             "clock_id",
             "label",
             "phase",
             "elapsed"
         ],
         "additionalProperties": false,
         "if": {
             "properties": {
                 "phase": {
                     "const": "NOT_STARTED"
                 }
             },
             "required": [
                 "phase"
             ]
         },
         "then": {
             "properties": {
                 "elapsed": {
                     "const": 0
                 }
             },
             "not": {
                 "anyOf": [
                     {
                         "required": [
                             "started_at"
                         ]
                     },
                     {
                         "required": [
                             "deadline_at"
                         ]
                     },
                     {
                         "required": [
                             "remaining"
                         ]
                     }
                 ]
             }
         },
         "else": {
             "required": [
                 "started_at",
                 "deadline_at",
                 "remaining"
             ]
         }
     }''')),
    ("4.13", "A1891, A1828", "/description", "text",
     " Minor 4.13 (A1879, A1891, Interim; AGENT-15, additive; EXE-18): a new event type, HANDOFF_OPENED, the last of RecordEventType, with its payload Hando"
     "ffOpenedPayload. An authorised operator opened a console-only handoff, the act that verifies its delivery (REQ-TRU-010, REQ-AUD-001): the actor is the"
     " operator of the verified session and at is the time, so the payload is the handoff's reference alone. The type is not in record-event.v3, so no v3 ev"
     "ent changes; no event of the type existed before, so no stored event is invalidated. record-event.v5 carries the same type and definitions byte for by"
     "te (A1062)."),
    ("4.13", "A1891, A1828", "/$defs/RecordEventType/enum", "item", "HANDOFF_OPENED"),
    ("4.13", "A1891, A1828", "/$defs/HandoffOpenedPayload", "member", json.loads(r'''{
         "description": "The payload of a HANDOFF_OPENED event: an authorised operator opened a handoff (EXE-18; REQ-TRU-010, REQ-AUD-001; A1879, A1891, Interim). Minor 4.13 of record-event.v4 (AGENT-15). Written by the operator service (admin) for an operator, only by the explicit authorised action, never by loading or listing. The first opening counts: a handoff has at most one event of the type. A SHADOW handoff has none. handoff_ref is the handoff, the event's own object_ref. The operator is the event's actor and the time is its at, both in the hashed event body, so neither is repeated here. No owner, queue, priority, category or service level (A1854), no channel (A1900), no tenant (the event's own), no free text (AGENT-09, AGENT-13).",
         "type": "object",
         "properties": {
             "handoff_ref": {
                 "description": "The handoff that was opened.",
                 "$ref": "#/$defs/HandoffRef"
             }
         },
         "required": [
             "handoff_ref"
         ],
         "additionalProperties": false
     }''')),
    ("4.13", "A1891, A1828", "/$defs/HandoffRef", "member", json.loads(r'''{
         "description": "The reference of a handoff: hof_ and a ULID-compatible body, the shape of WatchId. One handoff has one reference, opaque to every reader; it names no person and no destination ([REC]: PERD 32.3 names no prefix for it).",
         "type": "string",
         "pattern": "^hof_[0-9A-Za-z]{2,32}$"
     }''')),
    ("4.14", "A2285, A1828", "/description", "text",
     " Minor 4.14 (A2285; AGENT-15, additive; TRU-21): the reason_codes of TrustRefusedPayload read the closed list of enums.v5, which is that of enums.v3 a"
     "nd one code more, CAPABILITY_MODE_NOT_SET: a write refused because its capability has no mode setting (REQ-TRU-017). No event type and no member is ad"
     "ded, and a payload that was valid stays valid. record-event.v5 carries the same definition byte for byte (A1062)."),
    ("4.14", "A1956, A1957, A1960, A1828", "/description", "text",
     " Minor 4.14 (A1956, A1957, A1960, Interim; TRU-15; CAP-01; AGENT-15, additive): the payloads of three types no minor defined, PlanCreatedPayload for P"
     "LAN_CREATED, ConfirmationReceivedPayload for CONFIRMATION_RECEIVED (with the optional signed approval evidence, ConfirmationApproval and ApprovalSigna"
     "ture) and ExplanationRenderedPayload for EXPLANATION_RENDERED (with ShownText, the text of a claim, and the optional structured answer); the SecurityK"
     "ind TRIPWIRE_RULES_REFUSED, for a tripwire document refused at load; and the GrantVoidReason CIRCUIT_OPEN, so a void by an open circuit is told apart "
     "from the kill switch. One event type is added (A2303, Interim; TRU-08), POLICY_NO_RULE_MATCHED, the last of RecordEventType, with its payload PolicyNo"
     "RuleMatchedPayload: a policy version was evaluated and no rule of it matched. POLICY_EVALUATED is unchanged and names at least one rule. The payload i"
     "s not part of the hashed event body, only its hash is, so an event of the three types recorded as 3.0 stays valid, and so does a GRANT_VOIDED of 4.7. "
     "record-event.v3 has neither the kind nor the reason, so an event that carries one is written at 4.14 or later. record-event.v5 carries the same defini"
     "tions and values byte for byte (A1062)."),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/SecurityKind/enum", "item", "TRIPWIRE_RULES_REFUSED"),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/GrantVoidReason/description", "text",
     " Minor 4.14 adds CIRCUIT_OPEN, a tenth value: E6 (PERD §27.1, REQ-CAP-003): the capability's circuit does not admit the call (it is"
     " open, a probe is in flight, or the capability has none). Once Execution writes it, WRITES_DISABLED stands for the kill switch"
     " only; an event with WRITES_DISABLED from before may stand for either."),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/GrantVoidReason/enum", "item", "CIRCUIT_OPEN"),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/GrantVoidedPayload/description", "text",
     " Minor 4.14 admits the reason CIRCUIT_OPEN."),
    ("4.14", "A2303, A1828", "/$defs/RecordEventType/enum", "item", "POLICY_NO_RULE_MATCHED"),
    ("4.14", "A2303, A1828", "/$defs/PolicyNoRuleMatchedPayload", "member", json.loads(r'''{
        "description": "The payload of a POLICY_NO_RULE_MATCHED event: one policy version was evaluated for a decision and no rule of it matched (TRU-08; REQ-TRU-005, REQ-AUD-001; INV-09; A2303, Interim). Minor 4.14 of record-event.v4 (AGENT-15). Written by Trust (core-trust) in the decision's own transaction, before DECISION_MADE; the decision is the event's own object_ref. One event stands for one policy version, as with POLICY_EVALUATED, and a version has one of the two for a decision, never both. policy_id and policy_version are PolicyEvaluatedPayload's; the writer names its own policy_id in policy_version. No rule list, because no rule matched; no reason, because a reason is a rule's; no outcome (DECISION_MADE carries it), no time and no tenant (the event's own), no free text (AGENT-09, AGENT-13).",
        "type": "object",
        "properties": {
            "policy_id": {
                "description": "The policy (policy-version.v1 policy_id).",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
            },
            "policy_version": {
                "description": "The policy version that was evaluated, \"<policy_id>@<version>\" (decision-record.v3 policy_version).",
                "type": "string",
                "pattern": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)*@[0-9]+\\.[0-9]+(\\.[0-9]+)?$"
            }
        },
        "required": [
            "policy_id",
            "policy_version"
        ],
        "additionalProperties": false
    }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/PlanCreatedPayload", "member", json.loads(r'''{
         "description": "The payload of a PLAN_CREATED event: the plan a decision admitted, by its hash, its steps and the graph edges that admitted each step (PLN-03; REQ-PLN-001, REQ-AG-003, REQ-AUD-001, REQ-AUD-002; A1956, Interim). Minor 4.14 of record-event.v4 (AGENT-15). Written by Trust (core-trust), in the decision's own transaction; the event's own object_ref is the plan. plan.v1 and its hash are unchanged: plan_hash is the hash the grants of the plan carry, so a grant is traced to this event. The steps carry no parameter value. No writer wrote the type before this minor.",
         "type": "object",
         "properties": {
             "plan_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PlanId"
             },
             "decision_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/DecisionId"
             },
             "plan_hash": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
             },
             "graph_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
             },
             "graph_version": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Semver"
             },
             "intent_node": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
             },
             "steps": {
                 "description": "The plan's steps in order, each with its capability.",
                 "type": "array",
                 "minItems": 1,
                 "items": {
                     "type": "object",
                     "properties": {
                         "step": {
                             "description": "plan.v1 step.",
                             "type": "integer",
                             "minimum": 0,
                             "maximum": 9007199254740991
                         },
                         "node_id": {
                             "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/SlotName"
                         },
                         "capability_id": {
                             "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PackId"
                         }
                     },
                     "required": [
                         "step",
                         "node_id",
                         "capability_id"
                     ],
                     "additionalProperties": false
                 }
             },
             "admitting_edges": {
                 "description": "The declared graph edges that admitted the steps, in step order (A1956). A step that depends on several nodes has one entry for each; a step that is a declared root has none, so an empty list says every step is a root. Absent means the edges were not recorded.",
                 "type": "array",
                 "uniqueItems": true,
                 "items": {
                     "type": "object",
                     "properties": {
                         "step_index": {
                             "description": "The step of the plan this edge admitted.",
                             "type": "integer",
                             "minimum": 0,
                             "maximum": 9007199254740991
                         },
                         "from_node": {
                             "description": "The node the step depends on (action-graph.v2 depends_on).",
                             "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/SlotName"
                         },
                         "to_node": {
                             "description": "The step's own node (action-graph.v2 node_id).",
                             "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/SlotName"
                         }
                     },
                     "required": [
                         "step_index",
                         "from_node",
                         "to_node"
                     ],
                     "additionalProperties": false
                 }
             }
         },
         "required": [
             "plan_id",
             "decision_id",
             "plan_hash",
             "graph_version",
             "intent_node",
             "steps"
         ],
         "additionalProperties": false
     }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/ApprovalSignature", "member", json.loads(r'''{
         "description": "Trust's Ed25519 signature of the approval facts, in the envelope every signed object has (common.v1 Sig), with the key ID and the value narrowed to the form Trust signs with: an Ed25519 key of the identity trust, and 64 bytes as lower-case hex. Never an HMAC: a reader with the public key alone checks it.",
         "type": "object",
         "properties": {
             "key_id": {
                 "description": "The key of the identity trust that signed; its public half verifies.",
                 "type": "string",
                 "pattern": "^trust\\.ed25519\\.[1-9][0-9]{0,5}$"
             },
             "value": {
                 "description": "The signature, 64 bytes as lower-case hex.",
                 "type": "string",
                 "pattern": "^[0-9a-f]{128}$"
             }
         },
         "required": [
             "key_id",
             "value"
         ],
         "additionalProperties": false
     }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/ConfirmationApproval", "member", json.loads(r'''{
         "description": "The approval evidence a STEP_UP confirmation was admitted on (TRU-15), signed by Trust. The signature is Ed25519 over the UTF-8 label noema/confirmation-approval/v1, one 0x00 byte, and the RFC 8785 (JCS) form of the object with exactly these members: tenant_id, correlation_id and actor of the event (its actor member, the approver as the session named them); confirmation_request_id, confirmation_id and accepted of the payload; method, authenticated_at, channel and binding_hash of approval; and key_id of sig. Every one of them is in the event or in this payload, so the event and Trust's public key are enough to verify it, and a signature cannot be moved to another tenant, request, confirmation, answer, approver or key.",
         "type": "object",
         "properties": {
             "method": {
                 "description": "How the approver authenticated: the amr codes of the approval token (RFC 8176), as the token gave them, at least one, each once.",
                 "type": "array",
                 "minItems": 1,
                 "uniqueItems": true,
                 "items": {
                     "type": "string",
                     "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$"
                 }
             },
             "authenticated_at": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Timestamp"
             },
             "channel": {
                 "description": "The declared id of the approval channel (confirmation-event.v2 channel).",
                 "type": "string",
                 "pattern": "^[a-z][a-z0-9_]*$"
             },
             "binding_hash": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
             },
             "sig": {
                 "$ref": "#/$defs/ApprovalSignature"
             }
         },
         "required": [
             "method",
             "authenticated_at",
             "channel",
             "binding_hash",
             "sig"
         ],
         "additionalProperties": false
     }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/ConfirmationReceivedPayload", "member", json.loads(r'''{
         "description": "The payload of a CONFIRMATION_RECEIVED event: one answer to one confirmation request, admitted by Trust (REQ-TRU-008, REQ-TRU-011, REQ-AUD-001; TRU-15). Minor 4.14 of record-event.v4 (AGENT-15). Written by Trust (core-trust); the event's own actor is the approver and its object_ref the confirmation request. The three required members are those the writer stores today, so an event recorded as 3.0 has a payload of this definition. approval is present only when the confirmation was admitted on approval evidence of its own; absent means none was recorded, never that it was checked and found missing.",
         "type": "object",
         "properties": {
             "confirmation_request_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/ConfirmationRequestId"
             },
             "confirmation_id": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/ConfirmationEventId"
             },
             "accepted": {
                 "description": "True when the approver confirmed, false when the approver declined.",
                 "type": "boolean"
             },
             "approval": {
                 "$ref": "#/$defs/ConfirmationApproval"
             }
         },
         "required": [
             "confirmation_request_id",
             "confirmation_id",
             "accepted"
         ],
         "additionalProperties": false
     }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/ShownText", "member", json.loads(r'''{
         "description": "A text a person was shown, as the Record's payload guard admits it at the text of a claim (REQ-SEC-003, A154, A331): 1 to 300 characters with no run of five or more digits, whatever joins them, or a whole money string (three capital letters, one space, at most nine integer digits grouped by commas, and two decimals or none).",
         "anyOf": [
             {
                 "type": "string",
                 "pattern": "^[A-Z]{3} [0-9]{1,3}(,[0-9]{3}){0,2}(\\.[0-9]{2})?$"
             },
             {
                 "type": "string",
                 "minLength": 1,
                 "maxLength": 300,
                 "pattern": "^(?![\\s\\S]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹](?:[\t-\r\u001c- (-)\\--/:\\[\\]_{} ­·̀-ͯ҃-҉֊֑-ֿׁ-ׂׄ-ׇׅ؀-؅ؐ-ؚ؜ً-ٰٟۖ-۝۟-ۤۧ-۪ۨ-ۭ܏ܑܰ-݊ަ-ް߫-߽߳ࠖ-࠙ࠛ-ࠣࠥ-ࠧࠩ-࡙࠭-࡛࢐-࢑࢘-࢟࣊-ःऺ-़ा-ॏ॑-ॗॢ-ॣঁ-ঃ়া-ৄে-ৈো-্ৗৢ-ৣ৾ਁ-ਃ਼ਾ-ੂੇ-ੈੋ-੍ੑੰ-ੱੵઁ-ઃ઼ા-ૅે-ૉો-્ૢ-ૣૺ-૿ଁ-ଃ଼ା-ୄେ-ୈୋ-୍୕-ୗୢ-ୣஂா-ூெ-ைொ-்ௗఀ-ఄ఼ా-ౄె-ైొ-్ౕ-ౖౢ-ౣಁ-ಃ಼ಾ-ೄೆ-ೈೊ-್ೕ-ೖೢ-ೣೳഀ-ഃ഻-഼ാ-ൄെ-ൈൊ-്ൗൢ-ൣඁ-ඃ්ා-ුූෘ-ෟෲ-ෳัิ-ฺ็-๎ັິ-ຼ່-໎༘-༹༙༵༷-༿ཱ-྄྆-྇ྍ-ྗྙ-ྼ࿆ါ-ှၖ-ၙၞ-ၠၢ-ၤၧ-ၭၱ-ၴႂ-ႍႏႚ-ႝ፝-፟᐀ ᚛-᚜ᜒ-᜕ᜲ-᜴ᝒ-ᝓᝲ-ᝳ឴-៓៝᠆᠋-᠏ᢅ-ᢆᢩᤠ-ᤫᤰ-᤻ᨗ-ᨛᩕ-ᩞ᩠-᩿᩼᪰-ᫎᬀ-ᬄ᬴-᭄᭫-᭳ᮀ-ᮂᮡ-ᮭ᯦-᯳ᰤ-᰷᳐-᳔᳒-᳨᳭᳴᳷-᳹᷀-᷿ -―‚„ - ⁅-⁆ -⁤⁦-⁯⁽-⁾₍-₎⃐-⃰−⌈-⌋〈-〉❨-❵⟅-⟆⟦-⟯⦃-⦘⧘-⧛⧼-⧽⳯-⵿⳱ⷠ-ⷿ⸗⸚⸢-⸩⸺-⸻⹀⹂⹕-⹝　〈-】〔-〟〪-〰゙-゚゠・꙯-꙲ꙴ-꙽ꚞ-ꚟ꛰-꛱ꠂ꠆ꠋꠣ-ꠧ꠬ꢀ-ꢁꢴ-ꣅ꣠-꣱ꣿꤦ-꤭ꥇ-꥓ꦀ-ꦃ꦳-꧀ꧥꨩ-ꨶꩃꩌ-ꩍꩻ-ꩽꪰꪲ-ꪴꪷ-ꪸꪾ-꪿꫁ꫫ-ꫯꫵ-꫶ꯣ-ꯪ꯬-꯭ﬞ﴾-﴿︀-️︗-︘︠-︯︱-︲︵-﹄﹇-﹈﹘-﹞﹣﻿（-）－-／：［］＿｛｝｟-｠｢-｣￹-￻𐇽𐋠𐍶-𐍺𐨁-𐨃𐨅-𐨆𐨌-𐨏𐨸-𐨿𐨺𐫥-𐫦𐴤-𐴧𐺫-𐺭𐻽-𐻿𐽆-𐽐𐾂-𐾅𑀀-𑀂𑀸-𑁆𑁰𑁳-𑁴𑁿-𑂂𑂰-𑂺𑂽𑃂𑃍𑄀-𑄂𑄧-𑄴𑅅-𑅆𑅳𑆀-𑆂𑆳-𑇀𑇉-𑇌𑇎-𑇏𑈬-𑈷𑈾𑉁𑋟-𑋪𑌀-𑌃𑌻-𑌼𑌾-𑍄𑍇-𑍈𑍋-𑍍𑍗𑍢-𑍣𑍦-𑍬𑍰-𑍴𑐵-𑑆𑑞𑒰-𑓃𑖯-𑖵𑖸-𑗀𑗜-𑗝𑘰-𑙀𑚫-𑚷𑜝-𑜫𑠬-𑠺𑤰-𑤵𑤷-𑤸𑤻-𑤾𑥀𑥂-𑥃𑧑-𑧗𑧚-𑧠𑧤𑨁-𑨊𑨳-𑨹𑨻-𑨾𑩇𑩑-𑩛𑪊-𑪙𑰯-𑰶𑰸-𑰿𑲒-𑲧𑲩-𑲶𑴱-𑴶𑴺𑴼-𑴽𑴿-𑵅𑵇𑶊-𑶎𑶐-𑶑𑶓-𑶗𑻳-𑻶𑼀-𑼁𑼃𑼴-𑼺𑼾-𑽂𓐰-𓑀𓑇-𓑕𖫰-𖫴𖬰-𖬶𖽏𖽑-𖾇𖾏-𖾒𖿤𖿰-𖿱𛲝-𛲞𛲠-𛲣𜼀-𜼭𜼰-𜽆𝅥-𝅩𝅭-𝆂𝆅-𝆋𝆪-𝆭𝉂-𝉄𝨀-𝨶𝨻-𝩬𝩵𝪄𝪛-𝪟𝪡-𝪯𞀀-𞀆𞀈-𞀘𞀛-𞀡𞀣-𞀤𞀦-𞀪𞂏𞄰-𞄶𞊮𞋬-𞋯𞓬-𞣐𞓯-𞣖𞥄-𞥊󠀁󠀠-󠁿󠄀-󠇯]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹]){4})[\\s\\S]*$"
             }
         ]
     }''')),
    ("4.14", "A1956, A1957, A1960, A1828", "/$defs/ExplanationRenderedPayload", "member", json.loads(r'''{
         "description": "The payload of an EXPLANATION_RENDERED event: the text a person was shown, the facts each claim rests on, the template it came from and, from minor 4.14, the structured answer (EDG-02; REQ-EXP-002, REQ-EXP-003, REQ-UI-001, REQ-AUD-001; A1957, Interim). Minor 4.14 of record-event.v4 (AGENT-15). Written by the explainer (core-explainer) after the validator passed; the event's own object_ref is the explanation. claims, validator_result, template_id and template_version are the members the writer stores today, so an event recorded as 3.0 by that writer has a payload of this definition. answer, when present, is the answer document that was sent (investigation-response.v1 last_answer), whole; the Record's payload guard (REQ-SEC-003) holds every text of it to the digit rule.",
         "type": "object",
         "properties": {
             "claims": {
                 "description": "The claims of the explanation, at least one.",
                 "type": "array",
                 "minItems": 1,
                 "items": {
                     "type": "object",
                     "properties": {
                         "text": {
                             "$ref": "#/$defs/ShownText"
                         },
                         "disclosed_refs": {
                             "description": "The resources the claim discloses.",
                             "type": "array",
                             "uniqueItems": true,
                             "items": {
                                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/ResourceRef"
                             }
                         },
                         "bound_fact_status": {
                             "description": "KNOWN when the claim rests on a fact, null when it rests on none (INV-13).",
                             "oneOf": [
                                 {
                                     "type": "string",
                                     "enum": [
                                         "KNOWN"
                                     ]
                                 },
                                 {
                                     "type": "null"
                                 }
                             ]
                         },
                         "fact_ids": {
                             "description": "The facts the claim rests on.",
                             "type": "array",
                             "minItems": 1,
                             "uniqueItems": true,
                             "items": {
                                 "type": "string",
                                 "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$"
                             }
                         },
                         "fact_id": {
                             "description": "The fact, when there is exactly one.",
                             "type": "string",
                             "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$"
                         }
                     },
                     "required": [
                         "text",
                         "disclosed_refs",
                         "bound_fact_status"
                     ],
                     "additionalProperties": false
                 }
             },
             "validator_result": {
                 "description": "An explanation is rendered only when the validator passed it.",
                 "type": "string",
                 "enum": [
                     "PASSED"
                 ]
             },
             "template_id": {
                 "type": "string",
                 "pattern": "^[A-Za-z][A-Za-z0-9-]*/[a-z][a-z0-9._]*/[A-Z][A-Z0-9_]*$"
             },
             "template_version": {
                 "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
             },
             "answer": {
                 "$ref": "https://contracts.noema.invalid/investigation-response.v1.json#/properties/last_answer"
             }
         },
         "required": [
             "claims",
             "validator_result",
             "template_id",
             "template_version"
         ],
         "additionalProperties": false
     }''')),
    ("4.15", "A2156, A2157, A1828", "/description", "text",
     " Minor 4.15 (A2156, A2157; AGENT-15, in place): two further payload forms of TRUST_REFUSED, TrustRefusedNoIntentPayload (a refusal at gate step T1 with no admitted intent) and TrustRefusedSummaryPayload (the count of one principal's refusals beyond the enterprise's limit), and one of EXPLANATION_RENDERED, ExplanationNoClaimPayload (the refusal of a request with no evidence read and no slot). TrustRefusedServedPayload and ExplanationRenderedServedPayload are the forms of each type together. No event type is added, no earlier definition changes, and an event of 4.11 or 4.14 stays valid. record-event.v5 carries the same definitions byte for byte (A1062)."),
    ("4.15", "A2156, A2157, A1828", "/$defs/TrustRefusedNoIntentPayload", "member", json.loads(r'''{
        "description": "The payload of a TRUST_REFUSED event for a refusal at gate step T1 with no admitted intent (TRU-14; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; A2156, Interim). Minor 4.15 of record-event.v4 (AGENT-15). No intent was read, so there is no Decision Record, no DECISION_MADE and no grant, and this event is the only proof of the refusal. principal_ref is the principal of the authenticated session that asked, never one the request names (INV-12). The tenant and the correlation are the event's own tenant_id and correlation_id, stored once. The members do not say why the reference named nothing this tenant may read: a reference that does not exist and one of another tenant give the same event. No raw reference, no free text (AGENT-09, AGENT-13).",
        "type": "object",
        "properties": {
            "reason_codes": {
                "description": "The reasons of the refusal: at least one, each once.",
                "type": "array",
                "items": {
                    "description": "Tier 1: a core code (closed list). Tier 2: a pack code <vertical>.reason.<name> from the pack's catalogue. A pack code can never equal a core code, because core codes are upper-case. Whether a pack code is in the catalogue and in the pack's namespace is checked by core and packcheck.",
                    "oneOf": [
                        {
                            "$ref": "https://contracts.noema.invalid/enums.v3.json#/$defs/CoreReasonCode"
                        },
                        {
                            "type": "string",
                            "pattern": "^[a-z][a-z0-9]*\\.reason\\.[a-z][a-z0-9_]*$"
                        }
                    ]
                },
                "minItems": 1,
                "uniqueItems": true
            },
            "principal_ref": {
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"
            },
            "reference_hash": {
                "description": "SHA-256 of the raw bytes of the intent reference as it was received, of any length and any form. The reference itself is never stored.",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
            }
        },
        "required": [
            "reason_codes",
            "principal_ref",
            "reference_hash"
        ],
        "additionalProperties": false
    }''')),
    ("4.15", "A2156, A2157, A1828", "/$defs/TrustRefusedSummaryPayload", "member", json.loads(r'''{
        "description": "The payload of a TRUST_REFUSED event that counts one principal's refusals with no admitted intent beyond the limit the enterprise sets (TRU-14; REQ-TRU-001, REQ-AUD-001; A2156, Interim). Minor 4.15 of record-event.v4 (AGENT-15). Such a refusal has either its own event (TrustRefusedNoIntentPayload) or a place in one summary, never both, so none is lost and none is counted twice. principal_ref is the principal of their authenticated sessions (INV-12). With no limit set there is no summary. The limit is not a member: it is the enterprise's setting (AGENT-16).",
        "type": "object",
        "properties": {
            "principal_ref": {
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PrincipalId"
            },
            "refused_count": {
                "description": "How many refusals this event stands for: those that have no event of their own.",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/PositiveInt"
            },
            "counted_from": {
                "description": "The start of the period they were counted in.",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Timestamp"
            },
            "counted_to": {
                "description": "The end of the period they were counted in.",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Timestamp"
            }
        },
        "required": [
            "principal_ref",
            "refused_count",
            "counted_from",
            "counted_to"
        ],
        "additionalProperties": false
    }''')),
    ("4.15", "A2156, A2157, A1828", "/$defs/TrustRefusedServedPayload", "member", json.loads(r'''{
        "description": "The payload of a TRUST_REFUSED event, which has three forms: a recorded decision that refused (TrustRefusedPayload, minor 4.11, unchanged), a refusal with no admitted intent (TrustRefusedNoIntentPayload) and the count of one principal's refusals beyond the limit (TrustRefusedSummaryPayload). Minor 4.15 of record-event.v4 (A2156, Interim). A payload is of exactly one form: reference_hash is a member of the second only and refused_count of the third only.",
        "anyOf": [
            {
                "$ref": "#/$defs/TrustRefusedPayload"
            },
            {
                "$ref": "#/$defs/TrustRefusedNoIntentPayload"
            },
            {
                "$ref": "#/$defs/TrustRefusedSummaryPayload"
            }
        ]
    }''')),
    ("4.15", "A2156, A2157, A1828", "/$defs/ExplanationNoClaimPayload", "member", json.loads(r'''{
        "description": "The payload of an EXPLANATION_RENDERED event for the refusal of a request that read no evidence and has no slot (REQ-EXP-003, REQ-AUD-001, INV-13; A2157, Interim). Minor 4.15 of record-event.v4 (AGENT-15). Written by the explainer (core-explainer) after the validator passed; the event's own object_ref is the explanation. Such a text states no fact, so the event names its template and the decision it states and has no claim. That the decision is a REJECT, that it read no evidence and that the text has no slot is the writer's rule, which the schema cannot state. Every other text with no fact keeps ExplanationRenderedPayload and its claim with no fact status.",
        "type": "object",
        "properties": {
            "decision_id": {
                "description": "The decision the text states (decision-record.v3 decision_id).",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/DecisionId"
            },
            "claims": {
                "description": "Always the empty list: the text makes no claim. A text with a claim is ExplanationRenderedPayload.",
                "type": "array",
                "maxItems": 0,
                "items": {
                    "$ref": "#/$defs/ShownText"
                }
            },
            "validator_result": {
                "description": "An explanation is rendered only when the validator passed it.",
                "type": "string",
                "enum": [
                    "PASSED"
                ]
            },
            "template_id": {
                "description": "The template the text came from.",
                "type": "string",
                "pattern": "^[A-Za-z][A-Za-z0-9-]*/[a-z][a-z0-9._]*/[A-Z][A-Z0-9_]*$"
            },
            "template_version": {
                "description": "The version of that template.",
                "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
            },
            "answer": {
                "description": "The answer document that was sent, when there is one (A1957).",
                "$ref": "https://contracts.noema.invalid/investigation-response.v1.json#/properties/last_answer"
            }
        },
        "required": [
            "decision_id",
            "claims",
            "validator_result",
            "template_id",
            "template_version"
        ],
        "additionalProperties": false
    }''')),
    ("4.15", "A2156, A2157, A1828", "/$defs/ExplanationRenderedServedPayload", "member", json.loads(r'''{
        "description": "The payload of an EXPLANATION_RENDERED event, which has two forms: a text with at least one claim (ExplanationRenderedPayload, minor 4.14, unchanged) and the refusal with no evidence read and no slot (ExplanationNoClaimPayload). Minor 4.15 of record-event.v4 (A2157, Interim). A payload is of exactly one form: decision_id is a member of the second only.",
        "anyOf": [
            {
                "$ref": "#/$defs/ExplanationRenderedPayload"
            },
            {
                "$ref": "#/$defs/ExplanationNoClaimPayload"
            }
        ]
    }''')),
    ("4.19", "O9, A1828", "/description", "text", " Minor 4.19 (UI-08, O9 of docs#485, Interim; A2381) adds the event type HOLD_DECISION_RECORDED and its payload HoldDecisionRecordedPayload (with HoldRef and HoldVersion): an operator's one decision on a held action. No earlier definition changes and an event of an earlier minor stays valid."),
    ("4.19", "O9, A1828", "/$defs/RecordEventType/enum", "item", "HOLD_DECISION_RECORDED"),
    ("4.19", "O9, A1828", "/$defs/HoldDecisionRecordedPayload", "member", json.loads(r'''{
  "description": "The payload of a HOLD_DECISION_RECORDED event: an authorised operator's one decision on a held action (UI-08; REQ-TRU-017, REQ-TRU-007, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-13; O9 of docs#485, Interim; A2381). Minor 4.19 of record-event.v4 (AGENT-15). Written by the operator service (admin) for an operator, only by the explicit authorised action, in the transaction that spends the operator's once-only token and stores the decision (Record first: if the append fails nothing is stored and nothing is dispatched, PERD 32.4). hold_ref is the held action, the event's own object_ref; the approver is the event's actor (operator:<name>) and the time is its at, so neither is repeated here. hold_version is the version the operator was shown: a decision on any other version is void and is not written. decision is OVERRIDE or REFUSE for a hold whose result is known, and RECHECK or RECORD_OUTCOME for a hold whose result is unknown (INV-07: nothing is resent while the result is unknown). An OVERRIDE is never a bypass: it is the exact-bound approval after which Trust makes a fresh decision and a fresh grant (INV-03, INV-17, AGENT-08); the fresh decision is its own later DECISION_MADE. reason_masked is the operator's own words after the standard redactor has masked them, capped at 500 characters (O9: the Record alone proves who gave what reason), and reason_hash is a hash of the unmasked words, never the unmasked words themselves (AGENT-13); evidence_hash is a hash of the hold reason and the evidence snapshot the operator was shown, and the snapshot is the stored row's own, which a trigger holds to this hash. The masked words are the decision row's own, which a trigger holds to this member. observed is present only for RECORD_OUTCOME and is what the operator says they saw, HAPPENED or DID_NOT_HAPPEN: it is the operator's attestation, never a verdict and never verified (INV-04); the Outcome power alone issues a verdict. policy_version is the policy version the hold was decided under.",
  "type": "object",
  "properties": {
    "hold_ref": {
      "description": "The held action, the event's own object_ref.",
      "$ref": "#/$defs/HoldRef"
    },
    "hold_version": {
      "description": "The version of the hold the operator was shown.",
      "$ref": "#/$defs/HoldVersion"
    },
    "decision": {
      "description": "What the operator decided.",
      "type": "string",
      "enum": [
        "OVERRIDE",
        "REFUSE",
        "RECHECK",
        "RECORD_OUTCOME"
      ]
    },
    "reason_hash": {
      "description": "A hash of the operator's own words as they were typed, before masking (the hash of the unmasked text, so the words kept by the operator can be proved against the Record).",
      "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
    },
    "reason_masked": {
      "description": "The operator's own words after the standard redactor has masked every run of digits to its last four, at most 500 characters (the Founder-approved cap of O9; the enterprise's own cap is configuration and may be lower). Optional in the schema, so that a definition already recorded stays valid and the change is additive (AGENT-15); the writer always writes it, and empty only for a RECHECK, which carries no words (the writer's tests say so; a schema cannot).",
      "type": "string",
      "maxLength": 500,
      "pattern": "^(?![\\s\\S]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹](?:[\t-\r\u001c- (-)\\--/:\\[\\]_{} ­·̀-ͯ҃-҉֊֑-ֿׁ-ׂׄ-ׇׅ؀-؅ؐ-ؚ؜ً-ٰٟۖ-۝۟-ۤۧ-۪ۨ-ۭ܏ܑܰ-݊ަ-ް߫-߽߳ࠖ-࠙ࠛ-ࠣࠥ-ࠧࠩ-࡙࠭-࡛࢐-࢑࢘-࢟࣊-ःऺ-़ा-ॏ॑-ॗॢ-ॣঁ-ঃ়া-ৄে-ৈো-্ৗৢ-ৣ৾ਁ-ਃ਼ਾ-ੂੇ-ੈੋ-੍ੑੰ-ੱੵઁ-ઃ઼ા-ૅે-ૉો-્ૢ-ૣૺ-૿ଁ-ଃ଼ା-ୄେ-ୈୋ-୍୕-ୗୢ-ୣஂா-ூெ-ைொ-்ௗఀ-ఄ఼ా-ౄె-ైొ-్ౕ-ౖౢ-ౣಁ-ಃ಼ಾ-ೄೆ-ೈೊ-್ೕ-ೖೢ-ೣೳഀ-ഃ഻-഼ാ-ൄെ-ൈൊ-്ൗൢ-ൣඁ-ඃ්ා-ුූෘ-ෟෲ-ෳัิ-ฺ็-๎ັິ-ຼ່-໎༘-༹༙༵༷-༿ཱ-྄྆-྇ྍ-ྗྙ-ྼ࿆ါ-ှၖ-ၙၞ-ၠၢ-ၤၧ-ၭၱ-ၴႂ-ႍႏႚ-ႝ፝-፟᐀ ᚛-᚜ᜒ-᜕ᜲ-᜴ᝒ-ᝓᝲ-ᝳ឴-៓៝᠆᠋-᠏ᢅ-ᢆᢩᤠ-ᤫᤰ-᤻ᨗ-ᨛᩕ-ᩞ᩠-᩿᩼᪰-ᫎᬀ-ᬄ᬴-᭄᭫-᭳ᮀ-ᮂᮡ-ᮭ᯦-᯳ᰤ-᰷᳐-᳔᳒-᳨᳭᳴᳷-᳹᷀-᷿ -―‚„ - ⁅-⁆ -⁤⁦-⁯⁽-⁾₍-₎⃐-⃰−⌈-⌋〈-〉❨-❵⟅-⟆⟦-⟯⦃-⦘⧘-⧛⧼-⧽⳯-⵿⳱ⷠ-ⷿ⸗⸚⸢-⸩⸺-⸻⹀⹂⹕-⹝　〈-】〔-〟〪-〰゙-゚゠・꙯-꙲ꙴ-꙽ꚞ-ꚟ꛰-꛱ꠂ꠆ꠋꠣ-ꠧ꠬ꢀ-ꢁꢴ-ꣅ꣠-꣱ꣿꤦ-꤭ꥇ-꥓ꦀ-ꦃ꦳-꧀ꧥꨩ-ꨶꩃꩌ-ꩍꩻ-ꩽꪰꪲ-ꪴꪷ-ꪸꪾ-꪿꫁ꫫ-ꫯꫵ-꫶ꯣ-ꯪ꯬-꯭ﬞ﴾-﴿︀-️︗-︘︠-︯︱-︲︵-﹄﹇-﹈﹘-﹞﹣﻿（-）－-／：［］＿｛｝｟-｠｢-｣￹-￻𐇽𐋠𐍶-𐍺𐨁-𐨃𐨅-𐨆𐨌-𐨏𐨸-𐨿𐨺𐫥-𐫦𐴤-𐴧𐺫-𐺭𐻽-𐻿𐽆-𐽐𐾂-𐾅𑀀-𑀂𑀸-𑁆𑁰𑁳-𑁴𑁿-𑂂𑂰-𑂺𑂽𑃂𑃍𑄀-𑄂𑄧-𑄴𑅅-𑅆𑅳𑆀-𑆂𑆳-𑇀𑇉-𑇌𑇎-𑇏𑈬-𑈷𑈾𑉁𑋟-𑋪𑌀-𑌃𑌻-𑌼𑌾-𑍄𑍇-𑍈𑍋-𑍍𑍗𑍢-𑍣𑍦-𑍬𑍰-𑍴𑐵-𑑆𑑞𑒰-𑓃𑖯-𑖵𑖸-𑗀𑗜-𑗝𑘰-𑙀𑚫-𑚷𑜝-𑜫𑠬-𑠺𑤰-𑤵𑤷-𑤸𑤻-𑤾𑥀𑥂-𑥃𑧑-𑧗𑧚-𑧠𑧤𑨁-𑨊𑨳-𑨹𑨻-𑨾𑩇𑩑-𑩛𑪊-𑪙𑰯-𑰶𑰸-𑰿𑲒-𑲧𑲩-𑲶𑴱-𑴶𑴺𑴼-𑴽𑴿-𑵅𑵇𑶊-𑶎𑶐-𑶑𑶓-𑶗𑻳-𑻶𑼀-𑼁𑼃𑼴-𑼺𑼾-𑽂𓐰-𓑀𓑇-𓑕𖫰-𖫴𖬰-𖬶𖽏𖽑-𖾇𖾏-𖾒𖿤𖿰-𖿱𛲝-𛲞𛲠-𛲣𜼀-𜼭𜼰-𜽆𝅥-𝅩𝅭-𝆂𝆅-𝆋𝆪-𝆭𝉂-𝉄𝨀-𝨶𝨻-𝩬𝩵𝪄𝪛-𝪟𝪡-𝪯𞀀-𞀆𞀈-𞀘𞀛-𞀡𞀣-𞀤𞀦-𞀪𞂏𞄰-𞄶𞊮𞋬-𞋯𞓬-𞣐𞓯-𞣖𞥄-𞥊󠀁󠀠-󠁿󠄀-󠇯]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹]){4})(?![\\s\\S]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹](?:[\t-\r\u001c- (-),-/:\\[\\]_{} ­·̀-ͯ҃-҉֊֑-ֿׁ-ׂׄ-ׇׅ؀-؅ؐ-ؚ؜ً-ٰٟۖ-۝۟-ۤۧ-۪ۨ-ۭ܏ܑܰ-݊ަ-ް߫-߽߳ࠖ-࠙ࠛ-ࠣࠥ-ࠧࠩ-࡙࠭-࡛࢐-࢑࢘-࢟࣊-ःऺ-़ा-ॏ॑-ॗॢ-ॣঁ-ঃ়া-ৄে-ৈো-্ৗৢ-ৣ৾ਁ-ਃ਼ਾ-ੂੇ-ੈੋ-੍ੑੰ-ੱੵઁ-ઃ઼ા-ૅે-ૉો-્ૢ-ૣૺ-૿ଁ-ଃ଼ା-ୄେ-ୈୋ-୍୕-ୗୢ-ୣஂா-ூெ-ைொ-்ௗఀ-ఄ఼ా-ౄె-ైొ-్ౕ-ౖౢ-ౣಁ-ಃ಼ಾ-ೄೆ-ೈೊ-್ೕ-ೖೢ-ೣೳഀ-ഃ഻-഼ാ-ൄെ-ൈൊ-്ൗൢ-ൣඁ-ඃ්ා-ුූෘ-ෟෲ-ෳัิ-ฺ็-๎ັິ-ຼ່-໎༘-༹༙༵༷-༿ཱ-྄྆-྇ྍ-ྗྙ-ྼ࿆ါ-ှၖ-ၙၞ-ၠၢ-ၤၧ-ၭၱ-ၴႂ-ႍႏႚ-ႝ፝-፟᐀ ᚛-᚜ᜒ-᜕ᜲ-᜴ᝒ-ᝓᝲ-ᝳ឴-៓៝᠆᠋-᠏ᢅ-ᢆᢩᤠ-ᤫᤰ-᤻ᨗ-ᨛᩕ-ᩞ᩠-᩿᩼᪰-ᫎᬀ-ᬄ᬴-᭄᭫-᭳ᮀ-ᮂᮡ-ᮭ᯦-᯳ᰤ-᰷᳐-᳔᳒-᳨᳭᳴᳷-᳹᷀-᷿ -―‚„ - ⁅-⁆ -⁤⁦-⁯⁽-⁾₍-₎⃐-⃰−⌈-⌋〈-〉❨-❵⟅-⟆⟦-⟯⦃-⦘⧘-⧛⧼-⧽⳯-⵿⳱ⷠ-ⷿ⸗⸚⸢-⸩⸺-⸻⹀⹂⹕-⹝　〈-】〔-〟〪-〰゙-゚゠・꙯-꙲ꙴ-꙽ꚞ-ꚟ꛰-꛱ꠂ꠆ꠋꠣ-ꠧ꠬ꢀ-ꢁꢴ-ꣅ꣠-꣱ꣿꤦ-꤭ꥇ-꥓ꦀ-ꦃ꦳-꧀ꧥꨩ-ꨶꩃꩌ-ꩍꩻ-ꩽꪰꪲ-ꪴꪷ-ꪸꪾ-꪿꫁ꫫ-ꫯꫵ-꫶ꯣ-ꯪ꯬-꯭ﬞ﴾-﴿︀-️︗-︘︠-︯︱-︲︵-﹄﹇-﹈﹘-﹞﹣﻿（-）－-／：［］＿｛｝｟-｠｢-｣￹-￻𐇽𐋠𐍶-𐍺𐨁-𐨃𐨅-𐨆𐨌-𐨏𐨸-𐨿𐨺𐫥-𐫦𐴤-𐴧𐺫-𐺭𐻽-𐻿𐽆-𐽐𐾂-𐾅𑀀-𑀂𑀸-𑁆𑁰𑁳-𑁴𑁿-𑂂𑂰-𑂺𑂽𑃂𑃍𑄀-𑄂𑄧-𑄴𑅅-𑅆𑅳𑆀-𑆂𑆳-𑇀𑇉-𑇌𑇎-𑇏𑈬-𑈷𑈾𑉁𑋟-𑋪𑌀-𑌃𑌻-𑌼𑌾-𑍄𑍇-𑍈𑍋-𑍍𑍗𑍢-𑍣𑍦-𑍬𑍰-𑍴𑐵-𑑆𑑞𑒰-𑓃𑖯-𑖵𑖸-𑗀𑗜-𑗝𑘰-𑙀𑚫-𑚷𑜝-𑜫𑠬-𑠺𑤰-𑤵𑤷-𑤸𑤻-𑤾𑥀𑥂-𑥃𑧑-𑧗𑧚-𑧠𑧤𑨁-𑨊𑨳-𑨹𑨻-𑨾𑩇𑩑-𑩛𑪊-𑪙𑰯-𑰶𑰸-𑰿𑲒-𑲧𑲩-𑲶𑴱-𑴶𑴺𑴼-𑴽𑴿-𑵅𑵇𑶊-𑶎𑶐-𑶑𑶓-𑶗𑻳-𑻶𑼀-𑼁𑼃𑼴-𑼺𑼾-𑽂𓐰-𓑀𓑇-𓑕𖫰-𖫴𖬰-𖬶𖽏𖽑-𖾇𖾏-𖾒𖿤𖿰-𖿱𛲝-𛲞𛲠-𛲣𜼀-𜼭𜼰-𜽆𝅥-𝅩𝅭-𝆂𝆅-𝆋𝆪-𝆭𝉂-𝉄𝨀-𝨶𝨻-𝩬𝩵𝪄𝪛-𝪟𝪡-𝪯𞀀-𞀆𞀈-𞀘𞀛-𞀡𞀣-𞀤𞀦-𞀪𞂏𞄰-𞄶𞊮𞋬-𞋯𞓬-𞣐𞓯-𞣖𞥄-𞥊󠀁󠀠-󠁿󠄀-󠇯]*[0-9٠-٩۰-۹߀-߉०-९০-৯੦-੯૦-૯୦-୯௦-௯౦-౯೦-೯൦-൯෦-෯๐-๙໐-໙༠-༩၀-၉႐-႙០-៩᠐-᠙᥆-᥏᧐-᧙᪀-᪉᪐-᪙᭐-᭙᮰-᮹᱀-᱉᱐-᱙꘠-꘩꣐-꣙꤀-꤉꧐-꧙꧰-꧹꩐-꩙꯰-꯹０-９𐒠-𐒩𐴰-𐴹𑁦-𑁯𑃰-𑃹𑄶-𑄿𑇐-𑇙𑋰-𑋹𑑐-𑑙𑓐-𑓙𑙐-𑙙𑛀-𑛉𑜰-𑜹𑣠-𑣩𑥐-𑥙𑱐-𑱙𑵐-𑵙𑶠-𑶩𑽐-𑽙𖩠-𖩩𖫀-𖫉𖭐-𖭙𝟎-𝟿𞅀-𞅉𞋰-𞋹𞓰-𞓹𞥐-𞥙🯰-🯹]){9})[\\s\\S]*$"
    },
    "evidence_hash": {
      "description": "A hash of the hold reason and the evidence snapshot the operator was shown.",
      "$ref": "https://contracts.noema.invalid/common.v1.json#/$defs/Hash"
    },
    "policy_version": {
      "description": "The policy version the hold was decided under, \"<policy_id>@<version>\" (decision-record.v3 policy_version).",
      "type": "string",
      "pattern": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)*@[0-9]+\\.[0-9]+(\\.[0-9]+)?$"
    },
    "observed": {
      "description": "For RECORD_OUTCOME only: what the operator says they saw. An attestation, never a verdict.",
      "type": "string",
      "enum": [
        "HAPPENED",
        "DID_NOT_HAPPEN"
      ]
    }
  },
  "required": [
    "hold_ref",
    "hold_version",
    "decision",
    "reason_hash",
    "evidence_hash",
    "policy_version"
  ],
  "additionalProperties": false
}''')),
    ("4.20", "PGE-02, A1828", "/description", "text", " Minor 4.20 (PGE-02, design v3.4 sections 8.3C and 8.3D, the Architect's order of 1 Jan 2027, Interim; AGENT-15, additive) adds the event type CONNECTION_CHANGED and its payload ConnectionChangedPayload: one change to an agent's connection to a person, written by the edge. No earlier definition changes and an event of an earlier minor stays valid."),
    ("4.20", "PGE-02, A1828", "/$defs/RecordEventType/enum", "item", "CONNECTION_CHANGED"),
    ("4.20", "PGE-02, A1828", "/$defs/ConnectionChangedPayload", "member", json.loads(r'''{
  "description": "The payload of a CONNECTION_CHANGED event: one change to an agent's connection to a person (PGE-02; REQ-AUD-001, REQ-PGE-003; INV-12, INV-25; AGENT-13; design v3.4 sections 8.3C item 3 and 8.3D; the Architect's order of 1 Jan 2027). Minor 4.20 of record-event.v4 (AGENT-15). Written by the edge, for the person who signed in with the enterprise's own sign-in (the actor) or as the service for a failure or a key change. The Record is appended first; if the append fails nothing is connected (PERD 32.4). The payload repeats connection-event-payload.v1 without the tenant, the person and the time, which the event already carries. It holds references, a state word before and after and a fixed failure reason: no name, email, code, key or free text. A connection that failed ends as after not_connected.",
  "type": "object",
  "properties": {
    "event": {
      "description": "What changed.",
      "type": "string",
      "enum": [
        "INVITATION_CREATED",
        "INVITATION_CONSUMED",
        "INVITATION_REVOKED",
        "CONNECTION_SIGNIN_RESULT",
        "CONNECTION_CONSENTED",
        "CONNECTION_COMPLETED",
        "CONNECTION_FAILED",
        "CONNECTION_REVOKED",
        "CONNECTION_KEY_CHANGED"
      ]
    },
    "connection_ref": {
      "description": "The connection the change belongs to.",
      "type": "string",
      "pattern": "^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$"
    },
    "invitation_ref": {
      "description": "The invitation the change belongs to, when there is one.",
      "type": "string",
      "pattern": "^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$"
    },
    "before": {
      "description": "The state word before the change.",
      "type": "string",
      "pattern": "^[a-z][a-z_]{0,39}$"
    },
    "after": {
      "description": "The state word after the change.",
      "type": "string",
      "pattern": "^[a-z][a-z_]{0,39}$"
    },
    "failure_reason": {
      "description": "For CONNECTION_FAILED only: one fixed reason, never a description.",
      "type": "string",
      "enum": [
        "no_single_record",
        "wrong_person",
        "agent_not_approved",
        "key_already_bound",
        "consent_voided",
        "invitation_unusable",
        "record_append_failed",
        "approval_withdrawn",
        "agent_never_redeemed",
        "browser_closed"
      ]
    }
  },
  "required": [
    "event",
    "connection_ref"
  ],
  "additionalProperties": false
}''')),
    ("4.19", "O9, A1828", "/$defs/HoldRef", "member", json.loads(r'''{
    "description": "The reference of a held action: hld_ and a ULID-compatible body, the shape of WatchId. One hold has one reference, opaque to every reader; it names no person, no target and no reason (UI-08, O9 of docs#485).",
    "type": "string",
    "pattern": "^hld_[0-9A-Za-z]{2,32}$"
}''')),
    ("4.19", "O9, A1828", "/$defs/HoldVersion", "member", json.loads(r'''{
    "description": "The version of a held action as the operator was shown it: an opaque string the core makes from the hold's action, reason, evidence and policy version (O4: a hold whose state changed is void). 16 to 128 URL-safe characters.",
    "type": "string",
    "pattern": "^[A-Za-z0-9_-]{16,128}$"
}''')),
)
NEW_TYPES = {"PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "AGENT_KEY_LIST_STATE_CHANGED"}
NEW_KINDS = {"DELEGATION_INVALID", "CREDENTIAL_REVOKED", "PROPOSAL_REPLAYED"}
NEW_DEFS = {"ProposalReceivedPayload", "ProposalDeduplicatedPayload", "AgentKeyListState", "AgentKeyListInvalidReason", "AgentKeyListStateChangedPayload"}
FACTS = ["SIGNATURE_VALID", "KEY_BOUND_TO_TOKEN", "KEY_BOUND_TO_AGENT", "FRESHNESS_VALID", "AUDIENCE_MATCH", "TENANT_MATCH", "DELEGATION_PRESENT", "DELEGATION_UNEXPIRED", "DELEGATION_UNREVOKED"]
H = "sha256:" + "ab" * 32
RECEIVED = {"proposal_id": "prp_SYNTH01", "request_id": "0f6b2c3e-1a2b-4c3d-8e9f-0a1b2c3d4e5f", "agent_id": "agt_SYNTH01", "kid": "agk_SYNTH01",
            "delegation_ref": "dlg_SYNTH01", "capability_id": "work.item.move_to_review", "target_ref": "work.item:ITEM001", "body_sha256": H, "params_sha256": H, "signature_sha256": H,
            "key_list_digest": H, "key_list_generation": 1, "assurance": "SESSION", "agent_verification": {"facts": list(FACTS)}}


def raw(name):
    return json.loads((SCHEMA_DIR / name).read_text())


def serialise(doc):
    """The format every record-event schema file is written in: two-space indent, UTF-8 kept as is, one final newline."""
    return (json.dumps(doc, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def strip_additive_minors(doc, minors):
    """A1828: undo each reviewed additive minor on a copy of doc; refuse an entry whose addition is not there exactly as reviewed.
    ("member", value): a member the minor added to the object at the pointer's parent, with exactly this value. ("item", value): a value the
    minor added to the array at the pointer, present exactly once. ("text", s): a run of text the minor inserted into the string at the pointer,
    present exactly once."""
    doc = copy.deepcopy(doc)
    for minor, ruling, pointer, kind, added in minors:
        parts = [part.replace("~1", "/").replace("~0", "~") for part in pointer.split("/")[1:]]
        if kind == "item":
            node = doc
            for part in parts:
                node = node[part]
            if not isinstance(node, list) or node.count(added) != 1:
                raise AssertionError(f"{minor} ({ruling}): the reviewed item is not in {pointer} exactly once")
            node.remove(added)
            continue
        *parents, leaf = parts
        node = doc
        for part in parents:
            node = node[part]
        if kind == "member":
            if node.get(leaf) != added:
                raise AssertionError(f"{minor} ({ruling}): {pointer} is not the reviewed member")
            del node[leaf]
        elif kind == "text":
            if not isinstance(node.get(leaf), str) or node[leaf].count(added) != 1:
                raise AssertionError(f"{minor} ({ruling}): the reviewed text is not in {pointer} exactly once")
            node[leaf] = node[leaf].replace(added, "", 1)
        else:
            raise AssertionError(f"{minor} ({ruling}): unknown kind {kind}")
    return doc


def errs(defname, value):
    v = validator_for("record-event.v6", SCHEMAS, REGISTRY)
    schema = {"$ref": "https://contracts.noema.invalid/record-event.v6.json#/$defs/" + defname}
    return list(v.evolve(schema=schema).iter_errors(value))


class Ben39P1d(unittest.TestCase):
    def test_v5_is_not_edited(self):
        """AGENT-15: a new major beside v5; v5's bytes are unchanged except the reviewed additive minors of record-event.v4 (A1828)."""
        v5 = json.loads((SCHEMA_DIR / "record-event.v5.json").read_bytes())
        self.assertEqual(hashlib.sha256(serialise(strip_additive_minors(v5, V5_ADDITIVE_MINORS))).hexdigest(), V5_SHA256)

    def test_v5_is_written_in_the_format_the_strip_re_serialises(self):
        """A1828: with no minor stripped, the re-serialisation is v5's own bytes, so the stripped compare is a compare of bytes."""
        data = (SCHEMA_DIR / "record-event.v5.json").read_bytes()
        self.assertEqual(serialise(strip_additive_minors(json.loads(data), ())), data)

    def test_the_strip_refuses_an_addition_that_is_not_as_reviewed(self):
        """A1828: an entry whose member, item or text is absent or different fails; the list cannot hide an edit it does not name."""
        v5 = json.loads((SCHEMA_DIR / "record-event.v5.json").read_bytes())
        for entry in V5_ADDITIVE_MINORS:
            minor, ruling, pointer, kind, added = entry
            wrong = (minor, ruling, pointer, kind, added + "x" if kind == "text" else {"$ref": "x"} if kind == "member" else "X_NOT_A_MEMBER")
            with self.subTest(pointer=pointer, kind=kind), self.assertRaises(AssertionError):
                strip_additive_minors(v5, [wrong])
        for kind, value in (("item", "TRIPWIRE_FIRED"), ("member", {"x": 1}), ("text", "never in the file")):
            with self.subTest(kind=kind), self.assertRaises(AssertionError):
                strip_additive_minors({"a": ["TRIPWIRE_FIRED", "TRIPWIRE_FIRED"], "b": {}, "c": "text"}, [("0.0", "test", {"item": "/a", "member": "/b/m", "text": "/c"}[kind], kind, value)])

    def test_v6_carries_every_v5_definition_unchanged(self):
        """AGENT-15, A1062: v6 is v5 plus the Mode 2 additions; nothing else changes (common.v1 read from common.v3, which carries the same definitions)."""
        v5 = json.dumps(raw("record-event.v5.json")["$defs"]).replace("common.v1.json#", "common.v3.json#").replace("record-event.v5.json#", "record-event.v6.json#")
        v5 = json.loads(v5)
        v6 = raw("record-event.v6.json")["$defs"]
        self.assertEqual(set(v6) - set(v5), NEW_DEFS)
        for name, d in v5.items():
            if name in ("RecordEventType", "SecurityKind", "RecordEvent"):
                continue
            self.assertEqual(v6[name], d, name)
        self.assertEqual(set(v6["RecordEventType"]["enum"]) - set(v5["RecordEventType"]["enum"]), NEW_TYPES)
        self.assertEqual(set(v5["RecordEventType"]["enum"]) - set(v6["RecordEventType"]["enum"]), set())
        self.assertEqual(set(v6["SecurityKind"]["enum"]) - set(v5["SecurityKind"]["enum"]), NEW_KINDS)
        self.assertEqual(set(v5["SecurityKind"]["enum"]) - set(v6["SecurityKind"]["enum"]), set())

    def test_no_reference_to_a_legacy_common(self):
        """legacy-versions.json: a new schema references no legacy version."""
        self.assertNotIn("common.v1.json", (SCHEMA_DIR / "record-event.v6.json").read_text())

    def test_received_payload_is_valid(self):
        self.assertEqual(errs("ProposalReceivedPayload", RECEIVED), [])

    def test_received_payload_never_carries_the_reasoning_a_token_or_a_principal(self):
        """A1490: stated reasoning is stored hashed only; no secret; the principal is the actor, never a body member (D2)."""
        for member in ("stated_reasoning", "token", "signature", "principal_id", "tenant_id", "public_key_pem"):
            doc = dict(RECEIVED, **{member: "x"})
            self.assertTrue(errs("ProposalReceivedPayload", doc), member)

    def test_received_payload_requires_all_nine_facts(self):
        """A1512: PROPOSAL_RECEIVED is written only after every check passed."""
        for n in range(9):
            doc = copy.deepcopy(RECEIVED)
            doc["agent_verification"]["facts"] = FACTS[:n] + FACTS[n + 1:]
            self.assertTrue(errs("ProposalReceivedPayload", doc), FACTS[n])
        doc = copy.deepcopy(RECEIVED)
        doc["agent_verification"]["facts"] = FACTS[:8] + [FACTS[0]]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_received_payload_carries_the_replay_key(self):
        """A1518: every accepted signature is recorded; the replay lookup finds it by the hash of its bytes, never the bytes."""
        doc = dict(RECEIVED)
        del doc["signature_sha256"]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_received_payload_names_the_key_list_it_read(self):
        """OD-P-228: the digest and generation of the VALID list the checks read."""
        for member in ("key_list_digest", "key_list_generation"):
            doc = dict(RECEIVED)
            del doc[member]
            self.assertTrue(errs("ProposalReceivedPayload", doc), member)
        self.assertTrue(errs("ProposalReceivedPayload", dict(RECEIVED, key_list_generation=0)))

    def test_received_assurance_is_session_and_nothing_else(self):
        """A1680 (SR finding 5), tied to #1579: for an AGENT the assurance is SESSION, set only by the edge once every check passed (enums.v4 Assurance);
        a PROPOSAL_RECEIVED is written only then, so its assurance is the constant SESSION. UNSPECIFIED and STEP_UP are refused, and so is an absent member."""
        self.assertEqual(errs("ProposalReceivedPayload", dict(RECEIVED, assurance="SESSION")), [])
        for value in ("UNSPECIFIED", "STEP_UP"):
            self.assertTrue(errs("ProposalReceivedPayload", dict(RECEIVED, assurance=value)), value)
        doc = dict(RECEIVED)
        del doc["assurance"]
        self.assertTrue(errs("ProposalReceivedPayload", doc))

    def test_key_list_transition_shapes(self):
        """OD-P-228 point 5, A1556: VALID names digest and generation; INVALID names a reason and no digest."""
        self.assertEqual(errs("AgentKeyListStateChangedPayload", {"to_state": "VALID", "digest": H, "generation": 1}), [])
        self.assertEqual(errs("AgentKeyListStateChangedPayload", {"from_state": "VALID", "to_state": "INVALID", "reason": "TOO_LARGE"}), [])
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "VALID", "generation": 1}))
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "INVALID"}))
        self.assertTrue(errs("AgentKeyListStateChangedPayload", {"to_state": "INVALID", "reason": "TOO_LARGE", "digest": H}))

    def test_the_agent_is_never_the_actor(self):
        """D2: the actor is the represented principal; 'agent' is not a principal kind."""
        kinds = raw("record-event.v6.json")["$defs"]["PrincipalKind"]["enum"]
        self.assertNotIn("agent", kinds)
        self.assertIn("end_user", kinds)
        self.assertNotIn("customer", kinds)



class Ben39P1dEventVersions(unittest.TestCase):
    """A1680 (SR finding 2): contracts/record-event-versions.json (A1136) lists the three Mode 2 types, at the version the chain writer gives them (record/chain
    version.go: SchemaVersionV6, "6.0"), so a writer of a Mode 2 type is held to the table like every other writer and needs no exception in writer_versions_test.go."""

    TABLE = ROOT / "contracts" / "record-event-versions.json"

    def table(self):
        return json.loads(self.TABLE.read_text(encoding="utf-8"))

    def test_the_table_lists_the_three_mode_2_types_at_six_point_zero(self):
        versions = self.table()["versions"]
        for t in sorted(NEW_TYPES):
            self.assertEqual(versions.get(t), {"schema_version": "6.0"}, t)

    def test_the_table_lists_no_other_type_record_event_v4_does_not_have(self):
        v4 = set(SCHEMAS["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(set(self.table()["versions"]) - v4, NEW_TYPES)

    def test_the_table_with_the_mode_2_types_is_valid_and_passes_the_drift_guard(self):
        import drift

        self.assertEqual(list(validator_for("record-event-versions.v2", SCHEMAS, REGISTRY).iter_errors(self.table())), [])  # A1732: the table is a v2 document
        self.assertEqual(drift.check_record_event_versions(SCHEMAS, self.table()), [])

    def test_the_drift_guard_holds_a_mode_2_type_to_six_and_nothing_else_to_six(self):
        import drift

        for change, needle in (
            (lambda v: v["PROPOSAL_RECEIVED"].update(schema_version="4.0"), "PROPOSAL_RECEIVED"),
            (lambda v: v["PROPOSAL_RECEIVED"].update(schema_version="3.0"), "PROPOSAL_RECEIVED"),
            (lambda v: v["AGENT_KEY_LIST_STATE_CHANGED"].update(schema_version="5.0"), "AGENT_KEY_LIST_STATE_CHANGED"),
            (lambda v: v["GRANT_ISSUED"].update(schema_version="6.0"), "GRANT_ISSUED"),
            (lambda v: v["APPROVAL_GRANTED"].update(schema_version="6.0"), "APPROVAL_GRANTED"),
            (lambda v: v.pop("PROPOSAL_DEDUPLICATED"), "PROPOSAL_DEDUPLICATED"),
            (lambda v: v["PROPOSAL_RECEIVED"].update(payload="EffectSlotReservedPayload"), "PROPOSAL_RECEIVED"),
            (lambda v: v["VERIFICATION_READ"].update(also_written_as=["6.0"]), "VERIFICATION_READ"),
            (lambda v: v["PROPOSAL_RECEIVED"].update(also_written_as=["4.0"]), "PROPOSAL_RECEIVED"),
        ):
            doc = copy.deepcopy(self.table())
            doc["versions"].setdefault("PROPOSAL_RECEIVED", {"schema_version": "6.0"})
            doc["versions"].setdefault("PROPOSAL_DEDUPLICATED", {"schema_version": "6.0"})
            doc["versions"].setdefault("AGENT_KEY_LIST_STATE_CHANGED", {"schema_version": "6.0"})
            change(doc["versions"])
            self.assertTrue(any(needle in p for p in drift.check_record_event_versions(SCHEMAS, doc)), needle)

if __name__ == "__main__":
    unittest.main()
