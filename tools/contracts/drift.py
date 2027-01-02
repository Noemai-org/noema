"""Enum drift guard (CON-01 C-2; DEC-2026-10-16 money-and-value-lists §2.4).

state-registry.md is the single normative home of the core value lists. This check fails when
the newest contracts/schemas/enums.vN.json and contracts/state-registry.md (a vendored copy) differ in any way:
a value added, removed or renamed, a list with no registry row, or a registry row with no list. N is found by scanning the versions
present (GOV-22, A2228), never written here. enums.v1 and enums.v2 stay frozen: check_governed holds v2 to v1 plus section 11, and the
pins of test_ben39_p1a hold every older version; a newer version is never edited to fit the registry (AGENT-15).
It also checks that money.v1.json agrees with contracts/currencies.json and with the registry's money row.
"""
import json
import re
from pathlib import Path

CONTRACTS = Path(__file__).resolve().parent.parent.parent / "contracts"
REGISTRY = CONTRACTS / "state-registry.md"
PERD_EVENT_TYPES = CONTRACTS / "perd-32-2-event-types.md"

# registry row (start of the first cell) -> (enum definition, how to read the values cell)
ROWS = {
    "Decision Record · `outcome`": ("DecisionOutcome", "all"),
    "Decision Record · `authority`": ("AuthorityResult", "after:result ∈"),
    "Decision Record · `reason_codes`": ("CoreReasonCode", "before:**Pack codes**"),
    "Decision Record · `evidence_freshness[].limit_set_by`": ("LimitSetBy", "all"),
    "Policy rule template · `evaluation_time`": ("EvaluationTime", "all"),
    "Confirmation request · `approver_requirement`": ("ApproverRequirement", "all"),
    "Confirmation event response": ("ConfirmationResponse", "all"),
    "Confirmation request · terminal state on expiry": ("ConfirmationTerminalState", "all"),
    "Evidence item · `fact_status`": ("FactStatus", "all"),
    "Execution Receipt · `execution_state`": ("ExecutionState", "all"),
    "Transaction · derived state `classification`": ("TransactionClassification", "all"),
    "Capability descriptor · `retry_safety`": ("RetrySafety", "all"),
    "Capability descriptor · `concurrency_control`": ("ConcurrencyControl", "all"),
    "Capability descriptor · `consequence_profile` dimensions": ("ConsequenceLevel", "all"),
    "Capability descriptor · `consequence_profile.irreversibility`": ("Irreversibility", "all"),
    "Outcome Verdict · `verdict`": ("Verdict", "all"),
    "Intent Object · `status`": ("IntentStatus", "all"),
    "Finding severity": ("FindingSeverity", "all"),
}
# Definitions that are not value lists of the registry, each with the reason.
NOT_A_REGISTRY_LIST = {
    "DataSensitivity": "the registry gives examples only (state-registry §10); the schema constrains the shape",
    "Mode": "the registry names Mode 1 and Mode 2 in prose (§10); REQ-TRU-011 needs MODE_2 as a legal, rejected value",
    "AgentVerificationFact": "BEN-39 (A1512): the facts the core's edge established about a Mode 2 proposal, defined in enums.v4 and carried by record-event.v6; the registry has no row for it (reported by GOV-22, A2228 item 4; a registry row would replace this entry)",
}


def parse_rows(text: str) -> dict[str, str]:
    """first cell -> second cell, for every table row whose first cell starts a mapped row."""
    rows = {}
    for line in text.splitlines():
        if not line.startswith("|"):
            continue
        cells = [c.strip() for c in line.strip().strip("|").split(" | ")]
        if len(cells) >= 2:
            rows[cells[0]] = cells[1]
    return rows


def tokens(cell: str, mode: str) -> list[str]:
    if mode.startswith("after:"):
        cell = cell.split(mode[6:], 1)[1]
    elif mode.startswith("before:"):
        cell = cell.split(mode[7:], 1)[0]
    return re.findall(r"`([^`]+)`", cell)


def schema_values(definition: dict) -> list[str]:
    """Values of an enum definition, following oneOf. A ROLE:<role> pattern is read as that token."""
    values = list(definition.get("enum", []))
    for sub in definition.get("oneOf", []):
        values += schema_values(sub)
    pattern = definition.get("pattern", "")
    if pattern.startswith("^ROLE:"):
        values.append("ROLE:<role>")
    return values


ENUMS_FILE = re.compile(r"^enums\.v([0-9]+)\.json$")


def newest_enums_name(schemas: dict) -> str:
    """The file name of the highest enums.vN.json among the schemas, N read from the names present."""
    versions = [int(m.group(1)) for name in schemas if (m := ENUMS_FILE.match(name))]
    if not versions:
        raise ValueError("no enums.vN.json among the schemas")
    return f"enums.v{max(versions)}.json"


def newest_enums(schemas: dict) -> dict:
    return schemas[newest_enums_name(schemas)]


def check_lists(enums: dict, registry_text: str, source: str = "enums.v1.json", extra_rows: dict[str, str] | None = None) -> list[str]:
    """`source` names the enums file in the messages; `extra_rows` (registry row start -> definition) are lists the registry also holds and this version carries."""
    problems = []
    rows = parse_rows(registry_text)
    defs = enums["$defs"]
    table = dict(ROWS)
    table.update({key: (name, "all") for key, name in (extra_rows or {}).items()})
    mapped = {name for name, _ in table.values()}
    for key, (name, mode) in table.items():
        cell = next((v for k, v in rows.items() if k.startswith(key)), None)
        if cell is None:
            problems.append(f"registry has no row '{key}' (for {name})")
            continue
        if name not in defs:
            problems.append(f"{source} has no definition {name} for registry row '{key}'")
            continue
        want = tokens(cell, mode)
        have = schema_values(defs[name])
        if len(want) != len(set(want)):
            problems.append(f"{name}: duplicate value in the registry row")
        if sorted(want) != sorted(have):
            problems.append(f"{source} {name}: registry {sorted(set(want) - set(have))} missing from the schema, schema {sorted(set(have) - set(want))} missing from the registry")
    for name in sorted(set(defs) - mapped - set(NOT_A_REGISTRY_LIST)):
        problems.append(f"{source} defines {name}, which has no registry row (add one, or list it in NOT_A_REGISTRY_LIST with a reason)")
    return problems


def check_money(schemas: dict, registry_text: str) -> list[str]:
    problems = []
    table = json.loads((CONTRACTS / "currencies.json").read_text())["currencies"]
    money = schemas["money.v1.json"]["$defs"]
    if sorted(money["CurrencyCode"]["enum"]) != sorted(table):
        problems.append(f"money.v1.json CurrencyCode {money['CurrencyCode']['enum']} differs from currencies.json {sorted(table)}")
    for code, entry in table.items():
        if not isinstance(entry.get("exponent"), int) or isinstance(entry.get("exponent"), bool) or entry["exponent"] < 0:
            problems.append(f"currencies.json {code}: exponent must be a non-negative integer")
    amount = money["MinorAmount"]
    if (amount.get("type"), amount.get("minimum"), amount.get("maximum")) != ("integer", 0, 9007199254740991):
        problems.append("MinorAmount must be an integer bounded 0..9007199254740991 (M3, M4)")
    money_row = next((v for k, v in parse_rows(registry_text).items() if k.startswith("Currency amount")), "")
    if "9007199254740991" not in money_row:
        problems.append("the registry's money row no longer states the 9007199254740991 ceiling")
    return problems


def perd_event_types(text: str) -> list[str]:
    """Event type names in the PERD §32.2 table. SECURITY_EVENT{kind: ...} and AUDIO_RETAINED{consent_ref} count as their name."""
    names = []
    for line in text.splitlines():
        cells = [c.strip() for c in line.strip().strip("|").split(" | ")] if line.startswith("|") else []
        if len(cells) == 2 and cells[0] not in ("Group", "---"):
            for item in cells[1].split(" · "):
                names.append(re.sub(r"\{.*\}$", "", item.strip()))
    return names


RECORD_EVENT_SCHEMAS = ("record-event.v1.json", "record-event.v2.json", "record-event.v3.json")
# The nine reasons PERD §27.1 and REQ-EXE-003 name for a void grant; v1 lists the first three.
GRANT_VOID_REASONS_V2 = ["INTENT_SUPERSEDED", "STATE_CHANGED", "POLICY_SUPERSEDED", "SIGNATURE_INVALID", "EXPIRED", "BINDING_MISMATCH", "WRITES_DISABLED",
                         "REVALIDATION_UNAVAILABLE", "REJECTED_STALE_VERSION"]


def check_record_event_types(schemas: dict) -> list[str]:
    """Each Record event schema's types must be exactly the PERD §32.2 table (no more, no fewer, no duplicates), and v2 and v3 must list the nine grant-void reasons."""
    want = perd_event_types(PERD_EVENT_TYPES.read_text(encoding="utf-8"))
    problems = []
    if not want or len(want) != len(set(want)):
        problems.append("PERD §32.2 extract is empty or lists an event type twice")
    for name in RECORD_EVENT_SCHEMAS:
        if name not in schemas:
            continue
        have = schemas[name]["$defs"]["RecordEventType"]["enum"]
        if sorted(want) != sorted(have):
            problems.append(f"{name} RecordEventType: PERD §32.2 {sorted(set(want) - set(have))} missing from the schema, schema {sorted(set(have) - set(want))} missing from PERD §32.2")
    for name in ("record-event.v2.json", "record-event.v3.json"):
        if name in schemas:
            reasons = schemas[name]["$defs"]["GrantVoidReason"]["enum"]
            if sorted(reasons) != sorted(GRANT_VOID_REASONS_V2) or len(reasons) != len(set(reasons)):
                problems.append(f"{name} GrantVoidReason {sorted(reasons)} is not the nine reasons of PERD §27.1 {sorted(GRANT_VOID_REASONS_V2)}")
    return problems


# Registry section 11 (A870, A871, A879) and the two delegation rows (A889): first cell (start) -> enums.v2 definition. The registry is the normative home; enums.v2 and record-event.v4 are compared with it.
GOVERNED_ROWS = {
    "Effect state": "EffectState",
    "Finality": "Finality",
    "Slot state": "SlotState",
    "Gate names added by CON-10 part 2": "GovernedWriteGate",
    "Delegation · `actor_kind`": "ActorKind",
    "Delegation · `assurance`": "Assurance",
}
GOVERNED_EVENT_ROW = "Record event types (governed writes)"
# Event types a record-event.v4 minor added after the sixteen of section 11, in order, each with the ruling that added it. They are not governed-write types, so section 11 does not
# list them; record-event.v4 must be v3, then exactly the section 11 types, then exactly these. TRIPWIRE_FIRED: minor 4.9, a tripwire firing written by Execution (A1768, Interim; EXE-13).
# TRUST_REFUSED: minor 4.11, a Trust refusal written by Trust (A205 Q4, Interim; TRU-14).
# HANDOFF_OPENED: minor 4.13, an operator's opening of a console-only handoff (A1891, Interim; EXE-18).
# POLICY_NO_RULE_MATCHED: minor 4.14, a policy version evaluated with no rule of it matching, written by Trust (A2303, Interim; TRU-08).
MINOR_EVENT_TYPES = ["TRIPWIRE_FIRED", "TRUST_REFUSED", "HANDOFF_OPENED", "POLICY_NO_RULE_MATCHED", "HOLD_DECISION_RECORDED", "CONNECTION_CHANGED"]
# CONNECTION_CHANGED: minor 4.20, one change to an agent's connection to a person, written by the edge (PGE-02, design v3.4 8.3D, the Architect's order of 1 Jan 2027, Interim).
# HOLD_DECISION_RECORDED: minor 4.19, an operator's one decision on a held action (O9 of docs#485, Interim; UI-08, A2381).
# Grant-void reasons a record-event.v4 minor added after the nine of v3, in order, each with what added it. CIRCUIT_OPEN: minor 4.14, a void because the capability's circuit is open (CAP-01).
MINOR_GRANT_VOID_REASONS = ["CIRCUIT_OPEN"]


def check_governed(schemas: dict, registry_text: str) -> list[str]:
    """enums.v2 must be enums.v1 plus exactly the registry's section 11 lists; record-event.v4 must be record-event.v3 plus exactly the section 11 event types, then MINOR_EVENT_TYPES."""
    problems = []
    if "enums.v2.json" not in schemas:
        return ["enums.v2.json is missing"]
    rows = parse_rows(registry_text)
    v1, v2 = schemas["enums.v1.json"]["$defs"], schemas["enums.v2.json"]["$defs"]
    for name, definition in v1.items():
        if v2.get(name) != definition:
            problems.append(f"enums.v2.json {name} differs from enums.v1.json (v2 carries every v1 list unchanged)")
    added = sorted(set(v2) - set(v1))
    if added != sorted(GOVERNED_ROWS.values()):
        problems.append(f"enums.v2.json adds {added}, the registry's section 11 lists {sorted(GOVERNED_ROWS.values())}")
    for prefix, name in GOVERNED_ROWS.items():
        key = next((k for k in rows if k.startswith(prefix)), None)
        if key is None:
            problems.append(f"the registry has no section 11 row '{prefix}' for {name}")
            continue
        want, have = tokens(rows[key], "all"), schema_values(v2.get(name, {}))
        if want != have:
            problems.append(f"enums.v2.json {name}: registry {want} vs schema {have}")
    event_key = next((k for k in rows if k.startswith(GOVERNED_EVENT_ROW)), None)
    if event_key is None:
        problems.append(f"the registry has no section 11 row '{GOVERNED_EVENT_ROW}'")
    elif "record-event.v4.json" not in schemas:
        problems.append("record-event.v4.json is missing")
    else:
        v3 = schemas["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"]
        v4 = schemas["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"]
        want = tokens(rows[event_key], "all") + MINOR_EVENT_TYPES
        if v4[: len(v3)] != v3 or v4[len(v3):] != want:
            problems.append(f"record-event.v4.json RecordEventType: registry section 11 lists {sorted(set(want) - set(v4))} missing from the schema, "
                            f"the schema lists {sorted(set(v4[len(v3):]) - set(want))} missing from the registry")
        name = "GrantVoidReason"
        if schemas["record-event.v4.json"]["$defs"][name]["enum"] != schemas["record-event.v3.json"]["$defs"][name]["enum"] + MINOR_GRANT_VOID_REASONS:
            problems.append(f"record-event.v4.json {name} differs from v3 and MINOR_GRANT_VOID_REASONS")
    return problems


EVENT_VERSIONS = CONTRACTS / "record-event-versions.json"
# The payload definitions of the minors 4.1 to 4.8 and the minor a writer puts on its event: the minor that added the definition, or, for RevalidationFailedPayload, the one that last changed it (4.5, A1154), for EffectSlotDispatchedPayload 4.6 (A1662) and for CircuitStateChangedPayload 4.8 (A1548; test_con10_record_event_v41.py, test_con10_record_event_v42.py, test_rec16_record_event_v43.py, test_rec18_record_event_v44.py, test_rec20_record_event_v45.py; GrantVoidedPayload 4.7, A1530, test_rec21_record_event_v47.py; test_cap01_record_event_v48.py).
PAYLOAD_MINOR = {
    "EffectSlotReservedPayload": "4.1", "EffectSlotDispatchedPayload": "4.6", "EffectFindingPayload": "4.5", "ConnectorQualifiedPayload": "4.3", "WorkOrderIssuedPayload": "4.3",
    "EffectSlotAppliedPayload": "4.4", "EffectSlotUnknownPayload": "4.4", "EffectSlotReleasedPayload": "4.4", "ExposureReservedPayload": "4.4", "ExposureReleasedPayload": "4.4",
    "ExposureRecordedPayload": "4.4", "PostRemedyWatchOpenedPayload": "4.4", "PostRemedyWatchClosedPayload": "4.4", "IncidentOpenedPayload": "4.4", "RevalidationFailedPayload": "4.5",
    "GrantVoidedPayload": "4.14", "CircuitStateChangedPayload": "4.8",  # A1530: principal_ref at 4.7, CIRCUIT_OPEN at 4.14 (CAP-01) (4.6 is A1662's, EFFECT_SLOT_DISPATCHED); A1548 at 4.8
    "TripwireFiredPayload": "4.9",  # A1768 (Interim): TRIPWIRE_FIRED, a new type of minor 4.9 (test_exe13_record_event_v49.py)
    "PolicyEvaluatedPayload": "4.10",  # A1593 (Interim): POLICY_EVALUATED, a type of v3 whose payload 4.10 defines (test_tru08_record_event_v410.py)
    "TrustRefusedPayload": "4.14",  # A205 Q4 (Interim): TRUST_REFUSED, a new type of minor 4.11 (test_tru14_record_event_v411.py); A2285: one core code more at 4.14 (test_a2285_enums_v5.py)
    "SlaEvaluatedPayload": "4.12",  # A1862, A1887 (Interim): SLA_EVALUATED, a type of v3 whose payload 4.12 defines (test_tru06_record_event_v412.py)
    "HandoffOpenedPayload": "4.13",  # A1891 (Interim): HANDOFF_OPENED, a new type of minor 4.13 (test_exe18_record_event_v413.py)
    "PolicyNoRuleMatchedPayload": "4.14",  # A2303 (Interim): POLICY_NO_RULE_MATCHED, a new type of minor 4.14 (test_a2303_policy_no_rule_matched.py)
    "PlanCreatedPayload": "4.14",  # A1956 (Interim): PLAN_CREATED (test_g2_record_event_v414.py)
    "ConfirmationReceivedPayload": "4.14",  # TRU-15: CONFIRMATION_RECEIVED, with the optional signed approval (test_g2_record_event_v414.py)
    "ExplanationRenderedPayload": "4.14",  # A1957 (Interim): EXPLANATION_RENDERED, with the optional structured answer (test_g2_record_event_v414.py)
    "ConnectionChangedPayload": "4.20",  # PGE-02 (Interim): CONNECTION_CHANGED, a new type, the last of v4 (test_pge02_record_event_v420.py)
    "HoldDecisionRecordedPayload": "4.19",  # O9 (Interim): HOLD_DECISION_RECORDED, a new type, the last of v4 (test_ui08_record_event_v419.py)
    "TrustRefusedNoIntentPayload": "4.15", "TrustRefusedSummaryPayload": "4.15", "ExplanationNoClaimPayload": "4.15",  # A2156, A2157 (Interim): further forms of TRUST_REFUSED and EXPLANATION_RENDERED, listed in also_written_as (test_g2_record_event_v415.py)
}


def check_record_event_versions(schemas: dict, table: dict | None = None) -> list[str]:
    """record-event-versions.json (A1136): one entry for each type of record-event.v4 and for each type only record-event.v6 has (A1680), and no other; a type with a payload definition
    carries the minor that added the definition (PAYLOAD_MINOR); a type with none carries the version the chain gives it by default, 3.0 for a type of record-event.v3, 4.0 for a type only
    v4 has and 6.0 for a type only v6 has; every definition named exists; an earlier form never repeats the version."""
    if table is None:
        table = json.loads(EVENT_VERSIONS.read_text(encoding="utf-8"))
    v3 = schemas["record-event.v3.json"]["$defs"]["RecordEventType"]["enum"]
    v4 = schemas["record-event.v4.json"]["$defs"]["RecordEventType"]["enum"]
    v6_only = set(schemas["record-event.v6.json"]["$defs"]["RecordEventType"]["enum"]) - set(v4)
    defs = schemas["record-event.v4.json"]["$defs"]
    versions = table["versions"] if "versions" in table else table
    problems = []
    for t in sorted((set(v4) | v6_only) - set(versions)):
        problems.append(f"record-event-versions.json has no entry for {t}")
    for t in sorted(set(versions) - set(v4) - v6_only):
        problems.append(f"record-event-versions.json lists {t}, which neither record-event.v4 nor record-event.v6 has")
    for t, entry in versions.items():
        got = entry["schema_version"]
        for key in ("payload", "served"):
            if key in entry and entry[key] not in defs:
                problems.append(f"{t}: {key} {entry[key]} is not a definition of record-event.v4")
        if entry.get("payload") in PAYLOAD_MINOR and entry["schema_version"] != PAYLOAD_MINOR[entry["payload"]]:
            problems.append(f"{t}: schema_version {got} is not {PAYLOAD_MINOR[entry['payload']]}, the minor of {entry['payload']}")
        elif "payload" in entry and entry["payload"] not in PAYLOAD_MINOR:
            problems.append(f"{t}: payload {entry['payload']} is not a payload definition of a minor 4.1 to 4.20")
        elif "payload" not in entry and got != default_version(t, v3, v6_only):
            problems.append(f"{t}: with no payload definition the schema_version is the chain default {default_version(t, v3, v6_only)}, not {got}")
        if any((t in v6_only) != v.startswith("6.") for v in [got, *entry.get("also_written_as", [])]):
            problems.append(f"{t}: schema_version {got}: a type only record-event.v6 has is written at major 6 only, and no other type is (A1680)")
        if got.startswith("3.") and t not in v3:
            problems.append(f"{t}: schema_version {got} names record-event.v3, which does not have the type")
        if got in entry.get("also_written_as", []):
            problems.append(f"{t}: also_written_as repeats the schema_version {got}")
    return problems


def default_version(event_type: str, v3: list, v6_only: set) -> str:
    """The version the chain writer gives a type when the caller names none (services/core/record/chain/version.go versionOf)."""
    if event_type in v3:
        return "3.0"
    return "6.0" if event_type in v6_only else "4.0"


TABLE_CHECKS = [("record-event-versions.json against record-event.v4 and v6", check_record_event_versions)]  # (label, callable(schemas) -> list[str]); validate.py runs each


def check(schemas: dict, _registry) -> list[str]:
    text = REGISTRY.read_text(encoding="utf-8")
    newest = newest_enums_name(schemas)
    return (check_lists(schemas[newest], text, newest, GOVERNED_ROWS) + check_money(schemas, text) + check_record_event_types(schemas) + check_governed(schemas, text)
            + [p for _, fn in TABLE_CHECKS for p in fn(schemas)])
