"""packcheck: every pack check, with one code path for the command line, the tests and CI (SoT 15.4, REQ-CAP-001, REQ-AG-001, REQ-AG-002).

Each problem is (check, message). Checks: schema, references, capability, predicate, graph, routing, disambiguation, roles, reasons, templates, conformance.
Not checked here: 'a capability has no benchmark cases' (AGENT-06): no benchmark case set exists yet.
"""
from __future__ import annotations

import fnmatch
import hashlib
import importlib.util
import json
import os
import re
import sys
import unicodedata
import zoneinfo
from fractions import Fraction
from pathlib import Path

import predicate

ROOT = Path(__file__).resolve().parent.parent.parent
sys.path.insert(0, str(ROOT / "tools/contracts"))  # validate.py imports drift.py from its own folder
_spec = importlib.util.spec_from_file_location("contracts_validate", ROOT / "tools/contracts/validate.py")
validate = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(validate)  # type: ignore[union-attr]

Problem = tuple[str, str]
CONSEQUENCE = ("financial", "customer", "regulatory", "access", "operational")
RANK = {"R0_read": 0, "R0_internal": 0, "R1_append_only": 1, "R2_non_monetary_write": 2, "R3_regulatory_write": 3, "R4_monetary_write": 4}
KIND_RANKS = {"READ": {"R0_read"}, "INTERNAL": {"R0_internal"}, "WRITE": {"R1_append_only", "R2_non_monetary_write", "R3_regulatory_write"}}
FREE_FORM = re.compile(r"[@:/\\ ]|^https?", re.I)
CORE_REASON_CODES: set[str] = set()
# A555: what a candidate label may show. The fields are the candidates contract's (the allowed list is derived, so a field added there is never shown by accident: it must be allowed here
# by name); the candidate id, the resource reference and the alias flag are never in a label (REQ-AMB-004, AGENT-13). The currency is shown with the amount and is not asked by itself.
# A778 D1: the candidates contract is v2, which has no name; the recipient is shown by its ordinal (`counterparty_ordinal`, the number of `counterparty_ref`), and the match, the reference and the
# alias flag are never shown.
_CANDIDATE_FIELDS = frozenset(json.loads((ROOT / "contracts/schemas/candidates-response.v2.json").read_text())["$defs"]["Candidate"]["properties"])
LABEL_ATTRIBUTES = (_CANDIDATE_FIELDS - {"candidate_id", "resource_ref", "beneficiary_alias_match", "recipient_match", "counterparty_ref"}) | {"counterparty_ordinal"}
ASKABLE_ATTRIBUTES = LABEL_ATTRIBUTES - {"currency"}
LABEL_MEMBERS = ("options_key", "display_template", "attribute_order")
PLACEHOLDER = re.compile(r"\{attr:([a-z][a-z0-9_]*)\}")


def implied_rank(consequence: dict, side_effect: str) -> int:
    """The least risk class a consequence profile allows (SoT 43.8: the declared class may never be lower).

    Reused as ported from the 15 October packcheck (commit ce8897e); the heuristic is not in the SoT or PERD,
    so it is kept exactly and listed as an open decision in the T2 report.
    """
    if side_effect in ("", "NONE"):
        return 0
    if consequence["financial"] != "NONE":
        return 4
    if consequence["regulatory"] == "HIGH":
        return 3
    if side_effect == "APPENDS_RECORD" and consequence["customer"] == "NONE":
        return 1
    if consequence["customer"] != "NONE" or consequence["operational"] != "NONE":
        return 2
    if consequence["regulatory"] == "LOW":
        return 1
    return 0


def load_graphs(pack: dict, base: Path) -> tuple[dict[str, dict], list[Problem]]:
    graphs, problems = {}, []
    schemas = validate.load_schemas()
    registry = validate.make_registry(schemas)
    checker = validate.validator_for("action-graph.v2", schemas, registry)
    for rel in pack.get("action_graph_files", []):
        path = base / rel
        if not path.exists():
            problems.append(("schema", f"graph file {rel} does not exist"))
            continue
        try:
            doc = validate.load_strict(path)
        except ValueError as exc:
            problems.append(("schema", f"{rel}: {exc}"))
            continue
        errs = list(checker.iter_errors(doc))
        problems += [("schema", f"{rel}: {'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
        if not errs:
            graphs[rel] = doc
    return graphs, problems


CURRENCY_CODE = re.compile(r"[A-Z]{3}")
FIVE_DIGITS = re.compile(r"[0-9]{5}")


def has_units_contract(pack: dict) -> bool:
    """A pack written to pack.v2 or later (major 2 or 3) must declare its units (A946). The major is read as text and compared with the known majors, never converted to an integer, so a
    schema_version of any length is reported by the schema check and cannot raise (Codex P3 on noema#1291)."""
    m = re.match(r"^([0-9]+)\.", str(pack.get("schema_version", "")))
    return bool(m) and m[1] in ("2", "3")


def check_schema(pack: dict) -> list[Problem]:
    schemas = validate.load_schemas()
    registry = validate.make_registry(schemas)
    major = str(pack.get("schema_version", "1")).split(".")[0]  # a pack declares the contract major it is written to (PCK-06, A922; PCK-07, A1127); any other major keeps the pack.v1 reading
    errs = validate.validator_for({"2": "pack.v2", "3": "pack.v3"}.get(major, "pack"), schemas, registry).iter_errors(pack)
    return [("schema", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]


def check_quantity_units(pack: dict) -> list[Problem]:
    """A946 (amends A905, A922; N18): a pack.v2 that has a Quantity slot declares `units[]`. There is no fallback for v2. A pack.v1 keeps the gate's transitional check and is not refused
    (debt entry in status/UND-19-n18.md: it goes when the fin pack moves to pack.v2)."""
    if not has_units_contract(pack) or pack.get("units"):
        return []
    slots = [f"{n['node_id']}.{s['name']}" for n in pack.get("intent_nodes", []) for s in n.get("slots", []) if s.get("type") == "Quantity"]
    return [("units", f"a pack.v2 has a Quantity slot ({', '.join(slots)}) and declares no units[]: the pack is the only source of what a unit is (A946)")] if slots else []


def check_references(pack: dict) -> list[Problem]:
    out: list[Problem] = []
    caps = {c["capability_id"] for c in pack["capabilities"]}
    outs = {o["outcome_id"] for o in pack["outcome_definitions"]}
    srcs = {s["source_id"] for s in pack["evidence_sources"]}
    clocks = {c["clock_id"] for c in pack["clocks"]}
    profiles = {t["profile_id"] for t in pack["trust_profiles"]}
    rules = {r["rule_id"] for r in pack["policy"]["rules"]}
    nodes = {n["node_id"] for n in pack["intent_nodes"]}
    codes = {r["code"] for r in pack["reason_catalogue"]}

    def need(kind, ref, known, where):
        if ref not in known:
            out.append(("references", f"{where}: {kind} {ref!r} is not defined in the pack"))

    for n in pack["intent_nodes"]:
        if n["trust_profile"] is not None:
            need("trust profile", n["trust_profile"], profiles, n["node_id"])
        for o in n["outcome_definitions"]:
            need("outcome definition", o, outs, n["node_id"])
        for s in n["slots"]:
            if s.get("references") == "capability" and not caps:
                out.append(("references", f"{n['node_id']}: slot {s['name']} references capabilities but none is registered"))
    for t in pack["trust_profiles"]:
        for kind, ids, known in (("capability", t["prohibited_capabilities"], caps), ("evidence source", t["evidence_required"], srcs),
                                 ("clock", t["clocks"], clocks), ("policy template", t["policy_templates"], rules)):
            for i in ids:
                need(kind, i, known, t["profile_id"])
        for i in t["prohibited_capabilities"]:
            c = next((c for c in pack["capabilities"] if c["capability_id"] == i), None)
            if c is not None and not c["prohibited"]:
                out.append(("references", f"{t['profile_id']}: prohibited_capabilities names {i}, which is registered as allowed"))
    for o in pack["outcome_definitions"]:
        for i in o["intent_nodes"]:
            need("intent node", i, nodes, o["outcome_id"])
        for v in o["verification_sources"]:
            need("evidence source", v["source"], srcs, o["outcome_id"])
        if "sla" in o:
            need("clock", o["sla"]["clock"], clocks, o["outcome_id"])
    for c in pack["capabilities"]:
        need("outcome definition", c["expected_outcome"], outs, c["capability_id"])
        need("evidence source", c["verification"]["source"], srcs, c["capability_id"])
        for i in c["policy_templates"]:
            need("policy template", i, rules, c["capability_id"])
    for r in pack["policy"]["rules"]:
        for i in r["applies_to"]:
            need("capability or intent node", i, caps | nodes, r["rule_id"])
    for d in pack.get("evidence_descriptors", []):
        need("evidence source", d["source"], srcs, f"descriptor {d['entity']}")
    return out


def check_reasons(pack: dict) -> list[Problem]:
    """DEC-2026-10-16 money-and-value-lists 2.3 / 2.4: a pack code stays in the pack's namespace and never reuses a core code."""
    out: list[Problem] = []
    ns = f"{pack['pack_id']}.reason."
    codes = set()
    for r in pack["reason_catalogue"]:
        if not r["code"].startswith(ns):
            out.append(("reasons", f"reason code {r['code']!r} is outside the pack namespace {ns!r}"))
        if r["code"] in CORE_REASON_CODES:
            out.append(("reasons", f"reason code {r['code']!r} reuses a core code"))
        codes.add(r["code"])
    for r in pack["policy"]["rules"]:
        code = r["reason_code"]
        if code in CORE_REASON_CODES:
            continue
        if code not in codes:
            out.append(("reasons", f"{r['rule_id']}: reason code {code!r} is neither a core code nor in the pack's catalogue"))
    return out


def check_capabilities(pack: dict) -> list[Problem]:
    out: list[Problem] = []
    for c in pack["capabilities"]:
        cid, cp = c["capability_id"], c.get("consequence_profile")
        if not cp or any(k not in cp for k in (*CONSEQUENCE, "irreversibility")):
            out.append(("capability", f"{cid}: consequence profile is incomplete"))
            continue
        declared = RANK.get(c["risk_class"])
        if declared is None:
            out.append(("capability", f"{cid}: unknown risk class {c['risk_class']!r}"))
            continue
        implied = implied_rank(cp, c.get("side_effect_class", ""))
        if not c["prohibited"] and declared < implied:
            out.append(("capability", f"{cid}: declared {c['risk_class']} is lower than the class its consequence profile implies (R{implied})"))
        if cp["financial"] != "NONE" and not c["prohibited"] and c.get("concurrency_control") != "CONDITIONAL_WRITE":
            out.append(("capability", f"{cid}: a financial-consequence capability needs CONDITIONAL_WRITE (INV-27)"))
        if declared >= 1 and not c["prohibited"]:
            if not c.get("verification", {}).get("method") or c["verification"]["method"] == "none":
                out.append(("capability", f"{cid}: a write capability needs a verification method"))
            if not c.get("recovery"):
                out.append(("capability", f"{cid}: a write capability needs a recovery list"))
        if c["prohibited"] and (c.get("recovery") or c["verification"]["method"] == "independent_read"):
            out.append(("capability", f"{cid}: a prohibited capability carries no executable path"))
    return out


def check_compensation(pack: dict) -> list[Problem]:
    """REQ-CAP-004 (A631, A647): recovery is declared, never improvised. A REVERSIBLE or COMPENSABLE capability declares a compensation; an IRREVERSIBLE one declares ESCALATE_ONLY and
    nothing else; an INVERSE_CAPABILITY names a capability that is itself registered, not prohibited and not the capability itself; a prohibited capability declares no compensation and
    has no adapter (BD-08, REQ-CAP-002). The shape (the three values, the mapping that goes with an inverse) is capability-descriptor.v2's."""
    out: list[Problem] = []
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    for cid, c in caps.items():
        if c["prohibited"]:
            if "compensation" in c or "inverse_mapping" in c:
                out.append(("compensation", f"{cid}: a prohibited capability declares no compensation and has no adapter"))
            continue
        declared = c.get("compensation")
        irreversibility = (c.get("consequence_profile") or {}).get("irreversibility")
        if declared is None:
            out.append(("compensation", f"{cid}: a {irreversibility or 'registered'} capability needs a declared compensation"))
            continue
        if irreversibility == "IRREVERSIBLE" and declared != "ESCALATE_ONLY":
            out.append(("compensation", f"{cid}: an IRREVERSIBLE capability declares ESCALATE_ONLY and nothing else (it declares {declared})"))
        if declared == "INVERSE_CAPABILITY":
            inverse = (c.get("inverse_mapping") or {}).get("capability_id")
            if inverse == cid:
                out.append(("compensation", f"{cid}: the inverse capability is itself"))
            elif inverse not in caps:
                out.append(("compensation", f"{cid}: the inverse capability {inverse!r} is not registered in the pack"))
            elif caps[inverse]["prohibited"]:
                out.append(("compensation", f"{cid}: the inverse capability {inverse} is prohibited"))
    return out


def check_tenant_zone(pack: dict) -> list[Problem]:
    """A647, A650 (REQ-DATA-002): `tenant_zone` is an IANA zone name the tz database knows. The synthetic tenant uses Africa/Lagos. Fails closed: with no tz database to ask, a zone is refused."""
    zone = pack.get("tenant_zone")
    if zone is None:
        return []
    try:
        zoneinfo.ZoneInfo(zone)
    except (zoneinfo.ZoneInfoNotFoundError, ValueError, OSError):
        return [("tenant_zone", f"tenant_zone {zone!r} is not an IANA zone name the tz database knows")]
    return []


def check_graph_link(pack: dict, graphs: dict[str, dict]) -> list[Problem]:
    """A645, A647: an intent node's `action_graph` names a graph the pack declares."""
    known = {g["graph_id"] for g in graphs.values()}
    return [("graph_link", f"{n['node_id']}: action_graph {n['action_graph']!r} is not a graph the pack declares")
            for n in pack["intent_nodes"] if "action_graph" in n and n["action_graph"] not in known]


def predicates_of(pack: dict, graphs: dict[str, dict]):
    for o in pack["outcome_definitions"]:
        yield f"{o['outcome_id']}.success_predicate", o["success_predicate"]
    for r in pack["policy"]["rules"]:
        yield f"{r['rule_id']}.condition", r["condition"]
    for c in pack["capabilities"]:
        for i, p in enumerate(c.get("preconditions", [])):
            yield f"{c['capability_id']}.preconditions[{i}]", p
    for rel, g in graphs.items():
        yield f"{g['graph_id']}.applies_when", g["applies_when"]
        for n in g["nodes"]:
            for i, p in enumerate(n["preconditions"]):
                yield f"{g['graph_id']}.{n['node_id']}.preconditions[{i}]", p
            for i, p in enumerate(n["postconditions"]):
                yield f"{g['graph_id']}.{n['node_id']}.postconditions[{i}]", p
        for e in g["edges"]:
            if e["condition"]:
                yield f"{g['graph_id']}.edge[{e['node_id']}<-{e['depends_on']}].condition", e["condition"]


def check_predicates(pack: dict, graphs: dict[str, dict]) -> list[Problem]:
    items = list(predicates_of(pack, graphs))
    if items and "evidence_descriptors" not in pack:
        return [("predicate", "the pack holds predicates but declares no evidence_descriptors to type-check them against")]
    scope = predicate.Scope.from_pack(pack)
    out: list[Problem] = []
    for where, text in items:
        try:
            t = predicate.check(text, scope)
        except predicate.PredicateError as exc:
            out.append(("predicate", f"{where}: {exc}"))
            continue
        if t != predicate.BOOL:
            out.append(("predicate", f"{where}: must be Boolean, found {t[0]}"))
    return out


def slot_type(slot: dict) -> predicate.Type:
    """The predicate type of an intent node's slot: a Reference with a closed vocabulary is an Enum of it, any other slot is opaque (compared only with null or, for a Reference, a string)."""
    if slot["type"] == "Reference":
        return ("Enum", frozenset(slot["vocabulary"])) if slot.get("vocabulary") else predicate.REF
    return (slot["type"],)


def check_write_when(pack: dict) -> list[Problem]:
    """A364 (interim, relayed): an intent node's `write_when` is a predicate over the node's own slots (an absent slot is null): it parses, is Boolean and names only those slots."""
    out: list[Problem] = []
    for n in pack["intent_nodes"]:
        if "write_when" not in n:
            continue
        where = f"{n['node_id']}.write_when"
        try:
            t = predicate.check(n["write_when"], predicate.Scope({}, {s["name"]: slot_type(s) for s in n["slots"]}))
        except predicate.PredicateError as exc:
            out.append(("predicate", f"{where}: {exc}"))
            continue
        if t != predicate.BOOL:
            out.append(("predicate", f"{where}: must be Boolean, found {t[0]}"))
    return out


def check_write_when_link(pack: dict, graphs: dict[str, dict]) -> list[Problem]:
    """REQ-TRU-004, REQ-CAP-001 (SR's request on noema#935; INV-01): the Writes rule reads an intent node with no `write_when` as never writing, so the pack data alone decides the
    direction that draws less scrutiny. A node whose `action_graph` calls an allowed capability that writes (a risk class above R0) therefore carries a `write_when`. A node with no
    graph, or a graph that only reads, needs none. A graph the pack does not declare is `graph_link`'s to refuse."""
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    by_id = {g["graph_id"]: g for g in graphs.values()}
    out: list[Problem] = []
    for n in pack["intent_nodes"]:
        graph = by_id.get(n.get("action_graph"))
        if graph is None or "write_when" in n:
            continue
        writers = sorted({node["capability_id"] for node in graph["nodes"]
                          if node["capability_id"] in caps and not caps[node["capability_id"]]["prohibited"] and RANK.get(caps[node["capability_id"]]["risk_class"], 0) >= 1})
        if writers:
            out.append(("write_when", f"{n['node_id']}: its action graph {graph['graph_id']} calls {', '.join(writers)}, which write, so the node needs a write_when (a node with none is read as never writing)"))
    return out


def check_recon_rules(doc: object) -> list[Problem]:
    """A659 (interim, relayed, not yet committed; REQ-RES-005): the pack's rules file is a `recon-rule-set.v1` document. From version 2 each compared pair and each single-valued field
    declares `convergence_window_seconds` (at least 0, A708); version 1 declares none. A message names the place and the rule, never a value of the document. That a window equals the smaller
    freshness limit of its pair (A641) is not checked here: it needs the evidence mapping's entity-to-source link."""
    schemas = validate.load_schemas()
    errs = validate.validator_for("recon-rule-set", schemas, validate.make_registry(schemas)).iter_errors(doc)
    found = sorted({(("/".join(map(str, e.absolute_path)) or "(root)"), e.message if e.validator == "required" else f"fails {e.validator}") for e in errs})
    return [("recon_rules", f"{where}: {what}") for where, what in found[:20]]


# A774 (interim, relayed): how a bound plan param is disclosed in the receipt's step_params. A param the binding's `disclosure` does not list is HASHED, the safest of the three.
DEFAULT_DISCLOSURE = "HASHED"
# A param whose name has one of these words, or whose predicate variable is a Reference, is an identifier, an account or a name: VERBATIM is refused for it.
IDENTIFIER_WORDS = frozenset({"id", "ref", "reference", "account", "name", "number", "iban", "msisdn", "phone", "email"})


def disclosure_of(binding: dict, param: str) -> str:
    """The disclosure of one bound plan param of a binding: the binding's own, else HASHED (A774)."""
    return (binding.get("disclosure") or {}).get(param, DEFAULT_DISCLOSURE)


# A1316, A1317: the two params that name the case system's own case and queue are Noema's own references, not a person's, and a verification must compare them as they are. They may be VERBATIM
# only in a binding that declares its subject variable explicitly (see check_outcome_bindings); verbatim_allowed itself is A774's rule, unchanged.
INTERNAL_PARAMS = frozenset({"case_id", "owner_queue"})


def verbatim_allowed(param: str, variable_type: str | None) -> bool:
    """Whether a param may be written VERBATIM: not when its predicate variable is a Reference, and not when a word of its name says identifier, account or name (A774)."""
    if variable_type == "Reference":
        return False
    return not (set(param.split("_")) & IDENTIFIER_WORDS)


def check_outcome_bindings(pack: dict, pack_dir: Path) -> list[Problem]:
    """A723 (interim, relayed; REQ-VER-001, REQ-EXE-006; INV-14): the pack's optional `outcome_bindings`. A binding is of a declared, non-prohibited write capability (a risk class above R0),
    once; it names that capability's own `expected_outcome` and `retry_safety`; each variable is one the pack declares in `predicate_variables` and the outcome's success predicate reads;
    and a `PLAN_PARAM:<param>` source names an input of the capability's own input schema. A message names the place and the rule, never a value. A pack with none is valid."""
    out: list[Problem] = []
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    outcomes = {o["outcome_id"]: o for o in pack["outcome_definitions"]}
    declared = pack.get("predicate_variables", {})
    seen: set[str] = set()
    for b in pack.get("outcome_bindings", []):
        cap_id = b["capability_id"]
        where = f"outcome_bindings[{cap_id}]"
        if cap_id in seen:
            out.append(("outcome_bindings", f"{where}: bound twice"))
        seen.add(cap_id)
        cap = caps.get(cap_id)
        if cap is None:
            out.append(("outcome_bindings", f"{where}: the capability is not declared"))
            continue
        if cap["prohibited"] or RANK.get(cap["risk_class"], 0) < 1:
            out.append(("outcome_bindings", f"{where}: only a declared, non-prohibited write capability has a binding"))
            continue
        if b["outcome_id"] != cap["expected_outcome"]:
            out.append(("outcome_bindings", f"{where}: outcome_id is not the capability's expected_outcome"))
        if b["retry_safety"] != cap["retry_safety"]:
            out.append(("outcome_bindings", f"{where}: retry_safety is not the capability's own"))
        subject = b.get("subject_variable")
        predicate = (outcomes.get(b["outcome_id"]) or {}).get("success_predicate", "")
        if subject is None:
            out.append(("outcome_bindings", f"{where}: subject_variable is required: the binding declares which of its variables names the subject"))
        elif b["variables"].get(subject) in (None, "EPOCH"):
            out.append(("outcome_bindings", f"{where}: subject_variable must be one of the binding's variables, and never the one bound to EPOCH"))
        elif not re.search(rf"(?<![\w.]){re.escape(subject)}(?![\w])", predicate):
            out.append(("outcome_bindings", f"{where}: the outcome's success predicate never reads subject_variable {subject}"))
        # A1317: the one allowance of this rule. Whatever the subject variable's source, a binding that declares it explicitly, among its variables, read by its predicate, may disclose INTERNAL_PARAMS VERBATIM.
        subject_declared = subject is not None and b["variables"].get(subject) not in (None, "EPOCH") and re.search(rf"(?<![\w.]){re.escape(subject)}(?![\w])", predicate) is not None
        try:
            inputs = set(validate.load_strict(pack_dir / cap["input_schema"]).get("properties", {}))
        except (OSError, ValueError, KeyError):
            inputs = None
        # A1522: the one other allowance. The PLAN_PARAM a declared subject variable is sourced from may be VERBATIM whatever its name: it is the subject slot's resolved Noema resource
        # reference, never text a person typed (test_governed_subject pins that chain). Any other param with an identifier word stays refused.
        subject_param = b["variables"][subject].split(":", 1)[1] if subject_declared and b["variables"][subject].startswith("PLAN_PARAM:") else None
        epochs = sorted(n for n, source in b["variables"].items() if source == "EPOCH")
        if len(epochs) > 1:
            out.append(("outcome_bindings", f"{where}: EPOCH binds more than one variable ({', '.join(epochs)}), once at most"))
        for n in epochs:
            kind = (declared.get(n) or {}).get("type")
            if kind is not None and kind != "Integer":
                out.append(("outcome_bindings", f"{where}: {n}: EPOCH is a whole number, so the variable must be Integer, found {kind}"))
        if epochs and "SUBJECT" not in b["variables"].values():
            out.append(("outcome_bindings", f"{where}: EPOCH is the subject's epoch, so the binding also binds a variable to SUBJECT"))
        for name, source in sorted(b["variables"].items()):
            if name not in declared:
                out.append(("outcome_bindings", f"{where}: {name} is not a predicate variable the pack declares"))
            elif not re.search(rf"(?<![\w.]){re.escape(name)}(?![\w])", predicate):
                out.append(("outcome_bindings", f"{where}: the outcome's success predicate never reads {name}"))
            if source.startswith("PLAN_PARAM:") and inputs is not None and source.split(":", 1)[1] not in inputs:
                out.append(("outcome_bindings", f"{where}: {name}: the param is not an input of {cap_id}"))
        params = {source.split(":", 1)[1]: name for name, source in b["variables"].items() if source.startswith("PLAN_PARAM:")}
        for param, how in sorted((b.get("disclosure") or {}).items()):
            if param not in params:
                out.append(("outcome_bindings", f"{where}: disclosure names {param}, which is not a PLAN_PARAM of the binding"))
            elif how == "VERBATIM" and not (verbatim_allowed(param, (declared.get(params[param]) or {}).get("type")) or (param in INTERNAL_PARAMS and subject_declared) or param == subject_param):
                out.append(("outcome_bindings", f"{where}: disclosure of {param} cannot be VERBATIM: it is an identifier, an account or a name"))
    return out


def check_subject_slot(pack: dict) -> list[Problem]:
    """A520 (interim; DEBT-54): an intent node's optional `subject_slot` names a Resource slot of the SAME node, the slot whose resolved reference is the subject of the intent (the
    core reads the name from the pack, INV-14). A node with no such slot declares none."""
    out: list[Problem] = []
    for n in pack["intent_nodes"]:
        if "subject_slot" not in n:
            continue
        name = n["subject_slot"]
        slot = next((s for s in n["slots"] if s["name"] == name), None)
        if slot is None:
            out.append(("subject", f"{n['node_id']}: subject_slot {name!r} is not a slot of the node"))
        elif slot["type"] != "Resource":
            out.append(("subject", f"{n['node_id']}: subject_slot {name!r} must be a Resource slot, found {slot['type']}"))
    return out


def check_graph_params(pack: dict, graphs: dict[str, dict], pack_dir: Path) -> list[Problem]:
    """A369 (interim, relayed): a node that declares `params` declares exactly the inputs of its capability (every required input covered, no extra), once each; its slots and map keys
    are the intent nodes' own, its map values are `case_reasons`, its facts are declared predicate variables and its policy params are carried by a PERMIT rule of the capability (and
    an owner_queue is in the routing allowlist). A node without `params` declares none (absent means no params)."""
    out: list[Problem] = []
    out += [("reasons", f"case_reasons: duplicate code {c!r}") for c in sorted({r["code"] for r in pack.get("case_reasons", [])}) if [x["code"] for x in pack["case_reasons"]].count(c) > 1]
    codes = {r["code"] for r in pack.get("case_reasons", [])}
    slots = {s["name"]: s for n in pack["intent_nodes"] for s in n["slots"]}
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    allow = set(pack.get("routing_allowlist", []))
    for g in graphs.values():
        for n in g["nodes"]:
            if "params" not in n:
                continue
            where = f"{g['graph_id']}.{n['node_id']}"
            names = [p["name"] for p in n["params"]]
            out += [("graph", f"{where}: declares param {d!r} more than once") for d in sorted({x for x in names if names.count(x) > 1})]
            cap = caps.get(n["capability_id"])
            if cap is None:
                continue
            path = pack_dir / cap["input_schema"]
            if not path.is_file():
                out.append(("graph", f"{where}: the input schema {cap['input_schema']} of {cap['capability_id']} does not exist"))
                continue
            schema = validate.load_strict(path)
            out += [("graph", f"{where}: required input {r!r} of {cap['capability_id']} has no param") for r in schema.get("required", []) if r not in names]
            out += [("graph", f"{where}: param {x!r} is not an input of {cap['capability_id']}") for x in sorted(set(names)) if x not in schema.get("properties", {})]
            for p in n["params"]:
                if "slot" in p and p["slot"] not in slots:
                    out.append(("graph", f"{where}: param {p['name']!r}: {p['slot']!r} is not a slot of any intent node"))
                if "map" in p:
                    m = p["map"]
                    if m["from"] not in slots:
                        out.append(("graph", f"{where}: param {p['name']!r}: {m['from']!r} is not a slot of any intent node"))
                    else:
                        vocab = set(slots[m["from"]].get("vocabulary", []))
                        out += [("graph", f"{where}: param {p['name']!r}: map key {k!r} is not in the vocabulary of slot {m['from']!r}") for k in m["values"] if k not in vocab]
                    out += [("graph", f"{where}: param {p['name']!r}: map value {v!r} is not in case_reasons") for v in m["values"].values() if v not in codes]
                if "fact" in p and p["fact"] not in pack.get("predicate_variables", {}):
                    out.append(("graph", f"{where}: param {p['name']!r}: fact {p['fact']!r} is not a declared predicate variable"))
                if "policy_param" in p:
                    carriers = [r for r in pack["policy"]["rules"] if r["effect"] == "PERMIT" and cap["capability_id"] in r["applies_to"] and p["policy_param"] in r.get("params", {})]
                    if not carriers:
                        out.append(("graph", f"{where}: param {p['name']!r}: no PERMIT rule of {cap['capability_id']} carries policy param {p['policy_param']!r}"))
                    if p["policy_param"] == "owner_queue":
                        out += [("graph", f"{where}: policy owner_queue {r['params']['owner_queue']!r} of {r['rule_id']} is not in routing_allowlist") for r in carriers if r["params"]["owner_queue"] not in allow]
    return out


def check_graphs(pack: dict, graphs: dict[str, dict]) -> list[Problem]:
    out: list[Problem] = []
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    for rel, g in graphs.items():
        ids = [n["node_id"] for n in g["nodes"]]
        if len(set(ids)) != len(ids):
            out.append(("graph", f"{g['graph_id']}: duplicate node_id"))
        known = set(ids)
        for n in g["nodes"]:
            where = f"{g['graph_id']}.{n['node_id']}"
            c = caps.get(n["capability_id"])
            if c is None:
                out.append(("graph", f"{where}: capability {n['capability_id']!r} is not registered"))
                continue
            if c["prohibited"]:
                out.append(("graph", f"{where}: capability {n['capability_id']} is PROHIBITED and can never be a node (INV-18)"))
                continue
            if c["risk_class"] not in KIND_RANKS[n["kind"]]:
                out.append(("graph", f"{where}: a {n['kind']} node cannot hold {n['capability_id']} ({c['risk_class']})"))
            if n["kind"] == "WRITE":
                if n["recovery_ref"] is None:
                    out.append(("graph", f"{where}: a WRITE node needs a recovery_ref"))
                elif n["recovery_ref"] not in c.get("recovery", []):
                    out.append(("graph", f"{where}: recovery_ref {n['recovery_ref']!r} is not one of {n['capability_id']}'s recovery strategies"))
                if n["escalation_ref"] is None:
                    out.append(("graph", f"{where}: a WRITE node needs an escalation_ref"))
            elif n["recovery_ref"] is not None or n["escalation_ref"] is not None:
                out.append(("graph", f"{where}: only a WRITE node carries recovery_ref and escalation_ref"))
        adj: dict[str, list[str]] = {i: [] for i in known}
        for e in g["edges"]:
            for end in (e["node_id"], e["depends_on"]):
                if end not in known:
                    out.append(("graph", f"{g['graph_id']}: edge names unknown node {end!r}"))
            if e["node_id"] in known and e["depends_on"] in known:
                adj[e["depends_on"]].append(e["node_id"])
        state: dict[str, int] = {}

        def cyclic(u: str) -> bool:
            state[u] = 1
            for v in adj[u]:
                if state.get(v) == 1 or (state.get(v) is None and cyclic(v)):
                    return True
            state[u] = 2
            return False

        if any(state.get(i) is None and cyclic(i) for i in sorted(known)):
            out.append(("graph", f"{g['graph_id']}: the graph has a cycle"))
        out += check_graph_shape(g, known)
    return out


def check_graph_permits(pack: dict, graphs: dict[str, dict]) -> list[Problem]:
    """Every capability a graph node names has a PERMIT rule in the policy (REQ-TRU-005; PERD 23.3 T11). Trust asks the policy for each capability of a plan, and a
    capability with no PERMIT ends NO_PERMITTING_RULE, so such a node could never be planned. Whether a rule's condition holds is decided at run time, not here."""
    permitted = {c for r in pack["policy"]["rules"] if r["effect"] == "PERMIT" for c in r["applies_to"]}
    return [("graph", f"{g['graph_id']}.{n['node_id']}: capability {n['capability_id']} has no PERMIT rule in the policy")
            for g in graphs.values() for n in g["nodes"] if n["capability_id"] not in permitted]


def check_graph_shape(g: dict, known: set[str]) -> list[Problem]:
    """A graph, never a list of endpoints (PERD v1.19 REQ-AG-001, DEC-2026-10-31 D9; roots and connectedness committed in
    DEC-2026-11-03-action-graph-shape D1 to D4). Edges naming unknown nodes are reported by check_graphs and ignored here."""
    out: list[Problem] = []
    gid = g["graph_id"]
    roots = set(g["roots"])
    for r in sorted(roots - known):
        out.append(("graph", f"{gid}: root {r!r} is not a node"))
    edges = [e for e in g["edges"] if e["node_id"] in known and e["depends_on"] in known]
    has_incoming = {e["node_id"] for e in edges}
    for n in g["nodes"]:
        where = f"{gid}.{n['node_id']}"
        if n["node_id"] not in roots and n["node_id"] not in has_incoming:
            out.append(("graph", f"{where}: not a declared root and has no incoming edge (depends_on)"))
        if n["node_id"] in roots and n["node_id"] in has_incoming:
            out.append(("graph", f"{where}: is a root and has an incoming edge; a root has none (DEC-2026-11-03-action-graph-shape D3)"))
        if not n["postconditions"]:
            out.append(("graph", f"{where}: has no postcondition"))
        if n["kind"] == "WRITE" and not n["preconditions"]:
            out.append(("graph", f"{where}: a WRITE node needs a precondition"))
    if len(known) > 1:
        component = {i: i for i in known}

        def find(x: str) -> str:
            while component[x] != x:
                component[x] = component[component[x]]
                x = component[x]
            return x

        for e in edges:
            component[find(e["node_id"])] = find(e["depends_on"])
        if len({find(i) for i in known}) > 1:
            out.append(("graph", f"{gid}: the graph is not connected by its edges (a list of endpoints is not a graph)"))
    return out


A1_ROLES = frozenset({"customer", "ops", "approver", "audit"})


def check_approver_roles(pack: dict) -> list[Problem]:
    """A377 (interim, relayed): ROLE:<role> names one of the four A1 roles. Read from a policy rule's approver_requirement and a trust profile's approvals."""
    out: list[Problem] = []
    found = [(f"{r['rule_id']}.approver_requirement", (r.get("params") or {}).get("approver_requirement")) for r in pack["policy"]["rules"]]
    found += [(f"{t['profile_id']}.approvals", a) for t in pack["trust_profiles"] for a in t.get("approvals", [])]
    for where, value in found:
        if isinstance(value, str) and value.startswith("ROLE:") and value[len("ROLE:"):] not in A1_ROLES:
            out.append(("roles", f"{where}: {value!r} names a role outside {sorted(A1_ROLES)}"))
    return out


# BEN-39 P8 (A1557; OD-P-232 open): a CONFIRM rule may require STEP_UP assurance for one actor kind (contracts/schemas/assurance-requirement.v1.json). ACTOR_KINDS is enums.v4's
# ActorKind; test_required_assurance.py compares both with the contracts.
ACTOR_KINDS = frozenset({"HUMAN", "SERVICE", "AGENT"})
STEP_UP = "STEP_UP"


def check_required_assurance(pack: dict) -> list[Problem]:
    """A1557: a rule whose params carry required_assurance has the effect CONFIRM, names STEP_UP and names one contract actor_kind; actor_kind is never set without it.
    No default is checked for here: whether a pack sets one is OD-P-232."""
    out: list[Problem] = []
    for r in pack["policy"]["rules"]:
        params = r.get("params") or {}
        has_req, has_kind = "required_assurance" in params, "actor_kind" in params
        if not has_req and not has_kind:
            continue
        rid = r["rule_id"]
        if not has_req:
            out.append(("assurance", f"{rid}: actor_kind without required_assurance"))
        elif r["effect"] != "CONFIRM":
            out.append(("assurance", f"{rid}: required_assurance on a {r['effect']} rule; only a CONFIRM rule may require it"))
        elif params["required_assurance"] != STEP_UP:
            out.append(("assurance", f"{rid}: required_assurance {params['required_assurance']!r} is not {STEP_UP!r}"))
        elif not has_kind:
            out.append(("assurance", f"{rid}: required_assurance names no actor_kind"))
        elif not isinstance(params["actor_kind"], str):  # SR condition 1 on #1583: a list or an object is a check failure, never a crash
            out.append(("assurance", f"{rid}: actor_kind is not a string"))
        elif params["actor_kind"] not in ACTOR_KINDS:
            out.append(("assurance", f"{rid}: actor_kind {params['actor_kind']!r} is not one of {sorted(ACTOR_KINDS)}"))
    return out


def check_routing(pack: dict) -> list[Problem]:
    """REQ-AG-002: routing targets come only from the pack's allowlist; free-form destinations are not representable."""
    out: list[Problem] = []
    allow = set(pack.get("routing_allowlist", []))
    routes = [c for c in pack["capabilities"] if c["capability_id"].endswith(".route_to_internal_owner") and not c["prohibited"]]
    if routes and not allow:
        out.append(("routing", "ROUTE_TO_INTERNAL_OWNER is registered but the pack declares no routing_allowlist"))
    for r in pack["policy"]["rules"]:
        for key, value in (r.get("params") or {}).items():
            if key == "queue" or key.endswith("_queue"):
                if not isinstance(value, str) or FREE_FORM.search(value):
                    out.append(("routing", f"{r['rule_id']}: {key} is a free-form destination"))
                elif value not in allow:
                    out.append(("routing", f"{r['rule_id']}: {key}={value!r} is not in the routing allowlist"))
    out += check_handoff_routes(pack, allow)
    return out


def check_handoff_routes(pack: dict, allow: set[str]) -> list[Problem]:
    """A531 (interim, relayed, not yet committed): a handoff route names a queue of the pack's own allowlist, a reason code at most once, and only intent nodes the pack declares.
    That the reason code is a core code is the schema's (the CoreReasonCode enum, check `schema`), so it is not checked twice."""
    out: list[Problem] = []
    nodes = {n["node_id"] for n in pack["intent_nodes"]}
    seen: set[str] = set()
    for route in pack.get("handoff_routes", []):
        code, queue = route["reason_code"], route["owner_queue"]
        if code in seen:
            out.append(("routing", f"handoff route {code!r} is declared twice"))
        seen.add(code)
        if queue not in allow:
            out.append(("routing", f"handoff route {code!r}: queue {queue!r} is not in the routing allowlist"))
        out += [("routing", f"handoff route {code!r}: intent node {n!r} is not declared by the pack") for n in route.get("intent_nodes", []) if n not in nodes]
    return out


def _label_template_problems(where: str, text: str, allowed: frozenset[str]) -> list[str]:
    """One label template: literal text and `{attr:<field>}` placeholders. Every placeholder names an allowed candidate field, there is at least one, no two touch (two numbers side by
    side could make a longer digit run than the masking rule allows) and the literal text holds no digit at all, in any script (so nothing in a label can be a number of the pack's own)."""
    out: list[str] = []
    names = PLACEHOLDER.findall(text)
    literal = PLACEHOLDER.sub("", text)
    if not names:
        out.append(f"{where}: the template names no {{attr:<field>}} placeholder")
    out += [f"{where}: {{attr:{n}}} is not a field this template may show" for n in names if n not in allowed]
    if "{" in literal or "}" in literal:
        out.append(f"{where}: a brace that is not a whole {{attr:<field>}} placeholder")
    if any(unicodedata.category(ch) in ("Nd", "Nl", "No") for ch in literal):  # a number of any kind: digits of any script, superscripts, circled digits, fractions, numerals
        out.append(f"{where}: the literal text holds a digit")
    if any(unicodedata.category(ch) in ("Cc", "Cf") for ch in text):  # a control, zero-width or bidi character could keep two placeholders apart for a program and together for a customer
        out.append(f"{where}: the template holds a control or invisible character")
    if re.search(r"\}\{", text):
        out.append(f"{where}: two placeholders side by side")
    return out


def _may_be_absent(pack: dict) -> frozenset[str]:
    """AMB-03: the pack's fields a label may show and a source may leave out. They are found by their role, so no field's name is listed here (INV-14)."""
    return frozenset(r["key"] for r in pack.get("candidate_features") or [] if r.get("source_role") == "PARTY_CONTAINER_SUFFIX")


def _fallback_problems(d: dict, absent: frozenset[str]) -> list[str]:
    """AMB-03: a display that shows a value a source may leave out goes with the wording for a set without it, and that wording needs no such value. No other display has one."""
    needs, text = sorted(absent & set(PLACEHOLDER.findall(d["display_template"]))), d.get("display_template_fallback")
    if text is None:
        return [f"display_template: it shows {needs}, which a source may leave out, so display_template_fallback is needed"] if needs else []
    if not needs:
        return ["display_template_fallback: display_template shows no value a source may leave out, so it is never used"]
    return [f"display_template_fallback: {m}" for m in _label_template_problems("template", text, LABEL_ATTRIBUTES - absent)]


def answer_words_denied(member: dict) -> frozenset[str] | None:
    """AMB-03: the words the contract says a filler word is never, read from the description of `answer_words` so that no list of them is kept here (INV-14). None: the description names none."""
    named = re.search(r"denies or doubts \(([^)]*)\)", member.get("description", ""))
    return frozenset(re.findall(r"`([^`]+)`", named.group(1))) or None if named else None


def _answer_word_problems(words: list) -> list[str]:
    """AMB-03 (REQ-AMB-005): a filler word is ignored in a person's answer, so one that denies or doubts would turn "not that one" into a choice of it. It is refused with or without a mark beside it."""
    denied = answer_words_denied(validate.load_strict(validate.SCHEMAS / "intent-node.v2.json")["properties"]["disambiguation"]["properties"]["answer_words"])
    if denied is None:
        return ["answer_words: the schema no longer names the words that deny or doubt, so none can be checked"]
    return [f"answer_words: {w!r} denies or doubts, and a filler word is ignored" for w in words if denied & set(re.findall(r"\w+", str(w).lower()))]


def check_disambiguation(pack: dict) -> list[Problem]:
    """A555 (REQ-AMB-004): a node that searches candidates declares the three label members together or none: the question key for OPTIONS mode, the OPTIONS label template and the fixed
    order of askable attributes, each with its own question key and label template. Names are the candidates contract's labelable fields, listed once; question keys are listed once and the
    OPTIONS key is none of them; an attribute's label shows only that attribute (the amount also shows its currency); the display shows any labelable field."""
    out: list[Problem] = []
    absent = _may_be_absent(pack)
    for node in pack["intent_nodes"]:
        d = node.get("disambiguation") or {}
        present = [m for m in LABEL_MEMBERS if m in d]
        where = f"{node['node_id']}: disambiguation"
        if "answer_words" in d:
            out += [("disambiguation", f"{where}.{m}") for m in _answer_word_problems(d["answer_words"])]
        if not present:
            continue
        if len(present) != len(LABEL_MEMBERS):
            out.append(("disambiguation", f"{where}: declares {present} without {[m for m in LABEL_MEMBERS if m not in d]}; the three go together"))
            continue
        if not any(s.get("resolution") == "candidate_search" for s in node["slots"]):
            out.append(("disambiguation", f"{where}: the node has no candidate_search slot, so it has no candidate labels"))
        problems = [f"{where}.display_template: {m}" for m in _label_template_problems("template", d["display_template"], LABEL_ATTRIBUTES | absent)]
        problems += [f"{where}.{m}" for m in _fallback_problems(d, absent)]
        keys = [d["options_key"]]
        names: list[str] = []
        for i, a in enumerate(d["attribute_order"]):
            at = f"{where}.attribute_order[{i}]"
            if a["name"] not in ASKABLE_ATTRIBUTES | absent:
                problems.append(f"{at}: {a['name']!r} is not an attribute a question may ask by")
            names.append(a["name"])
            keys.append(a["question_key"])
            problems += [f"{at}: {m}" for m in _label_template_problems("label_template", a["label_template"], frozenset({a["name"]} | ({"currency"} if a["name"] == "amount_minor" else set())))]
        problems += [f"{where}.attribute_order: {n!r} is listed twice" for n in sorted({n for n in names if names.count(n) > 1})]
        problems += [f"{where}: the question key {k!r} is used twice (options_key and attribute_order share one set)" for k in sorted({k for k in keys if keys.count(k) > 1})]
        out += [("disambiguation", m) for m in problems]
    return out


def check_principal_held(pack: dict) -> list[Problem]:
    """A1396 (GW1; AGENT-15): a slot with `resolution: principal_held` is resolved by Trust from the subjects of its kind the session's principal holds. It is a Resource slot of a kind
    the pack declares, it is never asked for (no `question_key`), and a node has one such slot at most. The word `principal_held` is the contract's; no kind is named here (INV-14)."""
    out: list[Problem] = []
    kinds = set(pack.get("resource_kinds", []))
    for node in pack["intent_nodes"]:
        held = [s for s in node.get("slots", []) if s.get("resolution") == "principal_held"]
        if len(held) > 1:
            out.append(("principal_held", f"{node['node_id']}: a node has one principal_held slot at most, found {[s['name'] for s in held]}"))
        for s in held:
            at = f"{node['node_id']}: slot {s['name']}"
            if s.get("type") != "Resource":
                out.append(("principal_held", f"{at}: a principal_held slot is a Resource slot"))
            if "resource_kind" not in s:
                out.append(("principal_held", f"{at}: a principal_held slot names its resource_kind"))
            elif s["resource_kind"] not in kinds:
                out.append(("principal_held", f"{at}: its resource_kind is not in the pack's resource_kinds"))
            if "question_key" in s:
                out.append(("principal_held", f"{at}: a principal_held slot is never asked for, so it carries no question_key"))
    return out


def slot_question_keys(pack: dict) -> list[tuple[str, str, str]]:
    """A757 (AMB-04): every (node_id, slot name, question_key) the pack's slots declare, in the pack's order. The keys are pack data, never listed in code (INV-14)."""
    return [(n["node_id"], s["name"], s["question_key"]) for n in pack["intent_nodes"] for s in n.get("slots", []) if "question_key" in s]


def choice_question_keys(pack: dict) -> set[str]:
    """AMB-02, AMB-03: the keys of the texts that ask a person to choose: each `disambiguation.options_key` and each `attribute_order[].question_key` of the pack. Pack data, never listed in code (INV-14)."""
    asked = [n.get("disambiguation") or {} for n in pack["intent_nodes"]]
    return {d["options_key"] for d in asked if "options_key" in d} | {a["question_key"] for d in asked for a in d.get("attribute_order", [])}


def check_slot_questions(pack: dict) -> list[Problem]:
    """A757 (interim; AMB-04; A563, A582): a slot's `question_key` names the template of the SLOT-mode question that asks the customer for its value. The key's shape is the schema's.
    Here: a slot resolved by a candidate search is never asked (its value is chosen among candidates, in OPTIONS or ATTRIBUTE mode), and a key is used once across the slots, the OPTIONS
    key and the attribute questions, so one template never means two questions. Whether every locale has a text for it is checked with the templates."""
    out: list[Problem] = []
    # A key is used by a question, and a question is identified by what it is: the options question of one disambiguation object, one attribute of it, or one slot as declared. Nodes that carry an
    # identical disambiguation object (A1393: the fin write nodes share the investigate node's) ask the same questions, so their shared key means one question and is counted once; a key shared
    # by two different questions, or by a diverging copy of the object, is still refused.
    taken: dict[str, dict[str, str]] = {}  # key -> {identity of the question: where it is used}

    def use(key: str, identity: str, at: str) -> None:
        taken.setdefault(key, {}).setdefault(identity, at)

    for node in pack["intent_nodes"]:
        d = node.get("disambiguation") or {}
        whole = json.dumps(d, sort_keys=True)
        if "options_key" in d:
            use(d["options_key"], f"options|{whole}", f"{node['node_id']}: options_key")
        for a in d.get("attribute_order", []):
            use(a["question_key"], f"attribute|{a['name']}|{whole}", f"{node['node_id']}: attribute {a['name']}")
        for s in node.get("slots", []):
            if "question_key" not in s:
                continue
            at = f"{node['node_id']}: slot {s['name']}"
            if s.get("resolution") == "candidate_search":
                out.append(("slot_questions", f"{at}: a candidate_search slot is never asked for by a SLOT question, so it carries no question_key"))
            use(s["question_key"], f"slot|{json.dumps(s, sort_keys=True)}|{whole}", at)
    for key in sorted(k for k, users in taken.items() if len(users) > 1):
        out.append(("slot_questions", f"the question key {key!r} is used twice ({'; '.join(taken[key].values())})"))
    return out


def check_read_capabilities(pack: dict) -> list[Problem]:
    """CAP-01 (A1949; REQ-CAP-003; INV-14): an evidence source may name the read capability whose circuit guards its reads. The pack declares it, it is not prohibited, it has no side effect and it carries a
    circuit breaker, or the core would have no circuit to ask. One problem for each bad source, which it names. A source that names none is allowed, and two sources may share one capability."""
    out: list[Problem] = []
    capabilities = {c["capability_id"]: c for c in pack["capabilities"]}
    for source in pack["evidence_sources"]:
        if "read_capability" not in source:
            continue
        name = source["read_capability"]
        cap = capabilities.get(name)
        if cap is None:
            fault = "which the pack does not declare"
        elif cap["prohibited"]:
            fault = "which is prohibited"
        elif cap["side_effect_class"] != "NONE":
            fault = "which has a side effect"
        elif "circuit_breaker" not in cap["limits"]:
            fault = "which has no limits.circuit_breaker"
        else:
            continue
        out.append(("read_capability", f"{source['source_id']}: read_capability names {name}, {fault}"))
    return out


def check_archetype_bindings(pack: dict) -> list[Problem]:
    """A1087 (A1071): the pack's optional `archetype_bindings`. Each is of a declared, non-prohibited write capability (a risk class above R0); a capability is bound once and an archetype has
    one capability, or the core would not know which to run."""
    out: list[Problem] = []
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    seen_caps: set[str] = set()
    seen_kinds: set[str] = set()
    for b in pack.get("archetype_bindings", []):
        cap_id, kind = b["capability_id"], b["archetype"]
        where = f"archetype_bindings[{cap_id}]"
        if cap_id in seen_caps:
            out.append(("archetype_bindings", f"{where}: bound twice"))
        if kind in seen_kinds:
            out.append(("archetype_bindings", f"{where}: {kind} has two capabilities"))
        seen_caps.add(cap_id)
        seen_kinds.add(kind)
        cap = caps.get(cap_id)
        if cap is None:
            out.append(("archetype_bindings", f"{where}: the capability is not declared"))
        elif cap["prohibited"] or RANK.get(cap["risk_class"], 0) < 1:
            out.append(("archetype_bindings", f"{where}: only a declared, non-prohibited write capability has an archetype"))
    return out


HANDOFF_ARCHETYPES = ("DELIVER_HANDOFF", "APPEND_EVIDENCE", "LOG_REFERENCE")


def _handoff_capability_problems(cap_id: str, kind: str, cap: dict | None) -> list[str]:
    """A1884, A1890: a handoff capability is not prohibited, is no governed write and has no financial or access consequence; the delivery itself creates a record. A member left out is a problem."""
    if cap is None:
        return [f"{cap_id} is not declared"]
    out = [f"{cap_id} is prohibited"] if cap["prohibited"] else []
    if "governed_write" in cap:
        out.append(f"{cap_id} is a governed write")
    out += [f"{cap_id} has a {k} consequence other than NONE" for k in ("financial", "access") if cap.get("consequence_profile", {}).get(k) != "NONE"]
    if kind == "DELIVER_HANDOFF" and cap.get("side_effect_class") != "CREATES_RECORD":
        out.append(f"{cap_id} delivers and its side_effect_class is not CREATES_RECORD")
    return out


def check_handoff(pack: dict) -> list[Problem]:
    """EXE-18 (A1857, A1868, A1884, A1890): a DELIVER_HANDOFF capability and every step of the pack's `handoff` are what a handoff is, so a pack cannot label a refund, a hold or any other write
    one. The core refuses the same packs at load (platform/packdoc, handoff.go). The tier exemption is never read from here: Execution reads it from the signed qualification record."""
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    kinds = {b["capability_id"]: b["archetype"] for b in pack.get("archetype_bindings", [])}
    steps = [s["capability_id"] for s in pack.get("handoff", {}).get("steps", [])]
    out: list[str] = []
    for cap_id in sorted({c for c, k in kinds.items() if k == "DELIVER_HANDOFF"} | set(steps)):
        if cap_id in caps and kinds.get(cap_id) not in HANDOFF_ARCHETYPES:
            out.append(f"the step {cap_id} is not bound to DELIVER_HANDOFF, APPEND_EVIDENCE or LOG_REFERENCE")
        out += _handoff_capability_problems(cap_id, kinds.get(cap_id, ""), caps.get(cap_id))
    if "handoff" in pack:
        deliveries = sum(kinds.get(c) == "DELIVER_HANDOFF" for c in steps)
        if "CONNECTOR" in pack["handoff"]["destinations"]:
            if deliveries != 1:
                out.append("a CONNECTOR destination needs exactly one DELIVER_HANDOFF step")
        elif deliveries:
            out.append("a DELIVER_HANDOFF step sends and CONNECTOR is not a destination")
    return [("handoff", m) for m in out]


def check_units(pack: dict) -> list[Problem]:
    """A1088: a currency unit is allowed only if the pack's `units[]` declares it AND the one exponent table (`contracts/currencies.json`) lists it; the exponent is the table's, and a pack that
    declares another is refused. The same holds for every value a candidate field offers as the unit of an amount. A pack unit ID (`<ns>.unit.<name>`) is not a currency and is not in the table."""
    out: list[Problem] = []
    table = validate.load_strict(validate.SCHEMAS.parent / "currencies.json")["currencies"]
    declared: set[str] = set()
    for u in pack.get("units", []):
        code = u["code"]
        declared.add(code)
        if not CURRENCY_CODE.fullmatch(code):
            continue
        if code not in table:
            out.append(("units", f"units[{code}]: the currency is not in currencies.json"))
        elif u["minor_exponent"] != table[code]["exponent"]:
            out.append(("units", f"units[{code}]: minor_exponent conflicts with the exponent in currencies.json"))
    ranking = (pack.get("understanding") or {}).get("ranking") or {}
    unit_fields = {f["unit_field"] for f in ranking.get("features", []) if f.get("unit_field")}
    for row in pack.get("candidate_features") or []:
        if row["key"] not in unit_fields:
            continue
        for value in row.get("values") or []:
            if value not in declared:
                out.append(("units", f"candidate field {row['key']}: {value} is not a unit the pack's units[] declares"))
    return out


def check_candidate_fields(pack: dict) -> list[Problem]:
    """A1097: each candidate field is declared once, and no declared value has a run of five digits, which the masked string of candidates-response.v3 refuses in every row (REQ-CTX-007).
    The schema holds the rest of a row's shape."""
    rows = pack.get("candidate_features") or []
    keys = [r["key"] for r in rows]
    out = [("candidate_features", f"{key}: the field is declared twice") for key in sorted({k for k in keys if keys.count(k) > 1})]
    roles = [r["source_role"] for r in rows if "source_role" in r]  # A1108: a source value goes to one field
    out += [("candidate_features", f"source_role {role}: two fields take the same role") for role in sorted({x for x in roles if roles.count(x) > 1})]
    out += [("candidate_features", f"{r['key']}: a declared value has a run of five digits, which a masked row cannot carry") for r in rows if any(FIVE_DIGITS.search(v) for v in r.get("values") or [])]
    return out


def check_understanding(pack: dict, pack_dir: Path, conformance: bool = False) -> list[Problem]:
    """REQ-AMB-003: a pack that ranks candidates carries its ranking data (missing weights fail pack validation at load), the weights sum to
    exactly 1, the floor and the tolerance lie in [0, 1], each ranking node names a matcher file that exists inside the pack's folder, and no
    locale is listed twice. Numbers are exact: they are strings, compared as fractions, never floats (INV-21).

    A conformance pack (SoT 15.4) exists to show the engine loads a pack of another industry with no code change. It carries no ranking data and
    no matcher yet, so the presence rules are skipped for it; whatever it does carry is still checked. That is a gap, raised in the pull request."""
    out: list[Problem] = []
    ranking_nodes = [n for n in pack["intent_nodes"] if (n.get("disambiguation") or {}).get("strategy") == "ranked_candidates"]
    und = pack.get("understanding")
    if ranking_nodes and not und and not conformance:
        out.append(("understanding", "a node ranks candidates but the pack has no understanding.ranking data"))
    for n in ([] if conformance else ranking_nodes):
        ref = n["disambiguation"].get("matcher_ref") or (n["disambiguation"].get("party_matcher") or {}).get("matcher_ref")  # PCK-07: intent-node.v2 names it under party_matcher
        if not ref:
            out.append(("understanding", f"{n['node_id']}: a node that ranks candidates needs a matcher_ref"))
        elif not (pack_dir / ref).is_file():
            out.append(("understanding", f"{n['node_id']}: matcher_ref {ref!r} is not a file in the pack folder"))
    if not und:
        return out
    ranking = und["ranking"]
    if "features" in ranking:
        out += check_ranking_features(pack, ranking)
    else:
        total = sum(Fraction(v) for v in ranking["weights"].values())
        if total != 1:
            out.append(("understanding", f"ranking weights sum to {total}, they must sum to exactly 1"))
        for key in ("absolute_floor", "amount_tolerance_ratio"):
            if not 0 <= Fraction(ranking[key]) <= 1:
                out.append(("understanding", f"{key} lies outside [0, 1]"))
    codes = [loc["code"] for loc in und["locales"]]
    for code in sorted({c for c in codes if codes.count(c) > 1}):
        out.append(("understanding", f"duplicate locale {code}"))
    return out + check_slot_gates(pack, und)


# PCK-07 (A1049, A1051): what each kind of ranking feature reads. A kind is a universal concept; the field it reads is the pack's, and must be a `candidate_features` row of this value type and filter.
FEATURE_FIELD = {
    "tolerance": ("INTEGER", "RANGE"),
    "temporal": (None, "WINDOW"),
    "alias": (None, "TEXT"),
    "categorical": ("STRING", "EQUALS"),
    "exact": ("BOOLEAN", None),
}
SINGLE_FEATURE_KINDS = ("tolerance", "temporal", "alias", "categorical")


def check_ranking_features(pack: dict, ranking: dict) -> list[Problem]:
    """pack.v3 `understanding.ranking.features[]`: the weights total exactly 1 and the floor lies in [0, 1]; each feature id is used once; each of tolerance, temporal, alias and categorical is declared
    at most once (one target value each); each field is a `candidate_features` row whose value type and filter fit the kind; a unit field is a declared STRING row with a value set; and each node's
    expected values are rows of the table with a value of the row's set. Numbers are exact strings, compared as fractions (INV-21). The schema holds the shapes."""
    out: list[Problem] = []

    def bad(message: str) -> None:
        out.append(("understanding", message))

    table = {row["key"]: row for row in pack.get("candidate_features") or []}
    features = ranking["features"]
    if not table:
        bad("ranking features need the pack's candidate_features table, which the pack does not declare")
    total = sum(Fraction(f["weight"]) for f in features)
    if total != 1:
        bad(f"ranking weights sum to {total}, they must sum to exactly 1")
    if not 0 <= Fraction(ranking["absolute_floor"]) <= 1:
        bad("absolute_floor lies outside [0, 1]")
    ids = [f["id"] for f in features]
    for fid in sorted({i for i in ids if ids.count(i) > 1}):
        bad(f"feature id {fid!r} is used twice")
    for kind in SINGLE_FEATURE_KINDS:
        n = sum(1 for f in features if f["kind"] == kind)
        if n > 1:
            bad(f"the pack declares {n} {kind} features; at most one (a {kind} feature has one target value)")
    for f in features:
        where = f"feature {f['id']}"
        row = table.get(f["field"])
        if table and row is None:
            bad(f"{where}: field {f['field']!r} is not a candidate_features key")
        elif row is not None:
            want_type, want_filter = FEATURE_FIELD[f["kind"]]
            if (want_type and row["value_type"] != want_type) or (want_filter and row.get("filter") != want_filter):
                bad(f"{where}: a {f['kind']} feature reads a {want_type or 'any'} field with filter {want_filter or 'none'}; {f['field']!r} is {row['value_type']} with filter {row.get('filter', 'none')}")
        unit = f.get("unit_field")
        if unit is not None and table:
            urow = table.get(unit)
            if urow is None or urow["value_type"] != "STRING" or urow.get("filter") != "EQUALS":
                bad(f"{where}: unit_field {unit!r} must be a declared STRING field with filter EQUALS")
    for node in pack["intent_nodes"]:
        for key, value in ((node.get("disambiguation") or {}).get("party_matcher") or {}).get("expected_values", {}).items():
            row = table.get(key)
            if row is None:
                bad(f"{node['node_id']}: party_matcher.expected_values key {key!r} is not a candidate_features key")
            elif value not in (row.get("values") or []):
                bad(f"{node['node_id']}: party_matcher.expected_values {key}: {value!r} is not in the field's value set")
    return out


def check_slot_gates(pack: dict, und: dict) -> list[Problem]:
    """UND-18 (A603, interim; AGENT-16): `understanding.slot_gates` gates OPTIONAL slots that have a closed list of values (a `vocabulary`, or `references`). The threshold range is the
    schema's (integer basis points, 1 to 10000). Here: the slot exists in some node, no declaration of it is required, every declaration has a closed list, and a slot is gated once.
    A gate on a required slot would let doubt drop a value the node cannot do without; one without a closed list has nothing to pick from."""
    out: list[Problem] = []
    gates = und.get("slot_gates") or []
    declared: dict[str, list[dict]] = {}
    for node in pack["intent_nodes"]:
        for slot in node.get("slots", []):
            declared.setdefault(slot["name"], []).append(slot)
    names = [g["slot"] for g in gates]
    for name in sorted({n for n in names if names.count(n) > 1}):
        out.append(("understanding", f"slot gate on {name} is declared twice"))
    for name in dict.fromkeys(names):
        slots = declared.get(name)
        if not slots:
            out.append(("understanding", f"slot gate on {name}: no node declares such a slot"))
            continue
        if sum(1 for node in pack["intent_nodes"] if any(s["name"] == name for s in node.get("slots", []))) > 1:
            out.append(("understanding", f"slot gate on {name}: the slot is declared by more than one node; a gate belongs to one node"))
        if any(s.get("required") is True for s in slots):
            out.append(("understanding", f"slot gate on {name}: the slot is required in a node; only an optional slot may be gated"))
        if any(s.get("vocabulary") is None and s.get("references") is None for s in slots):
            out.append(("understanding", f"slot gate on {name}: the slot has no closed list of values to pick from"))
    return out


def pack_slug(pack: dict) -> str:
    """The pack's own folder under packs/: the first path component of its action graph files (fintech/graph/...)."""
    return Path(pack["action_graph_files"][0]).parts[0]


def template_locales(pack: dict) -> list[str]:
    """The locales the pack declares (understanding.locales), in the order it lists them."""
    return [loc["code"] for loc in (pack.get("understanding") or {}).get("locales", [])]


def required_template_keys(pack: dict, pack_dir: Path) -> list[str]:
    """Every <outcome_id>/<classification> a fallback template must exist for (REQ-EXP-002, PERD 22.3). The classifications are the ones the
    pack's reconciliation rules can produce: each rule's classification plus the fallback's. They are pack data, never listed in code."""
    rules = json.loads((pack_dir / pack_slug(pack) / "recon_rules" / "rules.v1.json").read_text())
    classes = sorted({r["classification"] for r in rules["rules"]} | {rules["fallback"]["classification"]})
    return [f"{o['outcome_id']}/{c}" for o in pack["outcome_definitions"] for c in classes]


# The parts of the customer's answer besides its summary (A271): a template for a part is keyed <outcome_id>/<classification>/<part>. The closed list is the Go loader's
# (services/core/explanation Parts); a test in that package compares the two. A part is optional for now: coverage of every part is required when the Founder-approved wording lands.
TEMPLATE_PARTS = ("found", "not_known_what", "not_known_why", "advice_do", "advice_do_not", "next_what", "next_when")


def check_templates(pack: dict, pack_dir: Path) -> list[Problem]:
    """REQ-EXP-002: one JSON file per locale, <pack>/templates/<locale>.json, an object keyed <outcome_id>/<classification> whose values are
    non-empty text. A missing file, a missing key, an empty text, a key that is not required and a file that is not JSON each fail, and each
    names the locale and the key. Coverage is exact: 100% of the required keys in every locale."""
    out: list[Problem] = []
    folder = pack_dir / pack_slug(pack) / "templates"
    required = set(required_template_keys(pack, pack_dir))
    asked = {k for _, _, k in slot_question_keys(pack)}  # A757: the text of a SLOT question, in every locale, beside the fallback summaries; a key with no slash is a question, not a summary
    choices = choice_question_keys(pack)  # A1971: allowed, not required; the core hands off a question that has no text
    for loc in template_locales(pack):
        path = folder / f"{loc}.json"
        if not path.is_file():
            out.append(("templates", f"{loc}: template file {path.name} is missing"))
            continue
        try:
            doc = json.loads(path.read_text())
        except ValueError:
            out.append(("templates", f"{loc}: {path.name} is not valid JSON"))
            continue
        if not isinstance(doc, dict):
            out.append(("templates", f"{loc}: {path.name} must be an object keyed <outcome_id>/<classification>"))
            continue
        for key in sorted((required | asked) - doc.keys()):
            out.append(("templates", f"{loc}: no template for {key}"))
        advised = {f"{o['outcome_id']}/{state}" for o in pack["outcome_definitions"] for state in pack.get("explanation_advice", {})}  # A1974: an unclear state the pack advises on, produced by a rule or not yet
        declines = {k for k in doc if re.fullmatch(r"[^/]+/REJECT_[A-Z][A-Z0-9_]*", k) and k.split("/")[0] in {n["node_id"] for n in pack["intent_nodes"] if not n.get("outcome_definitions")}}  # UND-07: a refusal at a node with no outcome
        verdicts = {f"{o['outcome_id']}/{v}" for o in pack["outcome_definitions"] for v in o["terminal_states"]}  # A1649: an outcome the pack explains by verdict keys a template by a verdict of its own
        rejects = {k for k in doc if re.fullmatch(r"[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+/REJECT_[A-Z][A-Z0-9_]*", k) and k.split("/")[0] in {o["outcome_id"] for o in pack["outcome_definitions"]}}  # A1650: an explainable REJECT reason of an outcome of this pack
        named = required | verdicts | rejects | advised | declines
        allowed = named | asked | choices | {f"{k}/{p}" for k in named for p in TEMPLATE_PARTS}
        for key in sorted(doc.keys() - allowed):
            out.append(("templates", f"{loc}: template key {key} is not an outcome/classification (or one of its parts) of this pack"))
        for key in sorted(k for k in doc.keys() & allowed if not isinstance(doc[k], str) or not doc[k].strip()):
            out.append(("templates", f"{loc}: the template for {key} is empty"))
    return out


TEL_EXECUTABLE = ("tel", "tel.cap.recredit_bundle")


def check_conformance(pack: dict) -> list[Problem]:
    """SoT 15.4 cap: at most 3 intent nodes, 1 trust profile, 1 outcome definition, no adapters, no executed capabilities.
    The one narrow exception (SoT v1.13): the `tel` pack declares TEL_EXECUTABLE once, a non-monetary write, run in the CI conformance profile only."""
    out: list[Problem] = []
    if len(pack["intent_nodes"]) > 3:
        out.append(("conformance", "more than 3 intent nodes"))
    if len(pack["trust_profiles"]) != 1:
        out.append(("conformance", "a conformance pack has exactly 1 trust profile"))
    if len(pack["outcome_definitions"]) != 1:
        out.append(("conformance", "a conformance pack has exactly 1 outcome definition"))
    seen_exception = False
    for c in pack["capabilities"]:
        if not c["prohibited"] and c["risk_class"] != "R0_read":
            excepted = (pack.get("pack_id"), c["capability_id"]) == TEL_EXECUTABLE and not seen_exception
            if excepted and c["risk_class"] in KIND_RANKS["WRITE"] and c.get("consequence_profile", {}).get("financial") == "NONE":
                seen_exception = True
                continue
            out.append(("conformance", f"{c['capability_id']}: a conformance pack executes no write capability"))
    return out


MANIFEST_SCHEMA_V3 = ROOT / "packs/schemas/manifest.v3.json"  # PCK-07 (A1051, A1210): v2 plus the matcher kind's neutral name `party_matcher`; a manifest file named manifest.v3.json is read at it
MANIFEST_SCHEMA = ROOT / "packs/schemas/manifest.v2.json"  # A1190, A1201: the manifest's id is any `<name>.manifest`; which one is checked against the pinned pack file (below)
# Where each kind of file the manifest lists lives, relative to the pack directory: (folder, glob), for the pack whose own folder is `{folder}` (the folder the manifest sits in, for
# example `fintech` or `acct`; A1201, so the same check covers every pack and names none). A kind is every file the glob finds under the folder (recursively), so a second mapping or rule set cannot sit
# beside the pinned one unlisted. Only a kind with an entry in the manifest is checked for unlisted files; the manifest must list exactly one file of each of these.
MANIFEST_KIND_LAYOUT = {
    "pack": ("", "{folder}_v*.json"),
    "evidence_mapping": ("{folder}/evidence_mapping", "*.json"),
    "recon_rules": ("{folder}/recon_rules", "*.json"),
    "action_graph": ("{folder}/graph", "*.json"),  # A510
    "limits": ("{folder}/limits", "*.json"),  # A544: every limits file of the folder is pinned
    "recipient_matcher": ("{folder}/lexicons", "recipient_matcher*.json"),  # A710: exactly one from manifest version 5, none or one below it; the folder also holds the pack's other lexicons, so only a file of the matcher's own name stem is of this kind
    "party_matcher": ("{folder}/lexicons", "party_matcher*.json"),  # PCK-07 (A1051): the neutral name of the matcher kind, read in a manifest file named manifest.v3.json; the rules are the same as `recipient_matcher`'s
    "injection_patterns": ("{folder}/context", "*.json"),  # A645, A664: exactly one from manifest version 4, none or one below it, always with its expected id
    "priority_routing": ("{folder}/routing", "*.json"),  # PCK-09, A644: at most one
    "explanation_vocabulary": ("{folder}/explanation", "*.json"),  # A1151: at most one
    "packet_labels": ("{folder}/labels", "packet_labels*.json"),  # A1336: at most one
    "explanation_templates": ("{folder}/templates", "*.json"),  # A1046: every template file and forbidden-claim file of the folder is pinned; additive, no version gate
}
PACK_FOLDER = re.compile(r"^[a-z][a-z0-9_]*$")  # a pack's own folder: a plain name, so it is safe in a path and in a glob
MANIFEST_ID_SUFFIX = ".manifest"  # A1190: a manifest's id is its pack's id and this


def manifest_kinds(folder: str) -> dict[str, tuple[str, str]]:
    """The (folder, glob) of each kind for the pack whose own folder is `folder` (A1201)."""
    return {kind: (where.format(folder=folder), glob.format(folder=folder)) for kind, (where, glob) in MANIFEST_KIND_LAYOUT.items()}


# The kinds the manifest lists exactly once. `action_graph` is listed once for each path the pack file names in `action_graph_files` (A510), and for no other.
# `injection_patterns` is not here: A645 pins the injection-screen patterns too, with `expected.injection_patterns_id`, and A664 (interim, the A579 pattern) makes it required only from manifest
# version MANIFEST_INJECTION_FROM_VERSION: exactly one file from that version, none or one below it (see `_injection_problems`).
SINGLE_KINDS = ("pack", "evidence_mapping", "recon_rules")
# `limits` is listed once for each file of the pack's limits folder (A544) and may be listed for none: the kind is additive.
MANIFEST_INJECTION_FROM_VERSION = 4  # A664 (interim): the first manifest version that must list the injection patterns
MANIFEST_MATCHER_FROM_VERSION = 5  # A710 (A695, OD-P-117): the first manifest version that must list the recipient matcher's data
# `priority_routing` is listed at most once (PCK-09, A644); the pack that lists it is held to its schema and to the pack's own phases and queues.
OPTIONAL_KINDS = ("priority_routing", "explanation_vocabulary", "packet_labels")
PRIORITY_ROUTING_SCHEMA = ROOT / "packs/schemas/priority_routing.v1.json"
WINDOWS_DRIVE = re.compile(r"^[A-Za-z]:")


def _shown(rel: str) -> str:
    return rel if rel.isprintable() else repr(rel)


def _manifest_path_problem(rel: str) -> str | None:
    """Why a manifest path is unsafe, or None. Independent of the schema: this is the rule that keeps a read inside the pack directory."""
    if rel.startswith("/") or rel.startswith("\\") or WINDOWS_DRIVE.match(rel) or os.path.isabs(rel):
        return "escapes the pack directory (absolute path)"
    if ".." in rel.split("/") or ".." in rel.split("\\"):
        return "escapes the pack directory ('..' component)"
    parts = rel.split("/")
    if rel == "" or "\\" in rel or "\x00" in rel or "\n" in rel or "~" in rel[:1] or any(p in ("", ".") for p in parts):
        return "is not a plain relative path"
    return None


def _symlink_in(root: Path, rel: str) -> str | None:
    """The first component of root/rel that is a symlink (the root itself is the caller's mount and is not examined)."""
    cur = root
    for part in rel.split("/"):
        cur = cur / part
        if cur.is_symlink():
            return str(cur.relative_to(root))
    return None


def _manifest_id(doc: dict, id_key: str) -> str | None:
    value, version = doc.get(id_key), doc.get("version")
    if not isinstance(value, str) or isinstance(version, bool) or not isinstance(version, int):
        return None
    return f"{value}@{version}"


def _graph_set_problems(pinned: list[dict], pack_file: Path | None) -> list[Problem]:
    """A510: the action graphs the manifest pins are exactly the ones the verified pack file names in `action_graph_files`, so no graph is served unpinned and none is pinned for nothing."""
    if pack_file is None:
        return []
    try:
        body = json.loads(pack_file.read_text(encoding="utf-8"))
    except (ValueError, UnicodeDecodeError):
        return [("manifest", "the pack file is not valid JSON, so the graphs it names cannot be read")]
    named = body.get("action_graph_files") if isinstance(body, dict) else None
    if named is None:
        named = []
    if not isinstance(named, list) or not all(isinstance(n, str) for n in named):
        return [("manifest", "the pack file's action_graph_files is not a list of paths")]
    out: list[Problem] = []
    if len(set(named)) != len(named):
        out.append(("manifest", "the pack file names an action graph twice"))
    pinned_paths = {f["path"] for f in pinned}
    for rel in sorted(set(named) - pinned_paths):
        out.append(("manifest", f"{_shown(rel)} is an action graph the pack names and the manifest does not pin"))
    for rel in sorted(pinned_paths - set(named)):
        out.append(("manifest", f"{_shown(rel)} is pinned as an action graph and the pack does not name it"))
    return out


MANIFEST_LIMITS_FROM_VERSION = 3  # A579 (interim): the first manifest version that must list the limits files


def _matcher_problems(doc, kind: str = "recipient_matcher") -> list[Problem]:
    """A710 (the A579 and A664 pattern): from manifest version MANIFEST_MATCHER_FROM_VERSION the manifest lists exactly one `recipient_matcher` file; below it none or one; never two. A manifest below the gate
    that lists none carries no matcher data, and the core then builds no matcher from the pack. The schema says the same; this names the version and the rule."""
    if not isinstance(doc, dict):
        return []
    version, files = doc.get("version"), doc.get("files")
    if not isinstance(version, int) or isinstance(version, bool) or not isinstance(files, list):
        return []  # the schema names these
    listed = sum(1 for f in files if isinstance(f, dict) and f.get("kind") == kind)
    if version >= MANIFEST_MATCHER_FROM_VERSION and listed != 1:
        return [("manifest", f"a manifest of version {version} must list exactly one {kind} file (A710); it lists {listed}")]
    if version < MANIFEST_MATCHER_FROM_VERSION and listed > 1:
        return [("manifest", f"a manifest of version {version} lists none or one {kind} file (A710); it lists {listed}")]
    return []


def _injection_problems(doc) -> list[Problem]:
    """A664 (interim; the A579 pattern): from manifest version MANIFEST_INJECTION_FROM_VERSION the manifest lists exactly one `injection_patterns` file and names `expected.injection_patterns_id`; below it
    both may be absent. The file and its id go together at every version, and no manifest lists two files of the kind. A manifest below the gate that lists none carries no pattern data, and the core then
    builds no screen from the pack (there is no empty Detector). The schema says the same; this names the version and the rule."""
    if not isinstance(doc, dict):
        return []
    version, files, expected = doc.get("version"), doc.get("files"), doc.get("expected")
    if not isinstance(version, int) or isinstance(version, bool) or not isinstance(files, list):
        return []  # the schema names these
    listed = sum(1 for f in files if isinstance(f, dict) and f.get("kind") == "injection_patterns")
    named = isinstance(expected, dict) and "injection_patterns_id" in expected
    gated = version >= MANIFEST_INJECTION_FROM_VERSION
    out: list[Problem] = []
    if gated and listed != 1:
        out.append(("manifest", f"a manifest of version {version} must list exactly one injection_patterns file (A664); it lists {listed}"))
    elif not gated and listed > 1:
        out.append(("manifest", f"a manifest of version {version} lists none or one injection_patterns file (A664); it lists {listed}"))
    if listed and not named:
        out.append(("manifest", "the manifest lists an injection_patterns file but names no expected.injection_patterns_id"))
    elif named and not listed:
        out.append(("manifest", "the manifest names expected.injection_patterns_id but lists no injection_patterns file"))
    elif gated and not named:
        out.append(("manifest", f"a manifest of version {version} must name expected.injection_patterns_id (A664)"))
    return out


def _is_whole(value) -> bool:
    return isinstance(value, int) and not isinstance(value, bool) and value > 0


def _window_problems(rules: dict, mapping: dict, pack: dict) -> list[Problem]:
    """PCK-05 (A674, A691, A708): from rule set version 2 each compared pair and each single-valued field carries `convergence_window_seconds`. A window of 0 is no window (the safe value,
    A691) and is always allowed. A window above zero equals the smaller `freshness_sla_seconds` of the sources the evidence mapping links to the entity (A641); the link is read from the mapping,
    never from the rule file. It fails when such a window differs, when an entity of it has no mapped source or a source the pack does not declare with a freshness limit, or when the rule set is
    not labelled SYNTHETIC. Version 1 has no windows and is not asked for them. The message names the rule and the entity, never a document value beyond the two numbers compared."""
    version = rules.get("version")
    if not isinstance(version, int) or isinstance(version, bool) or version < 2:
        return []
    out: list[Problem] = []
    if rules.get("label") != "SYNTHETIC":
        out.append(("manifest", f"the rule set of version {version} is not labelled SYNTHETIC (A674: the windows are synthetic)"))
    sources: dict[str, set[str]] = {}
    for row in mapping.get("rows") if isinstance(mapping.get("rows"), list) else []:
        if isinstance(row, dict) and isinstance(row.get("entity"), str) and isinstance(row.get("source"), str):
            sources.setdefault(row["entity"], set()).add(row["source"])
    fresh = {s.get("source_id"): s.get("freshness_sla_seconds") for s in pack.get("evidence_sources", []) if isinstance(s, dict)} if isinstance(pack.get("evidence_sources"), list) else {}

    def limit_of(rule: str, entities: list) -> int | None:
        limits: list[int] = []
        for entity in entities:
            linked = sources.get(entity, set())
            if not linked:
                out.append(("manifest", f"{rule}: entity {entity!r} has no source in the evidence mapping, so its window can only be 0"))
                return None
            for src in sorted(linked):
                if not _is_whole(fresh.get(src)):
                    out.append(("manifest", f"{rule}: source {src!r} of entity {entity!r} has no freshness_sla_seconds in the pack"))
                    return None
                limits.append(fresh[src])
        return min(limits)

    def check(rule: str, window: object, entities: list) -> None:
        if not isinstance(window, int) or isinstance(window, bool) or window < 0:
            return  # the schema reports a missing or malformed window (check_recon_rules)
        if window == 0:
            return
        want = limit_of(rule, entities)
        if want is not None and window != want:
            out.append(("manifest", f"{rule}: convergence_window_seconds is {window}, the smaller freshness_sla_seconds of its sources is {want}"))

    for m in rules.get("incompatible") if isinstance(rules.get("incompatible"), list) else []:
        if isinstance(m, dict):
            entities = [m.get(side, {}).get("entity") for side in ("a", "b") if isinstance(m.get(side), dict)]
            check(f"matrix entry {m.get('label')!r}", m.get("convergence_window_seconds"), entities)
    for sv in rules.get("single_valued") if isinstance(rules.get("single_valued"), list) else []:
        if isinstance(sv, dict):
            check(f"single-valued {sv.get('entity')!r}.{sv.get('field')!r}", sv.get("convergence_window_seconds"), [sv.get("entity")])
    return out


def _window_problems_of(readable: dict[str, Path]) -> list[Problem]:
    """Reads the three files the window check needs; a file that cannot be read as an object is reported by the checks above, so it is skipped here."""
    bodies = []
    for kind in ("recon_rules", "evidence_mapping", "pack"):
        try:
            body = json.loads(readable[kind].read_text(encoding="utf-8")) if kind in readable else None
        except (ValueError, UnicodeDecodeError):
            body = None
        if not isinstance(body, dict):
            return []
        bodies.append(body)
    return _window_problems(*bodies)


def check_manifest(manifest_path: Path, root: Path) -> list[Problem]:
    """PCK-02 (A333, EVD-06 hash-pin of A320): the pack manifest lists the pack files the core loads with their SHA-256 and names the expected
    evidence-mapping and rule-set ids. Fails when a listed file's SHA-256 differs or the file is missing, a file of a listed kind is not listed,
    an id the manifest names is not the id the file carries, or a path escapes the pack directory (`..`, absolute, a symlink). `root` is the pack
    directory (`packs/`); paths are relative to it. Never reads a path that failed the escape rules."""
    try:
        doc = validate.load_strict(manifest_path)
    except ValueError as exc:
        return [("manifest", f"{manifest_path.name} is not valid JSON: {exc}")]
    # The escape rules run first and name the path; the schema also refuses these paths, so its duplicate complaint about the same path is dropped.
    out: list[Problem] = []
    named: set[tuple[str, ...]] = set()
    raw = doc.get("files") if isinstance(doc, dict) else None
    for i, f in enumerate(raw if isinstance(raw, list) else []):
        why = _manifest_path_problem(f["path"]) if isinstance(f, dict) and isinstance(f.get("path"), str) else None
        if why:
            out.append(("manifest", f"{_shown(f['path'])} {why}"))
            named.add(("files", str(i), "path"))
    # A579 (interim; SOT-C-33): a manifest of version 3 or later lists its limits files; there is no opt-in. The schema says the same; this names the version.
    version = doc.get("version") if isinstance(doc, dict) else None
    if isinstance(version, int) and not isinstance(version, bool) and version >= MANIFEST_LIMITS_FROM_VERSION and isinstance(raw, list) \
            and not any(isinstance(f, dict) and f.get("kind") == "limits" for f in raw):
        out.append(("manifest", f"a manifest of version {version} must list its limits files (A579); it lists none"))
        named.add(("files",))
    out += _injection_problems(doc)
    v2 = manifest_path.name == "manifest.v3.json"  # the schema version a manifest declares is its file name's (A1210); every earlier name is read at manifest.v2.json
    matcher_kind = "party_matcher" if v2 else "recipient_matcher"
    out += _matcher_problems(doc, matcher_kind)
    errs = sorted(validate.StrictValidator(validate.load_strict(MANIFEST_SCHEMA_V3 if v2 else MANIFEST_SCHEMA)).iter_errors(doc), key=lambda e: list(map(str, e.absolute_path)))
    errs = [e for e in errs if tuple(map(str, e.absolute_path)) not in named]
    if errs or out:
        return out + [("manifest", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    try:
        folder = manifest_path.resolve().parent.relative_to(root.resolve()).as_posix()
    except ValueError:
        folder = ""
    if not PACK_FOLDER.match(folder):
        return out + [("manifest", "the manifest does not sit in its pack's own folder directly under the pack directory, so where its files live cannot be known")]
    kinds = {k: v for k, v in manifest_kinds(folder).items() if k != ("recipient_matcher" if v2 else "party_matcher")}  # PCK-07: one of the two names of the matcher kind, by the manifest's file name
    files = doc["files"]
    by_kind: dict[str, list[dict]] = {k: [f for f in files if f["kind"] == k] for k in kinds}
    for kind, entries in by_kind.items():
        if kind in SINGLE_KINDS and len(entries) != 1:
            out.append(("manifest", f"the manifest must list exactly one {kind} file, it lists {len(entries)}"))
        if kind in OPTIONAL_KINDS and len(entries) > 1:
            out.append(("manifest", f"the manifest must list at most one {kind} file, it lists {len(entries)}"))

    seen: set[str] = set()
    readable: dict[str, Path] = {}
    for f in files:
        rel = f["path"]
        if rel in seen:
            out.append(("manifest", f"{rel} is listed twice"))
            continue
        seen.add(rel)
        why = _manifest_path_problem(rel)
        if why:
            out.append(("manifest", f"{_shown(rel)} {why}"))
            continue
        folder, glob = kinds[f["kind"]]
        parent = Path(rel).parent.as_posix().removeprefix(".")
        inside = parent == folder or (folder != "" and parent.startswith(folder + "/"))
        if not inside or not fnmatch.fnmatch(Path(rel).name, glob):
            out.append(("manifest", f"{rel} is listed as {f['kind']} but a {f['kind']} file lives at {(folder + '/') if folder else ''}{glob}"))
        link = _symlink_in(root, rel)
        if link:
            out.append(("manifest", f"{rel}: {link} is a symlink, which escapes the pack directory by design; a pinned file is a plain file"))
            continue
        path = root / rel
        if not path.exists():
            out.append(("manifest", f"{rel} does not exist"))
            continue
        if not path.is_file():
            out.append(("manifest", f"{rel} is not a regular file"))
            continue
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        if digest != f["sha256"]:
            out.append(("manifest", f"{rel}: sha256 is {digest}, the manifest pins {f['sha256']}"))
        readable[f["kind"]] = path
    for kind, (folder, glob) in kinds.items():
        base = root / folder
        if not base.is_dir():
            continue
        if kind == "injection_patterns" and not by_kind[kind] and doc["version"] < MANIFEST_INJECTION_FROM_VERSION:
            continue  # A664: a manifest below the gate that lists none carries no pattern data; the loader serves nothing it does not pin and does not scan for the kind either
        if kind == matcher_kind and not by_kind[kind] and doc["version"] < MANIFEST_MATCHER_FROM_VERSION:
            continue  # A710: a manifest below the gate that lists none carries no matcher data; the loader serves nothing it does not pin
        for dirpath, dirnames, filenames in os.walk(base, followlinks=False):
            if folder == "":
                dirnames[:] = []  # the pack folder itself: only its own files, not the whole tree
            for name in sorted(dirnames + filenames):
                full = Path(dirpath) / name
                if full.is_symlink():
                    if folder == "" and not fnmatch.fnmatch(name, glob):
                        continue  # the pack folder holds other things; only a link that looks like a pack file counts
                elif name in dirnames or not fnmatch.fnmatch(name, glob):
                    continue
                rel = full.relative_to(root).as_posix()
                if rel in seen:
                    continue
                suffix = " (a symlink)" if full.is_symlink() else ""
                out.append(("manifest", f"{rel}{suffix} is a {kind} file and is not listed in the manifest"))
    out += _graph_set_problems(by_kind["action_graph"], readable.get("pack"))
    out += _manifest_id_problems(doc["manifest_id"], readable.get("pack"))
    expected = doc["expected"]
    for kind, id_key, want_key in (("evidence_mapping", "mapping_id", "evidence_mapping_id"), ("recon_rules", "ruleset_id", "recon_rule_set_id"),
                                   ("injection_patterns", "pack_id", "injection_patterns_id")):
        path = readable.get(kind)
        if path is None:
            continue
        rel = path.relative_to(root).as_posix() if not path.is_symlink() else path.name
        try:
            body = json.loads(path.read_text(encoding="utf-8"))
        except (ValueError, UnicodeDecodeError):
            out.append(("manifest", f"{rel} is not valid JSON, so its id cannot be read"))
            continue
        carried = _manifest_id(body, id_key) if isinstance(body, dict) else None
        if carried is None:
            out.append(("manifest", f"{rel} carries no usable {id_key} and integer version"))
        elif carried != expected[want_key]:
            out.append(("manifest", f"{rel} carries {carried}, the manifest expects {want_key} {expected[want_key]}"))
        if kind == "recon_rules":
            out += [("manifest", f"{rel} is not a valid rule set: {m}") for _, m in check_recon_rules(body)]
        if kind == "evidence_mapping" and isinstance(body, dict) and body.get("ruleset") != expected["recon_rule_set_id"]:
            out.append(("manifest", f"{rel} feeds rule set {body.get('ruleset')!r}, the manifest expects {expected['recon_rule_set_id']}"))
        if kind == "evidence_mapping" and isinstance(body, dict):
            out += [("manifest", f"{rel} {m}") for m in _target_version_problems(body, readable.get("pack"))]
    out += _window_problems_of(readable)
    out += _priority_routing_problems(readable.get("priority_routing"), readable.get("pack"), root)
    return out


def _manifest_id_problems(manifest_id: str, pack_file: Path | None) -> list[Problem]:
    """A1201: the schema accepts any `<name>.manifest`, so the id is checked here against the pack file the manifest pins: it is that file's own `pack_id` and `.manifest`, never a fixed id.
    The core's loader makes the same check against the id the tenant's binding names."""
    if pack_file is None:
        return []  # the pack file is missing or unsafe, which is already a problem of its own
    try:
        pack_id = json.loads(pack_file.read_text(encoding="utf-8")).get("pack_id")
    except (ValueError, UnicodeDecodeError, AttributeError):
        pack_id = None
    if not isinstance(pack_id, str) or not PACK_FOLDER.match(pack_id):
        return [("manifest", "the pack file the manifest pins carries no usable pack_id, so the manifest's id cannot be checked (A1201)")]
    want = pack_id + MANIFEST_ID_SUFFIX
    if manifest_id != want:
        return [("manifest", f"the manifest's id is {manifest_id!r}; the pack file it pins is {pack_id!r}, so the id must be {want!r} (A1201)")]
    return []


def _target_version_problems(mapping: dict, pack_file: Path | None) -> list[str]:
    """EXP-01 (A556, A706, A710): the optional `target_versions` member of the evidence mapping is checked the way the Go loader checks it (trust/reconcile/mapping): a non-empty list of
    `{source, token, complete}`, each a non-empty text, the marker not the token, no other member, one declaration per source, and every source one of the pack's evidence sources."""
    if "target_versions" not in mapping:
        return []
    decls = mapping["target_versions"]
    if not isinstance(decls, list) or not decls:
        return ["target_versions must be a non-empty list of declarations"]
    sources: set[str] | None = None
    if pack_file is not None:
        try:
            pack = json.loads(pack_file.read_text(encoding="utf-8"))
            sources = {e["source_id"] for e in pack.get("evidence_sources", []) if isinstance(e, dict) and isinstance(e.get("source_id"), str)}
        except (ValueError, UnicodeDecodeError, OSError, AttributeError):
            sources = None
    problems: list[str] = []
    seen: set[str] = set()
    for i, d in enumerate(decls):
        where = f"target_versions[{i}]"
        if not isinstance(d, dict) or set(d) != {"source", "token", "complete"}:
            problems.append(f"{where} must be an object with exactly source, token and complete")
            continue
        if not all(isinstance(d[k], str) and d[k] for k in ("source", "token", "complete")):
            problems.append(f"{where} must name a source, a token member and a complete member as non-empty text")
            continue
        if d["token"] == d["complete"]:
            problems.append(f"{where}: the complete marker must be a member other than the token")
        if d["source"] in seen:
            problems.append(f"{where}: the source {d['source']} is declared twice")
        seen.add(d["source"])
        if sources is not None and d["source"] not in sources:
            problems.append(f"{where}: the source {d['source']} is not an evidence source of the pack")
    return problems


def _priority_routing_problems(member: Path | None, pack_file: Path | None, root: Path) -> list[Problem]:
    """PCK-09 (A644, A616): the priority routing member is valid against its schema (priority HIGH|NORMAL|LOW, a non-empty owner queue, nothing unknown), and every phase it
    routes is one the verified pack names in predicate_variables.sla_phase and every queue is one of the pack's routing_allowlist. A660: every phase of sla_phase
    (the clock statuses; a test ties the list to trust/clocks) must have an entry."""
    if member is None:
        return []
    rel = member.relative_to(root).as_posix() if not member.is_symlink() else member.name
    try:
        body = validate.load_strict(member)
    except (ValueError, UnicodeDecodeError) as exc:
        return [("manifest", f"{rel} (priority_routing) is not valid JSON: {str(exc)[:100]}")]
    errs = sorted(validate.StrictValidator(validate.load_strict(PRIORITY_ROUTING_SCHEMA)).iter_errors(body), key=lambda e: list(map(str, e.absolute_path)))
    if errs:
        return [("manifest", f"{rel} (priority_routing) {'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    if pack_file is None:
        return []
    try:
        pack = json.loads(pack_file.read_text(encoding="utf-8"))
    except (ValueError, UnicodeDecodeError):
        return []  # the pack file's own problems are reported elsewhere; its phases and queues cannot be read
    phases = ((pack.get("predicate_variables") or {}).get("sla_phase") or {}).get("values") if isinstance(pack, dict) else None
    queues = pack.get("routing_allowlist") if isinstance(pack, dict) else None
    out: list[Problem] = []
    for phase, e in body["phases"].items():
        if not isinstance(phases, list) or phase not in phases:
            out.append(("manifest", f"{rel} (priority_routing): phase {phase!r} is not one the pack's sla_phase names"))
        if not isinstance(queues, list) or e["owner_queue"] not in queues:
            out.append(("manifest", f"{rel} (priority_routing): phase {phase!r} routes to {e['owner_queue']!r}, which is not in the pack's routing_allowlist"))
    for phase in phases if isinstance(phases, list) else []:
        if phase not in body["phases"]:
            out.append(("manifest", f"{rel} (priority_routing): the pack's sla_phase {phase!r} has no entry"))
    return out


GOVERNED_WRITE_LIMITS_SCHEMA = ROOT / "packs/schemas/governed_write_limits.v1.json"


FIN_GOVERNED_LIMITS = ROOT / "packs/fintech/limits/governed_write_limits.json"
DRIFT_EXEMPT = ("pack_id", "source")


def check_governed_limits_drift(limits: dict, fin: dict) -> list[Problem]:
    """A1372 (PCK-08; AGENT-16): every member a pack's governed-write limits share with fin's equals fin's value (the file is copied from fin by ruling). `pack_id` and `source` differ by design. The message names the member, never a value."""
    return [("governed_write_limits", f"{k}: differs from fin's value (the file is copied from fin by ruling A1372)") for k in sorted(set(limits) & set(fin)) if k not in DRIFT_EXEMPT and limits[k] != fin[k]]


def check_governed_write_limits(limits: dict) -> list[Problem]:
    """PCK-08 (A873; AGENT-16; REQ-AGT-005): the pack's governed-write limits file is valid against its schema: every Founder value present, a time a positive integer, money integer minor units plus a three-letter currency,
    owner Founder, a version, the SYNTHETIC label and nothing unknown. The message names the member, never a value."""
    errs = sorted(validate.StrictValidator(validate.load_strict(GOVERNED_WRITE_LIMITS_SCHEMA)).iter_errors(limits), key=lambda e: list(map(str, e.absolute_path)))
    return [("governed_write_limits", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]


TRIPWIRES_SCHEMA = ROOT / "packs/schemas/tripwires.v1.json"


def check_tripwires(doc: dict, pack_id: str | None = None, capabilities: list[dict] | None = None) -> list[Problem]:
    """EXE-13 (AGENT-16; A833, A1529): the pack's tripwire rules are valid against their schema (closed signal list, a capability scope and nothing wider, distinct_principals on a capability rule, nothing unknown),
    no two rules share an id, and each rule is on a capability the pack registers and does not prohibit (`capabilities`, the pack's own list): a rule on any other could never act. The message names the member, never a value."""
    errs = sorted(validate.StrictValidator(validate.load_strict(TRIPWIRES_SCHEMA)).iter_errors(doc), key=lambda e: list(map(str, e.absolute_path)))
    out: list[Problem] = [("tripwires", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    rules = doc.get("rules") if isinstance(doc, dict) else None
    if isinstance(rules, list):
        ids = [r.get("id") for r in rules if isinstance(r, dict)]
        if len(ids) != len(set(ids)):
            out.append(("tripwires", "rules: two rules share an id"))
        prohibited = {c.get("capability_id"): c.get("prohibited", True) for c in capabilities or [] if isinstance(c, dict)}
        for i, r in enumerate(rules):
            if isinstance(r, dict) and isinstance(r.get("scope"), dict) and r["scope"].get("kind") == "TENANT":  # A2155: nothing carries such a rule out; the Record verifier stops a tenant (D5)
                out.append(("tripwires", f"rules/{i}/scope/kind: a rule never stops the whole tenant"))
            key = r["scope"].get("key") if isinstance(r, dict) and isinstance(r.get("scope"), dict) else None
            if isinstance(key, str) and prohibited.get(key, True):
                out.append(("tripwires", f"rules/{i}/scope/key: the capability is {'prohibited' if key in prohibited else 'not registered'} in the pack"))
    if pack_id is not None and isinstance(doc, dict) and doc.get("pack_id") != pack_id:
        out.append(("tripwires", "pack_id: the document is not this pack's"))
    return out


APPROVAL_EVIDENCE_SCHEMA = ROOT / "packs/schemas/approval_evidence.v1.json"


def check_approval_evidence(doc: dict, want_pack_id: str = "fin") -> list[Problem]:
    """TRU-15 (AGENT-16; A1774): the pack's approval-evidence policy is valid against its schema (a positive whole age, non-empty lists of distinct factors, nothing unknown) and every possession
    factor is also an allowed factor, and the document is this pack's own (the schema keeps the pack id a plain name; the check compares it). The message names the member, never a value."""
    errs = sorted(validate.StrictValidator(validate.load_strict(APPROVAL_EVIDENCE_SCHEMA)).iter_errors(doc), key=lambda e: list(map(str, e.absolute_path)))
    out: list[Problem] = [("approval_evidence", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    if isinstance(doc, dict) and doc.get("pack_id") != want_pack_id:
        out.append(("approval_evidence", "pack_id: not this pack's"))
    if isinstance(doc, dict) and isinstance(doc.get("allowed_amr"), list) and isinstance(doc.get("possession_amr"), list):
        if not set(map(str, doc["possession_amr"])) <= set(map(str, doc["allowed_amr"])):
            out.append(("approval_evidence", "possession_amr: a possession factor is not an allowed factor"))
    return out


LATTICE_STATES = ("EFFECT_CONFIRMED", "EFFECT_ABSENT_CONFIRMED", "EFFECT_PENDING", "EFFECT_UNKNOWN", "CORRECTION_CONFIRMED", "CORRECTION_PENDING", "CONTRADICTORY", "ORDER_UNCERTAIN", "INSUFFICIENT_EVIDENCE")


LATTICE_REASON = re.compile(r"\A[a-z][a-z0-9]*\.reason\.[a-z][a-z0-9_]*\Z")
LATTICE_NAME = re.compile(r"\A[a-z][a-z0-9_.]{0,63}\Z")


def _lattice_reasons(reasons: object, reason_codes: set[str] | None) -> list[Problem]:
    """The three pack reason codes Trust gives when the finality table refuses or escalates: each is a reason code, and (where the pack's catalogue is known) a code of it."""
    names = ("reject", "not_established", "envelope_full")
    if not isinstance(reasons, dict) or set(reasons) != set(names):
        return [("effect_lattice", "`reasons` is not a closed object of reject, not_established and envelope_full")]
    out: list[Problem] = []
    for name in names:
        code = reasons[name]
        if not isinstance(code, str) or not LATTICE_REASON.match(code):
            out.append(("effect_lattice", f"reasons.{name} is not a reason code"))
        elif reason_codes is not None and code not in reason_codes:
            out.append(("effect_lattice", f"reasons.{name} is not a code of the pack's reason catalogue"))
    return out


def _lattice_original(original: object) -> list[Problem]:
    """Where the sealed original's magnitude is: a source, a list of the payload, at least one equality condition, and the field that holds it."""
    watch = original.get("watch") if isinstance(original, dict) else None
    watch_ok = watch is None or (isinstance(watch, dict) and set(watch) == {"key", "correlation", "capability", "target"} and all(isinstance(v, str) and LATTICE_NAME.match(v) for v in watch.values()))
    keys = set(original) - {"watch", "finality"} if isinstance(original, dict) else set()
    watch_ok = watch_ok and (not isinstance(original, dict) or "finality" not in original or (isinstance(original["finality"], str) and bool(LATTICE_NAME.match(original["finality"]))))
    ok = watch_ok and isinstance(original, dict) and keys == {"source", "list", "where", "field"} and all(isinstance(original[k], str) and LATTICE_NAME.match(original[k]) for k in ("source", "list", "field"))
    where = original.get("where") if isinstance(original, dict) else None
    ok = ok and isinstance(where, list) and len(where) >= 1 and all(isinstance(c, dict) and set(c) == {"field", "equals"} and isinstance(c["field"], str) and LATTICE_NAME.match(c["field"])
                                                                          and isinstance(c["equals"], str) and c["equals"] != "" for c in where)
    return [] if ok else [("effect_lattice", "`original` is not a source, a list, field/equals conditions, a field and, optionally, a `watch` of key, correlation, capability and target fields")]


def _lattice_variants(where: str, row: dict) -> list[Problem]:
    """A1353: the finality a row declares for each value the sealed original can state: all three, each of the kind its name says, a window only on the revocable one; the row is a confirmed absence."""
    v = row["variants"]
    kinds = {"irrevocable": "IRREVOCABLE", "revocable": "REVOCABLE_WITHIN", "undeclared": "UNDECLARED"}
    if not isinstance(v, dict) or set(v) != set(kinds):
        return [("effect_lattice", f"{where}: `variants` has exactly irrevocable, revocable and undeclared")]
    out: list[Problem] = []
    for name, kind in kinds.items():
        f = v[name]
        window = isinstance(f, dict) and set(f) == {"kind", "window_seconds"} and isinstance(f["window_seconds"], int) and not isinstance(f["window_seconds"], bool) and f["window_seconds"] > 0
        if not isinstance(f, dict) or f.get("kind") != kind or (kind == "REVOCABLE_WITHIN" and not window) or (kind != "REVOCABLE_WITHIN" and set(f) != {"kind"}):
            out.append(("effect_lattice", f"{where}: variants.{name} is not of the kind {kind} (a window only on the revocable one)"))
    if row.get("state") != "EFFECT_ABSENT_CONFIRMED":
        out.append(("effect_lattice", f"{where}: only a confirmed absence has finality variants"))
    if isinstance(row.get("finality"), dict) and row["finality"].get("kind") != "UNDECLARED":
        out.append(("effect_lattice", f"{where}: a row with variants declares UNDECLARED itself: the member unset or unknown must fail closed, never irrevocable"))
    return out


def check_revocable_window(lattice: dict, governed: dict) -> list[Problem]:
    """A1353: the window of every revocable variant is exactly the Founder's revocability_window_ms in seconds, so the two files cannot drift apart. The data states the kind; the value stays the Founder's."""
    ms = governed.get("revocability_window_ms") if isinstance(governed, dict) else None
    out: list[Problem] = []
    for row in lattice.get("classifications", []) if isinstance(lattice, dict) else []:
        rev = (row.get("variants") or {}).get("revocable") if isinstance(row, dict) else None
        if rev is None:
            continue
        if not isinstance(ms, int) or isinstance(ms, bool) or ms % 1000 != 0 or rev.get("window_seconds") != ms // 1000:
            out.append(("effect_lattice", f"{row.get('classification')}: the revocable window is {rev.get('window_seconds')} s but revocability_window_ms is {ms}: they must be equal (A1353)"))
    return out


SEALED_FACT_FORMS = {"text", "sha256_hex"}
SEALED_FACT_NAME = re.compile(r"\A[a-z][a-z0-9_]{0,63}\Z")


def check_sealed_facts(doc: object, pack: dict) -> list[Problem]:
    """GW1 (A1377, N3; REQ-CAP-006; INV-02, INV-14): the pack's sealed-fact declaration is exactly what trust/sealedfacts.Load reads: a label, a source the pack's evidence descriptors declare and one or more facts, each of a unique
    name (never one of the sealed original's `original_` facts), a member of a String field of that source's descriptor and a closed form. A message names the member, never a value."""
    if not isinstance(doc, dict) or set(doc) != {"label", "source", "facts"} or not isinstance(doc["label"], str) or not isinstance(doc["source"], str) or not isinstance(doc["facts"], list) or not doc["facts"]:
        return [("sealed_facts", "the declaration is not a closed object of a label, a source and a non-empty list of facts")]
    fields = {}
    for d in pack.get("evidence_descriptors", []):
        if isinstance(d, dict) and d.get("source") == doc["source"]:
            fields = {k: v.get("type") for k, v in d.get("fields", {}).items() if isinstance(v, dict)}
    if not fields:
        return [("sealed_facts", "`source` is not the source of an evidence descriptor of the pack")]
    out: list[Problem] = []
    seen: set[str] = set()
    for i, f in enumerate(doc["facts"]):
        where = f"facts[{i}]"
        if not isinstance(f, dict) or set(f) != {"name", "field", "form"} or not all(isinstance(f[k], str) for k in f):
            out.append(("sealed_facts", f"{where}: not a closed object of a name, a field and a form"))
            continue
        if not SEALED_FACT_NAME.match(f["name"]) or f["name"].startswith("original_"):
            out.append(("sealed_facts", f"{where}: the name is not a lower-case word, or it is a sealed original's fact"))
        if f["name"] in seen:
            out.append(("sealed_facts", f"{where}: the name is declared twice"))
        seen.add(f["name"])
        if f["form"] not in SEALED_FACT_FORMS:
            out.append(("sealed_facts", f"{where}: the form is not one of text and sha256_hex"))
        if fields.get(f["field"]) != "String":
            out.append(("sealed_facts", f"{where}: the field is not a String field of the source's descriptor"))
    return out


def check_effect_lattice(lattice: dict, classifications: list[str], reason_codes: set[str] | None = None) -> list[Problem]:
    """GW1 (A1320, REQ-TRU-013; INV-14, INV-32): the pack's classification table is exactly what trust/lattice.Load reads: a closed list, every member present, one row per classification of the pack's rule set, one of the nine
    core states, a finality of IRREVOCABLE, REVOCABLE_WITHIN (with a positive whole window) or UNDECLARED. A classification the table does not name is not an error here: the core maps it to INSUFFICIENT_EVIDENCE."""
    out: list[Problem] = []
    if not isinstance(lattice, dict) or not {"classifications"} <= set(lattice) <= {"classifications", "reasons", "original"} or not isinstance(lattice["classifications"], list) or not lattice["classifications"]:
        return [("effect_lattice", "the table is not a closed object with a non-empty `classifications` list and, optionally, `reasons` and `original`")]
    out.extend(_lattice_reasons(lattice.get("reasons"), reason_codes) if "reasons" in lattice else [])
    out.extend(_lattice_original(lattice["original"]) if "original" in lattice else [])
    seen: set[str] = set()
    for i, row in enumerate(lattice["classifications"]):
        where = f"classifications[{i}]"
        if not isinstance(row, dict) or not {"classification", "state", "terminal", "freezes_target", "finality"} <= set(row) <= {"classification", "state", "terminal", "freezes_target", "finality", "variants"}:
            out.append(("effect_lattice", f"{where}: not a closed row of the five members and, optionally, `variants`"))
            continue
        if "variants" in row:
            out.extend(_lattice_variants(where, row))
        name = row["classification"]
        if name in seen:
            out.append(("effect_lattice", f"{where}: {name} is named twice"))
        seen.add(name)
        if name not in classifications:
            out.append(("effect_lattice", f"{where}: {name} is not a classification of the pack's rule set"))
        if row["state"] not in LATTICE_STATES:
            out.append(("effect_lattice", f"{where}: the state is not one of the nine core states"))
        if not isinstance(row["terminal"], bool) or not isinstance(row["freezes_target"], bool):
            out.append(("effect_lattice", f"{where}: terminal and freezes_target are booleans"))
        fin = row["finality"]
        if not isinstance(fin, dict) or fin.get("kind") not in ("IRREVOCABLE", "REVOCABLE_WITHIN", "UNDECLARED") or set(fin) - {"kind", "window_seconds"}:
            out.append(("effect_lattice", f"{where}: the finality is not a kind and, for REVOCABLE_WITHIN only, a window"))
        elif (fin["kind"] == "REVOCABLE_WITHIN") != ("window_seconds" in fin) or ("window_seconds" in fin and (not isinstance(fin["window_seconds"], int) or isinstance(fin["window_seconds"], bool) or fin["window_seconds"] < 1)):
            out.append(("effect_lattice", f"{where}: a window is declared exactly for REVOCABLE_WITHIN and is a positive whole number of seconds"))
        elif row["state"] != "EFFECT_ABSENT_CONFIRMED" and fin["kind"] != "UNDECLARED" and row["state"] not in ("EFFECT_CONFIRMED", "CORRECTION_CONFIRMED"):
            out.append(("effect_lattice", f"{where}: a state that is not settled declares no finality"))
    return out


MAX_CLARIFICATION_EXPIRY_MS = 259200000  # A808: 72 hours; the ceiling of the expiry, set by the ruling and not by the pack


EXPLANATION_VOCABULARY_SCHEMA = ROOT / "packs/schemas/explanation_vocabulary.v1.json"
FACT_PLACES = ("subject.identifier_suffix", "subject.time", "case.reference", "case.team", "case.committed_time")  # every pack fills these; subject.amount only a pack with amounts
FACT_SLOT = re.compile(r"\{fact:([^{}]*)\}")


def check_explanation_vocabulary(doc: dict, pack: dict, templates: dict[str, dict]) -> list[Problem]:
    """A1151 (REQ-EXP-002, REQ-TST-006; INV-14): the pack's explanation vocabulary is valid against its closed schema and fits the pack: its pack id; one fact kind for each place the core fills, each id once
    (dots and underscores make one id); a unit on the amount and nowhere else, one of the pack's `units` where it declares them; suffix words only for locales of the pack, and one for every locale that has
    templates; and a fact kind for every `{fact:...}` slot of those templates. `templates` is locale to its template object. A pack with no `units` member passes the unit check: the core then makes no
    explanation facts and names the gap."""
    schema = validate.load_strict(EXPLANATION_VOCABULARY_SCHEMA)
    errs = sorted(validate.StrictValidator(schema).iter_errors(doc), key=lambda e: list(map(str, e.absolute_path)))
    out: list[Problem] = [("explanation_vocabulary", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    if out:
        return out

    def problem(text: str) -> None:
        out.append(("explanation_vocabulary", text))

    if doc["pack_id"] != pack.get("pack_id"):
        problem(f"pack_id is {doc['pack_id']}, not the pack's")
    places = [k["grouping"] for k in doc["fact_kinds"]]
    for place in sorted({p for p in places if places.count(p) > 1}):
        problem(f"two fact kinds fill {place}")
    for place in FACT_PLACES:
        if place not in places:
            problem(f"no fact kind fills {place}")
    ids = [k["id"].replace(".", "_") for k in doc["fact_kinds"]]
    if len(set(ids)) != len(ids):
        problem("two fact kinds make the same fact id")
    units = {u["code"] for u in pack.get("units", [])}
    for kind in doc["fact_kinds"]:
        if (kind["grouping"] == "subject.amount") != ("unit_ref" in kind):
            problem(f"{kind['id']}: unit_ref belongs to subject.amount, which must have one")
        elif units and "unit_ref" in kind and kind["unit_ref"] not in units:
            problem(f"{kind['id']}: {kind['unit_ref']} is not a unit of the pack")
    words = doc["identifier_suffix_word"]
    locales = {loc["code"] for loc in pack.get("understanding", {}).get("locales", [])}
    languages = {c.split("-")[0] for c in locales}
    for code in sorted(set(words) - locales - languages):
        problem(f"identifier_suffix_word.{code}: not a locale of the pack")
    for loc, texts in sorted(templates.items()):
        if loc not in words and loc.split("-")[0] not in words:
            problem(f"no identifier_suffix_word for {loc}, which has templates")
        used = {slot for text in texts.values() if isinstance(text, str) for slot in FACT_SLOT.findall(text)}
        for slot in sorted(used - {k["id"] for k in doc["fact_kinds"]}):
            problem(f"{loc}: a template names the fact {slot}, which no fact kind fills")
    return out


PACKET_LABELS_SCHEMA = ROOT / "packs/schemas/packet_labels.v3.json"
PACKET_LABELS_SCHEMA_V2 = ROOT / "packs/schemas/packet_labels.v2.json"  # AGENT-15: a file that says 2.0 stays valid
PACKET_LABELS_SCHEMAS = {"2.0": PACKET_LABELS_SCHEMA_V2, "3.0": PACKET_LABELS_SCHEMA}
PACKET_LABEL_FAMILIES = ("capability", "reason", "slot_status", "connector_tier", "risk_signal", "actor_kind")


def check_packet_labels(labels: dict, pack: dict) -> list[Problem]:
    """A919 (REQ-TRU-015, REQ-UI-001; INV-14): the pack's approval-packet labels are valid against their schema, and every code the approver's packet view shows has a label: each capability of the pack and each
    code of its reason catalogue, every SlotState and ActorKind of enums.v2, the three connector tiers, and the pack's declared risk signals (at least one); a label for a code that is none of these is refused, a
    label that is empty, over-long, holds a run of five digits, is the code itself or reads as a code is refused. A file is checked against the schema of the version it says, 2.0 or 3.0, and one that says another is refused by that; a version 3 file may hold the texts of a confirmed write (`check_confirmed_texts`).
    The message names the family and the code, never a label text."""
    out: list[Problem] = []
    version = labels.get("schema_version") if isinstance(labels, dict) else None
    schema = PACKET_LABELS_SCHEMAS.get(version) if isinstance(version, str) else None
    if schema is None:
        return [("packet_labels", f"schema_version {version!r} is not 2.0 or 3.0")]
    errs = sorted(validate.StrictValidator(validate.load_strict(schema)).iter_errors(labels), key=lambda e: list(map(str, e.absolute_path)))
    out += [("packet_labels", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]
    if out:
        return out
    if labels["pack_id"] != pack.get("pack_id"):
        return [("packet_labels", "pack_id: not the id of the pack the labels are checked against")]
    enums = validate.load_strict(validate.SCHEMAS / "enums.v2.json")["$defs"]
    wanted = {
        "capability": {cap["capability_id"] for cap in pack.get("capabilities", [])},
        "reason": {r["code"] for r in pack.get("reason_catalogue", [])},
        "slot_status": set(enums["SlotState"]["enum"]),
        "connector_tier": {"A", "B", "C"},
        "actor_kind": set(enums["ActorKind"]["enum"]),
    }
    for family, codes in wanted.items():
        have = set(labels[family])
        out += [("packet_labels", f"{family}: no label for {code}") for code in sorted(codes - have)]
        out += [("packet_labels", f"{family}: a label for {code}, which is not a code of the pack") for code in sorted(have - codes)]
    for family in PACKET_LABEL_FAMILIES:
        for code, text in sorted(labels[family].items()):
            if text.strip().lower() == code.lower() or re.search(r"[A-Za-z0-9]+[_.][A-Za-z0-9]+", text):
                out.append(("packet_labels", f"{family}: the label for {code} reads as a code, not plain language"))
    for member, text in sorted(labels["next_step"].items()):
        if re.search(r"[A-Za-z0-9]+[_.][A-Za-z0-9]+", text) or re.fullmatch(r"[A-Z][A-Z0-9_]*", text.strip()):
            out.append(("packet_labels", f"next_step: the text {member} reads as a code, not plain language"))
    # A1336 (AGENT-15; REQ-TRU-017): each governed-write capability has exactly one set of packet texts, none for any other, and none reads as a code.
    governed = {cap["capability_id"] for cap in pack.get("capabilities", []) if "governed_write" in cap}
    have_g = set(labels["governed"])
    out += [("packet_labels", f"governed: no packet texts for {code}") for code in sorted(governed - have_g)]
    out += [("packet_labels", f"governed: texts for {code}, which declares no governed write") for code in sorted(have_g - governed)]
    catalogue = {r["code"] for r in pack.get("reason_catalogue", [])}
    for code, texts in sorted(labels["governed"].items()):
        if texts["reason_code"] not in catalogue:
            out.append(("packet_labels", f"governed: the reason code of {code} is not in the pack's reason catalogue"))
        for member, text in sorted(texts.items()):
            if member in ("reason_code", "approver_requirement"):
                continue
            if re.search(r"[A-Za-z0-9]+[_.][A-Za-z0-9]+", text) or re.fullmatch(r"[A-Z][A-Z0-9_]*", text.strip()):
                out.append(("packet_labels", f"governed: the text {member} of {code} reads as a code, not plain language"))
    return out + check_confirmed_texts(labels, pack)


def check_confirmed_texts(labels: dict, pack: dict) -> list[Problem]:
    """TRU-07 (A1967, A1597; REQ-TRU-009, REQ-TRU-015): each entry of the optional `confirmed` is for a capability the pack declares, that is not prohibited and that is not a governed write (its texts are the
    `governed` ones); its reason code and its tier have a label in the same file, so the packet can show both; and neither text reads as a code. The schema holds the shape. The message names the member, never a text."""
    out: list[Problem] = []
    capabilities = {cap["capability_id"]: cap for cap in pack.get("capabilities", [])}
    for code, entry in sorted(labels.get("confirmed", {}).items()):
        if code not in capabilities:
            out.append(("packet_labels", f"confirmed: texts for {code}, which the pack does not declare"))
        elif capabilities[code].get("prohibited") is not False:
            out.append(("packet_labels", f"confirmed: texts for {code}, which is prohibited"))
        elif "governed_write" in capabilities[code] or code in labels["governed"]:
            out.append(("packet_labels", f"confirmed: texts for {code}, which is governed and has its texts there"))
        for member, family in (("reason_code", "reason"), ("connector_tier", "connector_tier")):
            if entry[member] not in labels[family]:
                out.append(("packet_labels", f"confirmed: the {member} of {code} has no label in {family}"))
        for member in ("on_approve", "on_decline"):
            if re.search(r"[A-Za-z0-9]+[_.][A-Za-z0-9]+", entry[member]) or re.fullmatch(r"[A-Z][A-Z0-9_]*", entry[member].strip()):
                out.append(("packet_labels", f"confirmed: the text {member} of {code} reads as a code, not plain language"))
    return out


def check_limits_schema(limits: dict) -> list[Problem]:
    """A609 (interim; AGENT-15, AGENT-16): the shipped trust-limits file is validated against the trust-limits.v3 JSON Schema itself, so a file without the ceiling or a clarification time, a v1 or v2 shaped file and a
    file with an unknown member fail here whatever the hand-written routing rules say. The message names the member, never a value."""
    schemas = validate.load_schemas()
    registry = validate.make_registry(schemas)
    errs = validate.validator_for("trust-limits.v3", schemas, registry).iter_errors(limits)
    return [("trust_limits", f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.message[:140]}") for e in errs]


def check_clarification_times(limits: dict) -> list[Problem]:
    """A808 (interim; AMB-05, REQ-AMB-006, AGENT-16): the three clarification times are in the order options expiry < dormancy < expiry, and the expiry is at most 259200000 ms (72 hours). Only the order
    and that ceiling are checked: the values are the pack's (A803) and a missing or ill-typed member is the schema's finding (check_limits_schema), not a second message here. A message names the members, never a value."""
    options, dormancy, expiry = (limits.get(k) for k in ("clarification_options_expiry_ms", "clarification_dormancy_ms", "clarification_expiry_ms"))
    if not all(type(v) is int for v in (options, dormancy, expiry)):
        return []
    out: list[Problem] = []
    if not options < dormancy:
        out.append(("clarification_times", "clarification_options_expiry_ms is not below clarification_dormancy_ms: the options of a question must expire before the investigation can go dormant (A808)"))
    if not dormancy < expiry:
        out.append(("clarification_times", "clarification_dormancy_ms is not below clarification_expiry_ms: an investigation must be able to go dormant before it expires (A808)"))
    if expiry > MAX_CLARIFICATION_EXPIRY_MS:
        out.append(("clarification_times", f"clarification_expiry_ms is above {MAX_CLARIFICATION_EXPIRY_MS} ms (72 hours), the most a clarification may stay resumable (A808)"))
    return out


def check_trust_routing(pack: dict, limits: dict) -> list[Problem]:
    """A544 (interim; PERD v1.23 23.1, 23.3, 23.5, REQ-RES-002): the routing members of the pack's trust-limits document name only what the pack declares. An escalation reason of a classification
    is a catalogue code the pack produces from a state mapping, a clock phase's is one it produces from a clock mapping, a capability allowed under a freeze is a step of the pack's own handoff
    (A2119), and an anchor event is one a pack clock names, read from an entity the pack's evidence descriptors declare, at a field that descriptor declares as a Timestamp (A575). A classification, a phase or an event is routed at most once.
    No value is checked for being right: a value the documents do not state is not in the file (AGENT-16), and is an open decision, not a check."""
    out: list[Problem] = []

    def bad(msg: str) -> None:
        out.append(("trust_routing", msg))

    if limits.get("schema_version") != "3.0":  # A596 and A803 (interim): trust-limits is v3 and a v1 or v2 file has no compatibility path
        bad(f"schema_version {limits.get('schema_version')!r} is not 3.0: the pack's trust-limits document is trust-limits.v3 and a v1 or v2 file is refused (A596, A803)")
    if limits.get("pack_id") != pack["pack_id"]:
        bad(f"pack_id {limits.get('pack_id')!r} is not the pack's {pack['pack_id']!r}")
    produced = {r["code"]: r.get("produced_by") for r in pack["reason_catalogue"]}

    def reason(code: str, producer: str, where: str) -> None:
        if code not in produced:
            bad(f"{where}: reason code {code!r} is not in the pack's catalogue")
        elif produced[code] != producer:
            bad(f"{where}: reason code {code!r} is produced by {produced[code]}, not {producer}")

    def once(keys: list, what: str) -> None:
        for k in sorted({k for k in keys if keys.count(k) > 1}):
            bad(f"{what} {k!r} is routed twice")

    entries = limits.get("escalation_reasons", [])
    once([e["classification"] for e in entries], "classification")
    for e in entries:
        reason(e["reason_code"], "STATE_MAPPING", f"escalation_reasons[{e['classification']}]")
    caps = {c["capability_id"]: c for c in pack["capabilities"]}
    steps = {s["capability_id"] for s in pack.get("handoff", {}).get("steps", [])}  # each is bound to DELIVER_HANDOFF, APPEND_EVIDENCE or LOG_REFERENCE (check_handoff)
    for cid in limits.get("allowed_under_freeze", []):
        if cid not in caps:
            bad(f"allowed_under_freeze: capability {cid!r} is not declared by the pack")
        elif caps[cid]["prohibited"]:
            bad(f"allowed_under_freeze: capability {cid!r} is prohibited")
        elif cid not in steps:
            bad(f"allowed_under_freeze: capability {cid!r} is not a step of the pack's handoff (INV-20, A2119)")
    phases = limits.get("phase_routes", [])
    once([e["phase"] for e in phases], "phase")
    for e in phases:
        reason(e["reason_code"], "CLOCK_MAPPING", f"phase_routes[{e['phase']}]")
    anchors = limits.get("anchor_entities", [])
    once([e["event"] for e in anchors], "event")
    events = {c["anchor_event"] for c in pack.get("clocks", [])}
    descriptors = {d["entity"]: d for d in pack.get("evidence_descriptors", [])}
    for e in anchors:
        if e["event"] not in events:
            bad(f"anchor_entities: event {e['event']!r} is not the anchor event of any pack clock")
        if e["entity"] not in descriptors:
            bad(f"anchor_entities: entity {e['entity']!r} has no evidence descriptor in the pack")
            continue
        # A575 (interim): the field a clock's anchor is read from is a field the entity's descriptor declares, and a Timestamp.
        declared = descriptors[e["entity"]].get("fields", {})
        if e["field"] not in declared:
            bad(f"anchor_entities: field {e['field']!r} is not declared by the descriptor of entity {e['entity']!r}")
        elif declared[e["field"]].get("type") != "Timestamp":
            bad(f"anchor_entities: field {e['field']!r} of entity {e['entity']!r} is a {declared[e['field']].get('type')}, not a Timestamp")
    return out


def run(pack_path: Path, conformance: bool = False, pack: dict | None = None, graphs_override: dict[str, dict] | None = None,
        templates: str = "off") -> list[Problem]:
    """templates="enforce" adds the REQ-EXP-002 coverage check. It is off by default only until EXP-04 delivers the real pack's templates;
    EXP-04 cannot close until the real pack passes with it on (decision of 3 Nov 2026), and it turns it on in CI."""
    global CORE_REASON_CODES
    if not CORE_REASON_CODES:
        enums = validate.load_strict(validate.SCHEMAS / "enums.v1.json")
        CORE_REASON_CODES = set(enums["$defs"]["CoreReasonCode"]["enum"])
    if pack is None:
        try:
            pack = validate.load_strict(pack_path)
        except ValueError as exc:
            return [("schema", str(exc))]
    problems = check_schema(pack) + check_quantity_units(pack)
    graphs, graph_problems = ({}, []) if graphs_override is not None else load_graphs(pack, pack_path.parent)
    if graphs_override is not None:
        graphs = graphs_override
    problems += graph_problems
    if problems:  # the other checks assume a well-formed pack
        return problems
    problems += check_references(pack) + check_reasons(pack) + check_capabilities(pack) + check_compensation(pack) + check_tenant_zone(pack) + check_graph_link(pack, graphs) + check_predicates(pack, graphs) + check_write_when(pack) + check_write_when_link(pack, graphs) + check_subject_slot(pack) + check_outcome_bindings(pack, pack_path.parent)
    problems += check_archetype_bindings(pack) + check_handoff(pack) + check_read_capabilities(pack) + check_units(pack) + check_candidate_fields(pack)
    problems += check_graphs(pack, graphs) + check_graph_params(pack, graphs, pack_path.parent) + check_graph_permits(pack, graphs) + check_routing(pack) + check_disambiguation(pack) + check_slot_questions(pack) + check_principal_held(pack) + check_approver_roles(pack) + check_required_assurance(pack) + check_understanding(pack, pack_path.parent, conformance)
    if conformance:
        problems += check_conformance(pack)
    # A544: the pack's trust-limits document sits in the pack's own folder (`fintech_v1.json` is of `fintech/`); a pack with none (a conformance pack) has no routing to check.
    limits_path = pack_path.parent / pack_path.stem.rsplit("_v", 1)[0] / "limits" / "trust_limits.json"
    if limits_path.is_file():
        try:
            limits = validate.load_strict(limits_path)
        except ValueError as exc:
            problems.append(("trust_routing", str(exc)))
        else:
            problems += check_limits_schema(limits) + check_clarification_times(limits) + check_trust_routing(pack, limits)
    # GW1 (A1320): the classification table of the lattice sits beside it as a limits file; when present it must be exactly what the core loads, against the rule set of the same pack.
    lattice_path = limits_path.parent / "effect_lattice.json"
    if lattice_path.is_file():
        try:
            lattice = validate.load_strict(lattice_path)
            rules = validate.load_strict(limits_path.parent.parent / "recon_rules" / "rules.v1.json")
        except (ValueError, OSError) as exc:
            problems.append(("effect_lattice", str(exc)))
        else:
            problems += check_effect_lattice(lattice, sorted(rules.get("certainty", {})), {r["code"] for r in pack.get("reason_catalogue", [])})
    sealed_path = limits_path.parent / "sealed_facts.json"
    if sealed_path.is_file():
        try:
            problems += check_sealed_facts(validate.load_strict(sealed_path), pack)
        except (ValueError, OSError) as exc:
            problems.append(("sealed_facts", str(exc)))
    governed_file = limits_path.parent / "governed_write_limits.json"
    if lattice_path.is_file() and governed_file.is_file():
        try:
            problems += check_revocable_window(validate.load_strict(lattice_path), validate.load_strict(governed_file))
        except (ValueError, OSError):
            pass  # the two files' own checks report a file that does not load
    # TRU-15 (A1774): the pack's approval-evidence policy is Founder data and optional until the Founders supply it (with none, the core refuses every approval); a file that is present must be exactly the schema.
    approval_path = limits_path.parent / "approval_evidence.json"
    if approval_path.is_file():
        try:
            approval = validate.load_strict(approval_path)
        except ValueError as exc:
            problems.append(("approval_evidence", str(exc)))
        else:
            problems += check_approval_evidence(approval)
    # PCK-08 (A873): the Founder's governed-write values sit beside it. A pack with a limits folder must carry the file (a missing one is a problem, not a skipped check), and a malformed one fails here, whatever the manifest pin says.
    governed_path = limits_path.parent / "governed_write_limits.json"
    if governed_path.is_file():
        try:
            governed = validate.load_strict(governed_path)
        except ValueError as exc:
            problems.append(("governed_write_limits", str(exc)))
        else:
            problems += check_governed_write_limits(governed)
            if governed.get("pack_id") != "fin" and FIN_GOVERNED_LIMITS.is_file():
                problems += check_governed_limits_drift(governed, validate.load_strict(FIN_GOVERNED_LIMITS))
    elif governed_path.parent.is_dir():
        problems.append(("governed_write_limits", "the pack has a limits folder and no governed_write_limits.json"))
    # EXE-13: the pack's tripwire rules are Founder data and optional until the Founders supply them; a file that is present must be exactly the schema.
    tripwires_path = limits_path.parent / "tripwires.json"
    if tripwires_path.is_file():
        try:
            tripwires = validate.load_strict(tripwires_path)
        except ValueError as exc:
            problems.append(("tripwires", str(exc)))
        else:
            problems += check_tripwires(tripwires, pack.get("pack_id") if isinstance(pack, dict) else "", pack.get("capabilities") if isinstance(pack, dict) else None)
    # A919: the approval-packet labels sit in the pack's labels folder; a pack with a limits folder (one that governs writes and shows packets) must carry them, and a malformed or incomplete file fails here.
    labels_path = limits_path.parent.parent / "labels" / "packet_labels.json"
    if labels_path.is_file():
        try:
            labels = validate.load_strict(labels_path)
        except ValueError as exc:
            problems.append(("packet_labels", str(exc)))
        else:
            problems += check_packet_labels(labels, pack)
    elif limits_path.parent.is_dir():
        problems.append(("packet_labels", "the pack has a limits folder and no labels/packet_labels.json: a packet field without a label is refused"))
    # A1151: the explanation vocabulary sits in the pack's explanation folder. A pack with none passes here: the core makes no explanation facts for it and names the gap.
    folder = limits_path.parent.parent
    vocabulary_path = folder / "explanation" / "vocabulary.json"
    if vocabulary_path.is_file():
        try:
            vocabulary = validate.load_strict(vocabulary_path)
            texts = {loc["code"]: validate.load_strict(folder / "templates" / f"{loc['code']}.json")
                     for loc in pack.get("understanding", {}).get("locales", []) if (folder / "templates" / f"{loc['code']}.json").is_file()}
        except ValueError as exc:
            problems.append(("explanation_vocabulary", str(exc)))
        else:
            problems += check_explanation_vocabulary(vocabulary, pack, texts)
    if templates == "enforce":
        problems += check_templates(pack, pack_path.parent)
    return problems
