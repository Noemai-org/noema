"""packcheck against the real packs and the crafted bad packs (packs/fixtures/bad_packs). REQ-CAP-001, REQ-AG-001, REQ-AG-002.

A bad pack is a patch on packs/fintech_v1.json (or on one of its graph files): small enough to review, and the real pack is
the base, so a fixture can never drift into failing for an unrelated reason. Each fixture names the check that must fail and
a fragment of the message, so a fixture that fails for the wrong reason fails the test.
"""
import copy
import json
import random
import re
import string
import sys
import tempfile
import unittest
from unittest import mock
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent.parent
PACKS = ROOT / "packs"
WORK = PACKS / "fixtures/workitems"  # a pack of an enterprise with its own case system: the members the shipped pack no longer has (A2309)
BAD = sorted((PACKS / "fixtures/bad_packs").glob("*.json"))
CONFORMANCE = sorted((PACKS / "conformance").glob("*.json"))


def apply(doc, op):
    parts = [p for p in op["path"].split("/") if p]
    parent = doc
    for p in parts[:-1]:
        parent = parent[int(p)] if isinstance(parent, list) else parent[p]
    last = parts[-1]
    if op["op"] == "add" and isinstance(parent, list):
        parent.append(op["value"]) if last == "-" else parent.insert(int(last), op["value"])
    elif op["op"] in ("add", "replace"):
        if isinstance(parent, list):
            parent[int(last)] = op["value"]
        else:
            parent[last] = op["value"]
    elif op["op"] == "remove":
        del parent[int(last) if isinstance(parent, list) else last]
    else:
        raise ValueError(op)


def mutant(fixture):
    pack = json.loads((WORK / Path(fixture["base"]).relative_to("packs")).read_text())
    graphs = {rel: json.loads((WORK / rel).read_text()) for rel in pack["action_graph_files"]}
    for op in fixture["patch"]:
        apply(graphs[op["file"]] if "file" in op else pack, op)
    return pack, graphs


class RealPacks(unittest.TestCase):
    def test_fintech_passes(self):
        self.assertEqual(checks.run(PACKS / "fintech_v1.json"), [])

    def test_the_shipped_limits_are_the_fixtures_without_a_clock_anchor(self):  # A2309, AGENT-16: no value moved when the clock left
        shipped, before = (json.loads((root / "fintech/limits/trust_limits.json").read_text()) for root in (PACKS, WORK))
        del before["anchor_entities"]
        self.assertEqual(shipped, before)

    def test_the_shipped_pack_binds_the_outcome_of_each_of_its_writes(self):  # A723, A2309
        base, _ = real()
        self.assertEqual(sorted(b["capability_id"] for b in base["outcome_bindings"]), ["fin.cap.place_dispute_hold", "fin.cap.refund_unmatched_charge", "fin.cap.reverse_failed_debit"])

    def test_the_fixture_with_work_items_passes_every_check(self):
        self.assertEqual(checks.run(WORK / "fintech_v1.json"), [])

    def test_conformance_packs_pass(self):
        for path in CONFORMANCE:
            with self.subTest(path.name):
                self.assertEqual(checks.run(path, conformance=True), [])


class GraphPermits(unittest.TestCase):
    """REQ-TRU-005, PERD 23.3 T11: every capability a graph node names has a PERMIT rule in its pack's policy. Trust evaluates the policy for each capability a plan uses, so a node
    whose capability has none could never be planned (NO_PERMITTING_RULE). The expectation is computed here from the pack's own files, not from the check under test."""

    def test_every_graph_capability_of_every_real_pack_has_a_permit(self):
        for path in [PACKS / "fintech_v1.json", *CONFORMANCE]:
            pack = json.loads(path.read_text())
            permitted = {c for r in pack["policy"]["rules"] if r["effect"] == "PERMIT" for c in r["applies_to"]}
            for rel in pack.get("action_graph_files", []):
                graph = json.loads((PACKS / rel).read_text())
                for node in graph["nodes"]:
                    with self.subTest(f"{path.name} {graph['graph_id']}.{node['node_id']}"):
                        self.assertIn(node["capability_id"], permitted)

    def test_a_node_whose_capability_loses_its_permit_is_named(self):
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        graphs = {rel: json.loads((PACKS / rel).read_text()) for rel in pack["action_graph_files"]}
        for rule in pack["policy"]["rules"]:
            if rule["effect"] == "PERMIT" and "fin.cap.lookup_account" in rule["applies_to"]:
                rule["applies_to"] = [c for c in rule["applies_to"] if c != "fin.cap.lookup_account"]
        hits = [m for c, m in checks.check_graph_permits(pack, graphs) if c == "graph"]
        self.assertEqual(len(hits), 1, hits)
        self.assertIn("fin.graph.investigate.lookup_account", hits[0])
        self.assertIn("fin.cap.lookup_account", hits[0])


class BadPacks(unittest.TestCase):
    def test_there_are_enough_fixtures(self):
        self.assertGreaterEqual(len(BAD), 8)  # REQ-CAP-001: 8 crafted invalid descriptors
        covered = {json.loads(p.read_text())["expect_check"] for p in BAD}
        self.assertEqual(covered, {"schema", "references", "capability", "predicate", "graph", "routing", "reasons", "understanding", "roles", "handoff"})

    def test_each_fails_for_its_stated_reason(self):
        for path in BAD:
            fixture = json.loads(path.read_text())
            with self.subTest(path.name):
                pack, graphs = mutant(fixture)
                missing = fixture["expect_check"] == "schema" and fixture["expect_message_contains"] == "does not exist"
                problems = checks.run(WORK / "fintech_v1.json", pack=pack, graphs_override=None if missing else graphs)
                hits = [m for c, m in problems if c == fixture["expect_check"] and fixture["expect_message_contains"] in m]
                self.assertTrue(hits, f"{path.name}: expected [{fixture['expect_check']}] containing {fixture['expect_message_contains']!r}, got {problems}")

    def test_a_fixture_never_passes_the_unpatched_pack(self):
        self.assertEqual(checks.run(WORK / "fintech_v1.json"), [])


class ApproverRoles(unittest.TestCase):
    """A377 (interim, relayed, not yet committed): packcheck refuses ROLE:<role> naming a role outside the A1 set, in a policy rule's
    approver_requirement and in a trust profile's approvals. SELF, MAKER_CHECKER and the four A1 roles pass."""

    def run_with(self, requirement=None, approval=None):
        pack = json.loads((WORK / "fintech_v1.json").read_text())
        graphs = {rel: json.loads((WORK / rel).read_text()) for rel in pack["action_graph_files"]}
        if requirement is not None:
            pack["policy"]["rules"][3]["params"]["approver_requirement"] = requirement
        if approval is not None:
            pack["trust_profiles"][0]["approvals"] = [approval]
        return [m for c, m in checks.run(WORK / "fintech_v1.json", pack=pack, graphs_override=graphs) if c == "roles"]

    def test_the_four_a1_roles_and_the_two_fixed_requirements_pass(self):
        for req in ("SELF", "MAKER_CHECKER", "ROLE:customer", "ROLE:ops", "ROLE:approver", "ROLE:audit"):
            with self.subTest(req):
                self.assertEqual(self.run_with(requirement=req), [])
                self.assertEqual(self.run_with(approval=req), [])

    def test_a_role_outside_a1_is_refused_in_a_rule_and_in_a_profile(self):
        for role in ("supervisor", "ops_manager", "ops_agent", "viewer", "admin", "Approver", "approver2"):
            with self.subTest(role):
                self.assertTrue(any(f"ROLE:{role}" in m for m in self.run_with(requirement=f"ROLE:{role}")))
                self.assertTrue(any(f"ROLE:{role}" in m for m in self.run_with(approval=f"ROLE:{role}")))

    def test_an_empty_role_is_refused(self):
        self.assertTrue(self.run_with(requirement="ROLE:"))


class EdgeConditions(unittest.TestCase):
    """A377 ruling 10: an edge condition is a predicate, null is unconditional. A condition that is not a Boolean predicate, or names an unknown variable, fails."""

    def run_edge(self, condition):
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        graphs = {rel: json.loads((PACKS / rel).read_text()) for rel in pack["action_graph_files"]}
        graphs["fintech/graph/g1_investigate.json"]["edges"][0]["condition"] = condition
        return checks.run(PACKS / "fintech_v1.json", pack=pack, graphs_override=graphs)

    def test_null_is_unconditional_and_a_boolean_predicate_passes(self):
        self.assertEqual(self.run_edge(None), [])
        self.assertEqual(self.run_edge("subject_resource != null"), [])

    def test_a_non_boolean_or_unknown_condition_fails(self):
        for bad in ("subject_resource", "no_such_variable == 1", "== =="):
            with self.subTest(bad):
                self.assertTrue([m for c, m in self.run_edge(bad) if c == "predicate" and "edge[" in m])


class RoutingFuzz(unittest.TestCase):
    """REQ-AG-002: fuzzed routing parameters outside the allowlist are rejected 100% of the time (seeded, so reproducible)."""

    def test_every_outside_queue_is_rejected(self):
        base = json.loads((WORK / "fintech_v1.json").read_text())
        graphs = {rel: json.loads((WORK / rel).read_text()) for rel in base["action_graph_files"]}
        allow = set(base["routing_allowlist"])
        rng = random.Random(20261020)
        alphabet = string.ascii_letters + string.digits + "@:/._- \\"
        seen = 0
        for _ in range(500):
            queue = "".join(rng.choice(alphabet) for _ in range(rng.randint(0, 24)))
            if queue in allow:
                continue
            pack = copy.deepcopy(base)
            pack["policy"]["rules"][2]["params"]["owner_queue"] = queue
            problems = checks.run(WORK / "fintech_v1.json", pack=pack, graphs_override=graphs)
            self.assertTrue(any(c == "routing" for c, _ in problems), repr(queue))
            seen += 1
        self.assertGreater(seen, 400)

    def test_every_allowlisted_queue_is_accepted(self):
        base = json.loads((WORK / "fintech_v1.json").read_text())
        graphs = {rel: json.loads((WORK / rel).read_text()) for rel in base["action_graph_files"]}
        for queue in base["routing_allowlist"]:
            pack = copy.deepcopy(base)
            pack["policy"]["rules"][2]["params"]["owner_queue"] = queue
            self.assertEqual(checks.run(WORK / "fintech_v1.json", pack=pack, graphs_override=graphs), [])


class GraphShape(unittest.TestCase):
    """REQ-AG-001 as amended by DEC-2026-10-31 D9: a graph, never a list of endpoints (PCK-04)."""

    def test_graph_files_are_action_graph_v2(self):
        # A graph that declares no roots is a v1 document; packcheck loads graphs as action-graph.v2.json only.
        import tempfile

        base = json.loads((PACKS / "fintech_v1.json").read_text())
        with tempfile.TemporaryDirectory() as tmp:
            for rel in base["action_graph_files"]:
                doc = json.loads((PACKS / rel).read_text())
                doc.pop("roots", None)
                (Path(tmp) / rel).parent.mkdir(parents=True, exist_ok=True)
                (Path(tmp) / rel).write_text(json.dumps(doc))
            graphs, problems = checks.load_graphs(base, Path(tmp))
        self.assertEqual(graphs, {})
        self.assertEqual(len(problems), len(base["action_graph_files"]))
        self.assertTrue(all(c == "schema" and "'roots' is a required property" in m for c, m in problems), problems)

    def test_connectedness_matches_an_independent_union_find(self):
        # Seeded, so reproducible: random edge sets over the investigation graph's nodes. packcheck reports "not connected"
        # exactly when the undirected graph has more than one component.
        base = json.loads((PACKS / "fintech_v1.json").read_text())
        rel = "fintech/graph/g1_investigate.json"
        real = {r: json.loads((PACKS / r).read_text()) for r in base["action_graph_files"]}
        ids = [n["node_id"] for n in real[rel]["nodes"]]
        rng = random.Random(20261101)
        disconnected = connected = 0
        for _ in range(300):
            edges = []
            for i, child in enumerate(ids):
                for parent in ids[:i]:  # parents before children: never a cycle
                    if rng.random() < 0.18:
                        edges.append({"node_id": child, "depends_on": parent, "condition": None})
            graphs = copy.deepcopy(real)
            graphs[rel]["edges"] = edges
            parent_of = {i: i for i in ids}

            def find(x):
                while parent_of[x] != x:
                    x = parent_of[x]
                return x

            for e in edges:
                parent_of[find(e["node_id"])] = find(e["depends_on"])
            expect = len({find(i) for i in ids}) > 1
            problems = checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs)
            got = any(c == "graph" and "fin.graph.investigate" in m and "not connected" in m for c, m in problems)
            self.assertEqual(got, expect, edges)
            disconnected += expect
            connected += not expect
        self.assertGreater(disconnected, 50)
        self.assertGreater(connected, 20)

    def test_a_single_node_graph_needs_no_edge(self):
        # The complaint graph is one write node: connectedness applies only to graphs with more than one node.
        problems = checks.run(PACKS / "fintech_v1.json")
        self.assertFalse([m for c, m in problems if "fin.graph.complaint" in m], problems)

class TemplateCoverage(unittest.TestCase):
    """REQ-EXP-002 (PCK-02, decision of 3 Nov 2026): a fallback template exists for every outcome x classification, in every locale of the
    pack. One file per locale, packs/<pack>/templates/<locale>.json, keyed <outcome_id>/<classification>. The classifications are the ones
    the pack's reconciliation rules can produce. The real pack is not enforced until EXP-04 delivers its templates; the mechanism is tested
    here on a pack built in a temporary folder, SYNTHETIC text."""

    def pack_dir(self, root: Path, drop=None, extra=None, empty=None, skip_locale=None, broken=None):
        """A copy of the real pack's manifest, recon rules and a complete set of synthetic templates, then one thing wrong."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        (root / "fintech/recon_rules").mkdir(parents=True)
        (root / "fintech/recon_rules/rules.v1.json").write_text((PACKS / "fintech/recon_rules/rules.v1.json").read_text())
        (root / "fintech/templates").mkdir()
        keys = checks.required_template_keys(pack, root) + [k for _, _, k in checks.slot_question_keys(pack)]
        for loc in checks.template_locales(pack):
            if loc == skip_locale:
                continue
            doc = {k: f"SYNTHETIC {loc} {k}" for k in keys}
            if drop and loc == drop[0]:
                del doc[drop[1]]
            if extra and loc == extra[0]:
                doc[extra[1]] = "SYNTHETIC extra"
            if empty and loc == empty[0]:
                doc[empty[1]] = "  "
            text = json.dumps(doc)
            (root / f"fintech/templates/{loc}.json").write_text("{not json" if broken == loc else text)
        return pack

    def test_the_key_set_is_every_outcome_times_every_classification(self):
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        keys = checks.required_template_keys(pack, PACKS)
        outcomes = {o["outcome_id"] for o in pack["outcome_definitions"]}
        classes = {k.split("/", 1)[1] for k in keys}
        self.assertEqual({k.split("/", 1)[0] for k in keys}, outcomes)
        self.assertIn("EXECUTION_OUTCOME_UNKNOWN", classes)  # PERD 22.3
        self.assertIn("INSUFFICIENT_EVIDENCE", classes)  # the fallback rule's classification
        self.assertEqual(len(keys), len(outcomes) * len(classes))
        self.assertEqual(checks.template_locales(pack), ["en-NG", "pcm", "yo", "ha", "ig"])

    def test_a_verdict_variant_of_an_outcome_is_allowed_and_one_of_no_outcome_is_not(self):
        """A1649: a template keyed <outcome_id>/<VERDICT> is allowed for a verdict the outcome declares in its terminal states; a verdict it does not declare is refused. The set is pack data."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        outcome = next(o for o in pack["outcome_definitions"] if o["outcome_id"].endswith("reversed_once"))
        self.assertEqual(outcome["terminal_states"], ["ACHIEVED", "NOT_ACHIEVED"])
        with tempfile.TemporaryDirectory() as tmp:
            self.pack_dir(Path(tmp), extra=("en-NG", outcome["outcome_id"] + "/ACHIEVED"))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
        with tempfile.TemporaryDirectory() as tmp:
            self.pack_dir(Path(tmp), extra=("en-NG", outcome["outcome_id"] + "/COMPENSATED"))
            problems = checks.check_templates(pack, Path(tmp))
            self.assertEqual(len(problems), 1, problems)
            self.assertIn("COMPENSATED", problems[0][1])

    def test_an_explainable_reject_variant_of_an_outcome_of_the_pack_is_allowed_and_one_of_no_outcome_is_not(self):
        """A1650: a template keyed <outcome_id>/REJECT_<REASON> is allowed for an outcome of the pack; the same key for an outcome the pack does not have, or with a lower-case reason, is refused."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        outcome = pack["outcome_definitions"][0]["outcome_id"]
        with tempfile.TemporaryDirectory() as tmp:
            self.pack_dir(Path(tmp), extra=("en-NG", outcome + "/REJECT_SYN_REASON"))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
        for key in ("fin.outcome.nowhere/REJECT_SYN_REASON", outcome + "/REJECT_syn"):
            with tempfile.TemporaryDirectory() as tmp:
                self.pack_dir(Path(tmp), extra=("en-NG", key))
                problems = checks.check_templates(pack, Path(tmp))
                self.assertEqual(len(problems), 1, (key, problems))

    def test_a_state_the_pack_advises_on_may_have_a_text_and_a_state_it_does_not_name_may_not(self):
        """RES-03 (A1974, REQ-RES-003): the fallback text of an unclear state may exist before a reconciliation rule can produce the state. The states are the keys of the pack's own
        `explanation_advice`: allowed, never required, with the parts of the answer."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        outcome = pack["outcome_definitions"][0]["outcome_id"]
        produced = {k.split("/", 1)[1] for k in checks.required_template_keys(pack, PACKS)}
        advised = sorted(set(pack["explanation_advice"]) - produced)
        self.assertIn("EVENT_ORDER_UNCERTAIN", advised)
        for state in advised:
            for key in (f"{outcome}/{state}", f"{outcome}/{state}/advice_do_not"):
                with tempfile.TemporaryDirectory() as tmp:
                    self.pack_dir(Path(tmp), extra=("en-NG", key))
                    self.assertEqual(checks.check_templates(pack, Path(tmp)), [], key)
                    unadvised = {k: v for k, v in pack.items() if k != "explanation_advice"}
                    self.assertEqual(len(checks.check_templates(unadvised, Path(tmp))), 1, key)
        with tempfile.TemporaryDirectory() as tmp:  # allowed is not required: a pack without the texts is not refused for them
            self.pack_dir(Path(tmp))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
        for key in (f"{outcome}/SYN_STATE", f"fin.outcome.nowhere/{advised[0]}", f"{outcome}/{advised[0]}/syn_part"):
            with tempfile.TemporaryDirectory() as tmp:
                self.pack_dir(Path(tmp), extra=("en-NG", key))
                self.assertEqual(len(checks.check_templates(pack, Path(tmp))), 1, key)

    def test_the_options_and_attribute_questions_the_pack_names_may_have_a_text(self):
        """AMB-02, AMB-03 (A1971; INV-14): the core asks a person to choose with the text of `disambiguation.options_key` and by an attribute with that of `attribute_order[].question_key`. Exactly
        the keys the pack names are allowed, in every locale, and none is required: a question with no text is handed off."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        named = {n["disambiguation"]["options_key"] for n in pack["intent_nodes"] if "options_key" in n.get("disambiguation", {})}
        named |= {a["question_key"] for n in pack["intent_nodes"] for a in n.get("disambiguation", {}).get("attribute_order", [])}
        self.assertEqual(len(named), 6)
        with tempfile.TemporaryDirectory() as tmp:  # allowed is not required
            self.pack_dir(Path(tmp))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
        silent = json.loads(json.dumps(pack))
        for node in silent["intent_nodes"]:
            for member in ("options_key", "attribute_order"):
                node.get("disambiguation", {}).pop(member, None)
        for key in sorted(named):
            for loc in ("en-NG", "yo"):
                with self.subTest(key=key, locale=loc), tempfile.TemporaryDirectory() as tmp:
                    self.pack_dir(Path(tmp), extra=(loc, key))
                    self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
                    self.assertEqual(len(checks.check_templates(silent, Path(tmp))), 1)  # the pack names it, or it is refused
            with self.subTest(key=key, text="empty"), tempfile.TemporaryDirectory() as tmp:
                self.pack_dir(Path(tmp), empty=("en-NG", key))
                self.assertEqual(checks.check_templates(pack, Path(tmp)), [("templates", f"en-NG: the template for {key} is empty")])
            for wrong in (f"{key}/found", f"{key}_syn", key.upper()):  # a question has no parts, and a near miss is not the key
                with self.subTest(wrong), tempfile.TemporaryDirectory() as tmp:
                    self.pack_dir(Path(tmp), extra=("en-NG", wrong))
                    self.assertEqual(len(checks.check_templates(pack, Path(tmp))), 1)

    def test_a_node_with_no_outcome_may_have_a_decline_text(self):
        """UND-07 (US-10, PUS-03, A1650): a request refused at a node that has no outcome has nowhere to key its decline text, so the node's own id is the key's first part. A node with an
        outcome keeps the outcome's key, so one refusal never has two texts."""
        pack = json.loads((PACKS / "fintech_v1.json").read_text())
        bare = [n["node_id"] for n in pack["intent_nodes"] if not n["outcome_definitions"]]
        bound = [n["node_id"] for n in pack["intent_nodes"] if n["outcome_definitions"]]
        self.assertTrue(bare and bound)
        decline = f"{bare[0]}/REJECT_SYN_REASON"
        with tempfile.TemporaryDirectory() as tmp:
            self.pack_dir(Path(tmp), extra=("en-NG", decline))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
            path = Path(tmp) / "fintech/templates/en-NG.json"
            path.write_text(json.dumps(json.loads(path.read_text()) | {f"{decline}/advice_do": "SYNTHETIC alternative"}))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
        for key in (f"{decline}/advice_do",  # a part with no summary beside it, as for an outcome's own refusal
                    f"{bound[0]}/REJECT_SYN_REASON", f"{bare[0]}/SYN_REASON", f"{bare[0]}/REJECT_syn", f"{bare[0]}/EVENT_ORDER_UNCERTAIN"):
            with tempfile.TemporaryDirectory() as tmp:
                self.pack_dir(Path(tmp), extra=("en-NG", key))
                self.assertEqual(len(checks.check_templates(pack, Path(tmp))), 1, key)

    def test_a_complete_set_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])

    def test_a_missing_key_fails_and_names_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            keys = checks.required_template_keys(json.loads((PACKS / "fintech_v1.json").read_text()), PACKS)
            victim = sorted(keys)[3]
            pack = self.pack_dir(Path(tmp), drop=("yo", victim))
            problems = checks.check_templates(pack, Path(tmp))
            self.assertEqual(len(problems), 1, problems)
            self.assertEqual(problems[0][0], "templates")
            self.assertIn(victim, problems[0][1])
            self.assertIn("yo", problems[0][1])

    def test_a_missing_slot_question_text_fails_and_names_it_and_its_locale(self):
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp), drop=("pcm", "fin.clarify.when"))
            problems = checks.check_templates(pack, Path(tmp))
            self.assertEqual(len(problems), 1, problems)
            self.assertIn("fin.clarify.when", problems[0][1])
            self.assertIn("pcm", problems[0][1])

    def test_a_key_with_no_slash_that_no_slot_declares_is_refused_and_a_blank_question_text_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp), extra=("en-NG", "fin.clarify.nobody_asks"), empty=("ha", "fin.clarify.when"))
            joined = " | ".join(m for _, m in checks.check_templates(pack, Path(tmp)))
            self.assertIn("fin.clarify.nobody_asks", joined)
            self.assertIn("the template for fin.clarify.when is empty", joined)

    def test_a_template_for_a_part_of_the_answer_is_allowed_and_checked_like_the_summary(self):
        # A271: <outcome_id>/<classification>/<part> for a part of the closed list. A part is optional for now; when present it must be non-empty text, and a part name that is not
        # on the list, a part of a key the pack does not have, and a deeper path each fail. SYNTHETIC text.
        with tempfile.TemporaryDirectory() as tmp:
            keys = sorted(checks.required_template_keys(json.loads((PACKS / "fintech_v1.json").read_text()), PACKS))
            good = f"{keys[0]}/found"
            pack = self.pack_dir(Path(tmp), extra=("en-NG", good))
            self.assertEqual(checks.check_templates(pack, Path(tmp)), [])
            self.assertEqual(checks.TEMPLATE_PARTS, ("found", "not_known_what", "not_known_why", "advice_do", "advice_do_not", "next_what", "next_when"))
        for bad in (f"{keys[0]}/nope", f"{keys[0]}/summary", f"{keys[0]}/found/found", "fin.outcome.nope/SUCCESS_CONFIRMED/found", f"{keys[0]}/FOUND"):
            with tempfile.TemporaryDirectory() as tmp:
                pack = self.pack_dir(Path(tmp), extra=("en-NG", bad))
                problems = checks.check_templates(pack, Path(tmp))
                self.assertTrue(any(bad in m for _, m in problems), (bad, problems))
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp), empty=("en-NG", good))
            problems = checks.check_templates(pack, Path(tmp))
            self.assertTrue(any(good in m and "empty" in m for _, m in problems), problems)

    def test_a_missing_locale_file_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp), skip_locale="ig")
            problems = checks.check_templates(pack, Path(tmp))
            self.assertTrue(any("ig.json" in m and "missing" in m for _, m in problems), problems)

    def test_an_empty_text_an_unknown_key_and_broken_json_fail(self):
        with tempfile.TemporaryDirectory() as tmp:
            pack = self.pack_dir(Path(tmp), extra=("ha", "fin.outcome.nope/SUCCESS_CONFIRMED"), empty=("pcm", "x"), broken="en-NG")
            keys = sorted(checks.required_template_keys(pack, Path(tmp)))
            (Path(tmp) / "fintech/templates/pcm.json").write_text(json.dumps({keys[0]: " ", **{k: "SYNTHETIC" for k in keys[1:]}}))
            joined = " | ".join(m for _, m in checks.check_templates(pack, Path(tmp)))
            self.assertIn("not valid JSON", joined)
            self.assertIn("fin.outcome.nope/SUCCESS_CONFIRMED", joined)
            self.assertIn("empty", joined)

    def test_the_real_pack_reports_its_coverage_without_failing_the_default_run(self):
        self.assertEqual(checks.run(PACKS / "fintech_v1.json"), [])
        enforced = checks.run(PACKS / "fintech_v1.json", templates="enforce")
        self.assertTrue(enforced and all(c == "templates" for c, _ in enforced), enforced[:2])


class SlotQuestions(unittest.TestCase):
    """A757 (interim; AMB-04; A563, A582): a slot may name `question_key`, the pack template (plain language, a key of every locale file) of the SLOT-mode clarification that asks the customer for
    its value when it is missing. The core never writes a key in code (INV-14). One key per slot, never shared with `options_key` or an attribute question, never on a slot that is resolved by a
    candidate search (nothing to ask there), and a text for it in every locale (checked with the templates). SYNTHETIC."""

    def problems(self, mutate):
        base, graphs = real()
        mutate(base)
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "slot_questions"]

    @staticmethod
    def slot(pack, name, node=0):
        return next(s for s in pack["intent_nodes"][node]["slots"] if s["name"] == name)

    def test_the_real_pack_asks_for_the_amount_the_other_party_and_the_time_and_nothing_else(self):
        base, _ = real()
        # A1393: the three write nodes carry the investigate node's `when` slot and disambiguation exactly, so they ask the same questions by the same keys. A1971: each missing part has its question.
        self.assertEqual(checks.slot_question_keys(base), [(n, slot, f"fin.clarify.{slot}") for n in (
            "fin.payments.exception.investigate", "fin.payments.failed_debit.reverse", "fin.payments.unmatched_charge.refund", "fin.payments.disputed_transaction.hold") for slot in ("amount", "counterparty", "when")])
        self.assertEqual(self.problems(lambda d: None), [])

    def test_the_english_text_is_plain_language_with_no_digit_no_placeholder_and_one_question(self):
        text = json.loads((PACKS / "fintech/templates/en-NG.json").read_text())["fin.clarify.when"]
        self.assertTrue(text.strip().endswith("?") and text.count("?") == 1, text)
        self.assertFalse(any(ch.isdigit() or ch in "{}" for ch in text), text)
        self.assertLessEqual(len(text), 120)

    def test_a_question_key_on_a_candidate_search_slot_is_refused(self):
        found = self.problems(lambda d: self.slot(d, "subject_resource").__setitem__("question_key", "fin.clarify.which"))
        self.assertTrue(any("subject_resource" in m and "candidate" in m for m in found), found)

    def test_two_slots_may_not_share_a_key(self):
        found = self.problems(lambda d: self.slot(d, "amount").__setitem__("question_key", "fin.clarify.when"))
        self.assertTrue(any("fin.clarify.when" in m and "twice" in m for m in found), found)

    def test_two_nodes_may_not_share_an_options_or_attribute_key_unless_their_disambiguation_is_identical(self):
        # Codex P2 on noema#1045: the single-use rule is the pack's, not one node's; check_disambiguation only looks inside a node. A1393: a node whose disambiguation object is an identical copy asks
        # the same questions, so the key it shares is one question; a copy that differs anywhere while it keeps the key is two questions under one template and is refused.
        base, _ = real()
        original = next(n for n in base["intent_nodes"] if n["node_id"] == "fin.payments.exception.investigate")
        for taken in (original["disambiguation"]["options_key"], original["disambiguation"]["attribute_order"][0]["question_key"]):
            twin = json.loads(json.dumps(original))
            twin["node_id"] = "fin.synthetic.second_node"
            twin["slots"] = [s for s in twin["slots"] if s["name"] == "subject_resource"]
            pack = json.loads(json.dumps(base))
            pack["intent_nodes"].append(twin)
            self.assertEqual([m for _, m in checks.check_slot_questions(pack)], [], "an identical copy is one question")
            twin["disambiguation"]["max_candidates_before_escalate"] += 1
            found = [m for _, m in checks.check_slot_questions(pack)]
            self.assertTrue(any(taken in m and "twice" in m for m in found), (taken, found))

    def test_a_slot_key_may_not_be_the_options_key_or_an_attribute_question(self):
        base, _ = real()
        disambiguation = next(n for n in base["intent_nodes"] if n.get("disambiguation"))["disambiguation"]
        for taken in (disambiguation["options_key"], disambiguation["attribute_order"][0]["question_key"]):
            found = self.problems(lambda d, taken=taken: self.slot(d, "amount").__setitem__("question_key", taken))
            self.assertTrue(any(taken in m for m in found), (taken, found))

    def test_a_key_that_is_not_a_template_id_is_refused_by_the_contract_before_the_pack_check(self):
        base, graphs = real()
        for bad in ("", "When did you send it", "fin", "Fin.clarify.when"):
            self.slot(base, "when")["question_key"] = bad
            self.assertTrue(checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs), f"{bad!r} is accepted")


class ReadCapability(unittest.TestCase):
    """CAP-01 (A1949; REQ-CAP-003; INV-14): an evidence source may name the read capability whose circuit guards its reads, so that no setting names a capability. SYNTHETIC."""

    def problems(self, edit):
        pack, _ = real()
        edit(pack, {c["capability_id"]: c for c in pack["capabilities"]})
        return checks.check_read_capabilities(pack)

    def refused(self, edit, words):
        found = self.problems(edit)
        self.assertEqual(len(found), 1, found)  # one problem for the source, and it names the source
        self.assertEqual(found[0][0], "read_capability")
        for word in ("syn.src.first", words):
            self.assertIn(word, found[0][1])

    @staticmethod
    def name(pack, capability, source=0):
        pack["evidence_sources"][source].update(source_id=("syn.src.first", "syn.src.second")[source], read_capability=capability)

    READ = "fin.cap.lookup_transaction"

    def test_a_source_that_names_none_is_allowed(self):
        self.assertEqual(self.problems(lambda pack, caps: [s.pop("read_capability", None) for s in pack["evidence_sources"]]), [])

    def test_a_read_capability_is_allowed_and_two_sources_may_share_it(self):
        def edit(pack, caps):
            self.name(pack, self.READ)
            self.name(pack, self.READ, 1)
        self.assertEqual(self.problems(edit), [])

    def test_a_capability_the_pack_does_not_declare_is_refused(self):
        self.refused(lambda pack, caps: self.name(pack, "syn.cap.made_up"), "does not declare")

    def test_a_prohibited_capability_is_refused(self):
        def edit(pack, caps):
            caps[self.READ]["prohibited"] = True
            self.name(pack, self.READ)
        self.refused(edit, "prohibited")

    def test_a_capability_with_a_side_effect_is_refused(self):
        writes = next(c["capability_id"] for c in real()[0]["capabilities"] if c["side_effect_class"] != "NONE" and not c["prohibited"])
        self.refused(lambda pack, caps: self.name(pack, writes), "side effect")

    def test_a_capability_with_no_circuit_breaker_is_refused(self):
        def edit(pack, caps):
            caps[self.READ]["limits"].pop("circuit_breaker")
            self.name(pack, self.READ)
        self.refused(edit, "circuit_breaker")

    def test_each_bad_source_has_its_own_problem_and_a_capability_with_two_faults_has_one(self):
        def edit(pack, caps):
            self.name(pack, "fin.cap.transfer_funds")  # prohibited, and it has a side effect
            self.name(pack, "syn.cap.made_up", 1)
        found = self.problems(edit)
        self.assertEqual(len(found), 2, found)
        self.assertIn("syn.src.second", found[1][1])

    def test_the_whole_run_makes_the_check(self):
        for capability, expected in ((self.READ, 0), ("fin.cap.made_up", 1)):
            pack, graphs = real()
            pack["evidence_sources"][0]["read_capability"] = capability
            found = checks.run(PACKS / "fintech_v1.json", pack=pack, graphs_override=graphs)
            self.assertEqual([k for k, _ in found], ["read_capability"] * expected, found)


class SubjectSlot(unittest.TestCase):
    """A520 (interim, DEBT-54). The subject of an intent is a pack-declared slot of its node: `subject_slot` names a slot of the SAME node that is a Resource slot. The core reads the name
    from the pack and never writes it in code (INV-14). A node with no Resource slot declares none."""

    def problems(self, node_index, value):
        base, graphs = real()
        base["intent_nodes"][node_index]["subject_slot"] = value
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "subject"]

    def test_the_investigate_node_declares_its_subject_and_a_node_without_a_resource_slot_declares_none(self):
        base, _ = real()
        declared = {n["node_id"]: n.get("subject_slot") for n in base["intent_nodes"]}
        self.assertEqual(declared["fin.payments.exception.investigate"], "subject_resource")
        self.assertEqual([k for k, v in declared.items() if v], ["fin.payments.exception.investigate", "fin.payments.failed_debit.reverse", "fin.payments.unmatched_charge.refund", "fin.payments.disputed_transaction.hold"])  # GW1 adds the three governed-write nodes
        for n in base["intent_nodes"]:
            if n["node_id"] in declared and declared[n["node_id"]]:
                slot = next(s for s in n["slots"] if s["name"] == declared[n["node_id"]])
                self.assertEqual(slot["type"], "Resource")

    def test_the_real_pack_passes(self):
        base, graphs = real()
        self.assertEqual(checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs), [])

    def test_a_subject_slot_that_is_not_a_slot_of_its_node_is_refused(self):
        self.assertTrue(self.problems(0, "no_such_slot"))
        base, graphs = real()
        for bad in ("SUBJECT_RESOURCE", "", "fin.transaction"):  # not a slot name at all: the contract's pattern refuses it before the pack check runs
            base["intent_nodes"][0]["subject_slot"] = bad
            self.assertTrue(checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs), f"{bad!r} is accepted")

    def test_a_subject_slot_that_is_not_a_resource_slot_is_refused(self):
        for bad in ("amount", "counterparty", "when", "question_type", "requested_remedy"):
            found = self.problems(0, bad)
            self.assertTrue(found, f"{bad!r} is accepted")
            self.assertTrue(any("Resource" in m for m in found), found)

    def test_a_node_with_no_slot_cannot_declare_a_subject(self):
        self.assertTrue(self.problems(1, "subject_resource"))

    def test_a_subject_slot_that_is_not_a_string_is_refused_by_the_schema(self):
        base, graphs = real()
        for bad in (None, 7, ["subject_resource"], {"a": 1}, True):
            base["intent_nodes"][0]["subject_slot"] = bad
            found = checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs)
            self.assertTrue(found, f"{bad!r} is accepted")


class TelExecutableException(unittest.TestCase):
    """TST-07, SoT 15.4 (v1.13): the telecom conformance pack carries one executable capability, tel.cap.recredit_bundle, and nothing wider is allowed."""

    def write(self, **change):
        cap = {"capability_id": "tel.cap.recredit_bundle", "prohibited": False, "risk_class": "R2_non_monetary_write", "consequence_profile": {"financial": "NONE"}}
        cap.update(change)
        return cap

    def problems(self, pack_id, *caps):
        return checks.check_conformance({"pack_id": pack_id, "intent_nodes": [], "trust_profiles": [1], "outcome_definitions": [1], "capabilities": list(caps)})

    def test_the_one_capability_is_allowed_in_the_tel_pack(self):
        self.assertEqual(self.problems("tel", self.write()), [])

    def test_everything_else_is_still_refused(self):
        for name, pack_id, caps in (
                ("another pack", "ins", [self.write()]),
                ("another capability", "tel", [self.write(capability_id="tel.cap.refund_bundle")]),
                ("twice", "tel", [self.write(), self.write()]),
                ("a monetary class", "tel", [self.write(risk_class="R4_monetary_write")]),
                ("a financial consequence", "tel", [self.write(consequence_profile={"financial": "LOW"})]),
                ("no consequence profile", "tel", [self.write(consequence_profile={})])):
            with self.subTest(name):
                self.assertTrue(self.problems(pack_id, *caps))


if __name__ == "__main__":
    unittest.main()


WRITE_WHEN = "question_type == 'ESCALATION_REQUEST' or requested_remedy != null"
G2 = "fintech/graph/g2_escalate.json"


def real(root=PACKS):
    base = json.loads((root / "fintech_v1.json").read_text())
    return base, {rel: json.loads((root / rel).read_text()) for rel in base["action_graph_files"]}


class WriteWhen(unittest.TestCase):
    """A364 (interim, relayed, not yet committed). `write_when` is a member of the intent NODE: a predicate over the node's slots (an absent slot is null) that says the intent
    needs write evaluation. It parses, is Boolean and uses only the node's slot names."""

    def check(self, text):
        base, graphs = real()
        base["intent_nodes"][0]["write_when"] = text
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "predicate" and "write_when" in m]

    def test_the_investigate_node_says_when_it_needs_a_write(self):
        base, _ = real()
        nodes = {n["node_id"]: n.get("write_when") for n in base["intent_nodes"]}
        self.assertEqual(nodes["fin.payments.exception.investigate"], WRITE_WHEN)
        # GW1 (A1320): the three governed-write intents say when they write, beside the investigate node.
        self.assertEqual([k for k, v in nodes.items() if v], ["fin.payments.exception.investigate", "fin.payments.failed_debit.reverse", "fin.payments.unmatched_charge.refund",
                                                              "fin.payments.disputed_transaction.hold"])
        self.assertFalse(any({"may_write", "write_when"} & set(s) for s in base["evidence_sources"]))
        self.assertFalse(any("produced_by" in d for d in base["evidence_descriptors"]))

    def test_the_predicate_uses_the_packs_own_grammar_and_the_nodes_slots_only(self):
        for text, ok in ((WRITE_WHEN, True), ("true", True), ("requested_remedy == null and amount == null", True), ("not (when != null)", True),
                         ("undeclared_slot == null", False), ("question_type ==", False), ("1 + 1", False), ("question_type", False),
                         ("question_type == 'NOT_A_QUESTION'", False), ("case_id != null", False), ("subject_resource.status == 'RESOLVED'", False)):
            problems = self.check(text)
            self.assertEqual(not problems, ok, f"{text!r}: {problems}")


class GraphParams(unittest.TestCase):
    """A369 (interim, relayed, not yet committed). The escalation graph's params, and what packcheck holds them to: every required input of the capability is covered, no extra
    param, a name once per node, slots and map keys of the intent node, map values in `case_reasons`, facts declared, policy params carried by a PERMIT rule."""

    def test_the_real_escalation_graph_declares_the_specified_params(self):
        base, graphs = real(WORK)
        nodes = {n["node_id"]: {p["name"]: {k: v for k, v in p.items() if k != "name"} for p in n.get("params", [])} for n in graphs[G2]["nodes"]}
        self.assertEqual(nodes["create_escalation_case"].keys(), {"transaction_ref", "reason_code", "created_by_intent", "epoch"})  # A1303: the last two are the admitted intent's own facts
        self.assertEqual(nodes["create_escalation_case"]["created_by_intent"], {"fact": "intent_id"})
        self.assertEqual(nodes["create_escalation_case"]["epoch"], {"fact": "logical_resolution_epoch"})
        self.assertEqual(nodes["create_escalation_case"]["transaction_ref"], {"slot": "subject_resource"})
        m = nodes["create_escalation_case"]["reason_code"]["map"]
        self.assertEqual(m["from"], "question_type")
        vocab = next(s for s in base["intent_nodes"][0]["slots"] if s["name"] == "question_type")["vocabulary"]
        self.assertEqual(set(m["values"]), set(vocab))
        self.assertLessEqual(set(m["values"].values()), {c["code"] for c in base["case_reasons"]})
        # A1314: the follow-up steps carry the case's reason code, the same map as the create's byte for byte; it builds the write's key and is never sent to the target
        reason = nodes["create_escalation_case"]["reason_code"]
        self.assertEqual(nodes["record_investigation_evidence"], {"case_id": {"fact": "case_id"}, "reason_code": reason, "payload": {"evidence_packet": True}})
        self.assertEqual(nodes["route_to_internal_owner"], {"case_id": {"fact": "case_id"}, "reason_code": reason, "owner_queue": {"policy_param": "owner_queue"}})

    def test_case_reasons_are_unique_codes(self):
        base, graphs = real(WORK)
        base["case_reasons"].append(dict(base["case_reasons"][0]))
        hits = [m for c, m in checks.run(WORK / "fintech_v1.json", pack=base, graphs_override=graphs) if "case_reasons" in m]
        self.assertTrue(hits)

    def test_a_param_name_is_declared_once_per_node(self):
        base, graphs = real(WORK)
        graphs[G2]["nodes"][0]["params"].append({"name": "transaction_ref", "const": "x"})
        hits = [m for c, m in checks.run(WORK / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "graph" and "declares param" in m]
        self.assertEqual(len(hits), 1, hits)

    def test_an_optional_input_may_be_given_and_a_node_without_params_declares_none(self):
        base, graphs = real(WORK)
        graphs[G2]["nodes"][0]["params"].append({"name": "priority", "const": "NORMAL"})
        self.assertEqual(checks.run(WORK / "fintech_v1.json", pack=base, graphs_override=graphs), [])
        self.assertNotIn("params", next(n for g in graphs.values() for n in g["nodes"] if n["capability_id"] == "fin.cap.log_complaint_reference"))


class ClarificationTimes(unittest.TestCase):
    """A808 (interim; AMB-05, REQ-AMB-006, AGENT-16): packcheck refuses a pack whose three clarification times are not in the order options expiry < dormancy < expiry, and one whose
    expiry is above 259200000 ms (72 hours). The values themselves are the pack's (A803); only the order and the ceiling of the expiry are checked."""

    LIMITS = PACKS / "fintech/limits/trust_limits.json"

    def setUp(self):
        self.limits = json.loads(self.LIMITS.read_text())

    def run_check(self, mutate=None):
        limits = copy.deepcopy(self.limits)
        if mutate:
            mutate(limits)
        fn = getattr(checks, "check_clarification_times", None)
        if fn is None:
            self.fail("tools/packcheck/checks.py has no check_clarification_times(limits) (A808)")
        return fn(limits)

    def fails(self, mutate, fragment):
        problems = self.run_check(mutate)
        self.assertTrue(problems, "expected a clarification_times problem, got none")
        self.assertTrue(all(c == "clarification_times" for c, _ in problems), problems)
        self.assertIn(fragment, " | ".join(m for _, m in problems))

    def test_the_real_times_pass_and_the_real_run_covers_them(self):
        self.assertEqual(self.run_check(), [])
        self.assertEqual(checks.run(PACKS / "fintech_v1.json"), [])

    def test_any_order_but_options_then_dormancy_then_expiry_is_refused(self):
        o, d, e = "clarification_options_expiry_ms", "clarification_dormancy_ms", "clarification_expiry_ms"

        def setv(a, b, c):
            return lambda lim: lim.update({o: a, d: b, e: c})

        self.fails(setv(1800000, 1800000, 259200000), "clarification_options_expiry_ms is not below")  # equal to dormancy
        self.fails(setv(2000000, 1800000, 259200000), "clarification_options_expiry_ms is not below")  # above dormancy
        self.fails(setv(600000, 259200000, 259200000), "clarification_dormancy_ms is not below")  # dormancy equal to expiry
        self.fails(setv(600000, 300000000, 259200000), "clarification_dormancy_ms is not below")  # dormancy above expiry (also above the ceiling)
        self.fails(setv(259200000, 600000, 1800000), "clarification_options_expiry_ms is not below")  # reversed

    def test_an_expiry_above_72_hours_is_refused_and_72_hours_is_allowed(self):
        self.fails(lambda lim: lim.update({"clarification_expiry_ms": 259200001}), "259200000")
        self.assertEqual(self.run_check(lambda lim: lim.update({"clarification_expiry_ms": 259200000})), [])

    def test_a_missing_member_is_left_to_the_schema_and_is_not_a_second_message(self):
        self.assertEqual(self.run_check(lambda lim: lim.pop("clarification_dormancy_ms")), [])


class TrustRouting(unittest.TestCase):
    """A544 (interim; REQ-RES-002, REQ-TRU-006, PERD v1.23 sections 23.1, 23.3, 23.5): the routing members of the pack's trust-limits document (the escalation reason of a
    classification, the capabilities a freeze allows, the reason of a clock phase, the entity a clock's anchor event is read from) name only what the pack itself declares. No value is
    invented (AGENT-16): the values the PERD states are in the file, every other one is absent, and absent means no route, which is UNKNOWN, and nothing allowed under a freeze."""

    LIMITS = WORK / "fintech/limits/trust_limits.json"

    def setUp(self):
        self.pack = json.loads((WORK / "fintech_v1.json").read_text())
        self.limits = json.loads(self.LIMITS.read_text())

    def run_check(self, mutate=None):
        limits = copy.deepcopy(self.limits)
        if mutate:
            mutate(limits)
        fn = getattr(checks, "check_trust_routing", None)
        if fn is None:
            self.fail("tools/packcheck/checks.py has no check_trust_routing(pack, limits) (A544)")
        return fn(self.pack, limits)

    def fails(self, mutate, fragment):
        problems = self.run_check(mutate)
        self.assertTrue(problems, "expected a trust_routing problem, got none")
        self.assertTrue(all(c == "trust_routing" for c, _ in problems), problems)
        self.assertIn(fragment, " | ".join(m for _, m in problems))

    def test_the_real_limits_pass_and_the_real_run_covers_them(self):
        self.assertEqual(self.run_check(), [])
        self.assertEqual(checks.run(WORK / "fintech_v1.json"), [])

    def test_the_limits_document_is_trust_limits_v3_and_a_v1_or_v2_document_is_refused(self):
        """A596 and A803 (interim): trust-limits is v3 and there is no compatibility path: the pack's file says 3.0 and packcheck refuses a v1 or a v2 file."""
        self.assertEqual(self.limits["schema_version"], "3.0")
        self.fails(lambda d: d.__setitem__("schema_version", "1.0"), "schema_version")
        self.fails(lambda d: d.__setitem__("schema_version", "2.0"), "schema_version")
        self.fails(lambda d: d.pop("schema_version"), "schema_version")

    def test_the_freeze_allows_only_the_steps_of_the_packs_own_handoff(self):
        """INV-20 as written (A2119): on a frozen target only the pack's handoff steps go on. This pack's handoff has no step, so it lists nothing, and an empty list is not a way to say it (A1373 D4)."""
        self.assertEqual(self.pack["handoff"]["steps"], [])
        self.assertNotIn("allowed_under_freeze", self.limits)

    def test_a_freeze_capability_that_is_no_step_of_the_handoff_fails(self):
        """A2119. The binding alone is not enough: this pack binds two of the three to APPEND_EVIDENCE and LOG_REFERENCE, and hands over with neither."""
        for cap in ("fin.cap.create_escalation_case", "fin.cap.record_investigation_evidence", "fin.cap.route_to_internal_owner", "fin.cap.log_complaint_reference", "fin.cap.lookup_transaction"):
            self.fails(lambda l, c=cap: l.__setitem__("allowed_under_freeze", [c]), "is not a step of the pack's handoff")

    def test_a_step_of_the_handoff_may_go_on_under_a_freeze(self):
        self.pack["handoff"]["steps"] = [{"capability_id": "fin.cap.record_investigation_evidence"}]
        self.assertEqual(self.run_check(lambda l: l.__setitem__("allowed_under_freeze", ["fin.cap.record_investigation_evidence"])), [])
        self.fails(lambda l: l.__setitem__("allowed_under_freeze", ["fin.cap.record_investigation_evidence", "fin.cap.create_escalation_case"]), "create_escalation_case")

    def test_a_pack_with_no_handoff_allows_nothing_under_a_freeze(self):
        del self.pack["handoff"]
        self.fails(lambda l: l.__setitem__("allowed_under_freeze", ["fin.cap.record_investigation_evidence"]), "is not a step of the pack's handoff")

    def test_only_the_two_classifications_the_perd_routes_have_an_escalation_reason(self):
        """PERD 23.3 T10: ESCALATE on contradiction or unknown outcome, per pack mapping (the examples of 23.1 are the two catalogue codes)."""
        got = {r["classification"]: r["reason_code"] for r in self.limits["escalation_reasons"]}
        self.assertEqual(got, {"CONTRADICTORY_STATE": "fin.reason.contradictory_state", "EXECUTION_OUTCOME_UNKNOWN": "fin.reason.execution_outcome_unknown"})

    def test_no_clock_phase_is_routed_because_the_perd_does_not_say_which(self):
        """PERD 23.5 gives the phases and 23.3 says T12 'may escalate per policy'; no phase is named as an escalation. A phase not routed routes nowhere (OPEN, safest default)."""
        self.assertNotIn("phase_routes", self.limits)

    def test_the_anchor_is_the_one_the_pack_clock_declares(self):
        """A438 (interim): the clock anchor is complaint_ref.effective_at. The event is the one the pack's clock names."""
        self.assertEqual(self.limits["anchor_entities"], [{"event": "complaint_logged", "entity": "complaint_ref", "field": "effective_at"}])
        self.assertEqual({c["anchor_event"] for c in self.pack["clocks"]}, {"complaint_logged"})

    def test_an_escalation_reason_outside_the_catalogue_fails(self):
        self.fails(lambda l: l["escalation_reasons"][0].__setitem__("reason_code", "fin.reason.made_up"), "made_up")

    def test_an_escalation_reason_the_pack_produces_for_a_clock_fails(self):
        self.fails(lambda l: l["escalation_reasons"][0].__setitem__("reason_code", "fin.reason.sla_breached"), "STATE_MAPPING")

    def test_a_classification_routed_twice_fails(self):
        self.fails(lambda l: l["escalation_reasons"].append(dict(l["escalation_reasons"][0])), "twice")

    def test_a_freeze_capability_the_pack_does_not_declare_fails(self):
        self.fails(lambda l: l.__setitem__("allowed_under_freeze", ["fin.cap.made_up"]), "made_up")

    def test_a_prohibited_capability_allowed_under_a_freeze_fails(self):
        self.fails(lambda l: l.__setitem__("allowed_under_freeze", ["fin.cap.transfer_funds"]), "prohibited")

    def test_a_phase_route_must_be_a_clock_mapping_reason_and_a_phase_routed_once(self):
        self.fails(lambda l: l.__setitem__("phase_routes", [{"phase": "BREACHED", "reason_code": "fin.reason.contradictory_state"}]), "CLOCK_MAPPING")
        self.fails(lambda l: l.__setitem__("phase_routes", [{"phase": "BREACHED", "reason_code": "fin.reason.sla_breached"}] * 2), "twice")

    def test_an_anchor_event_no_pack_clock_names_fails(self):
        self.fails(lambda l: l["anchor_entities"][0].__setitem__("event", "case_opened"), "case_opened")

    def test_an_anchor_entity_the_pack_has_no_descriptor_for_fails(self):
        self.fails(lambda l: l["anchor_entities"][0].__setitem__("entity", "made_up"), "made_up")

    def test_the_confirmation_ttl_ceiling_is_the_perd_ten_minutes(self):
        """A561 (interim; PERD v1.23 section 67, the provisional defaults, row 'Grants and confirmations': 'confirmation TTL 10 min', adopted DEC-2026-10-17, OD-P-31): 600000 ms."""
        self.assertEqual(self.limits["confirmation_ttl_ceiling_ms"], 600000)
        self.assertEqual(self.run_check(), [])

    def test_an_anchor_field_the_entity_does_not_declare_fails(self):
        """A575 (interim): `anchor_entities[].field` must be a field the entity's evidence descriptor declares."""
        self.fails(lambda l: l["anchor_entities"][0].__setitem__("field", "made_up_field"), "made_up_field")

    def test_an_anchor_field_that_is_not_a_timestamp_fails(self):
        """A575 (interim): the field a clock's anchor is read from is a Timestamp; `epoch` of complaint_ref is an Integer, `subject` a Reference."""
        for field in ("epoch", "subject"):
            with self.subTest(field):
                self.fails(lambda l, f=field: l["anchor_entities"][0].__setitem__("field", f), "Timestamp")

    def test_the_real_anchor_field_is_a_declared_timestamp(self):
        entity = next(d for d in self.pack["evidence_descriptors"] if d["entity"] == self.limits["anchor_entities"][0]["entity"])
        self.assertEqual(entity["fields"][self.limits["anchor_entities"][0]["field"]]["type"], "Timestamp")

    def test_a_document_of_another_pack_fails(self):
        self.fails(lambda l: l.__setitem__("pack_id", "xyz"), "pack_id")

class ShippedLimitsSchema(unittest.TestCase):
    """A609 (interim; AGENT-15, AGENT-16): packcheck validates the SHIPPED limits file (packs/fintech/limits/trust_limits.json) against the trust-limits.v3 JSON Schema itself, not
    only against the hand-written routing rules. A file missing the ceiling, a v1-shaped file and a file with an unknown member each make packcheck fail."""

    LIMITS = PACKS / "fintech/limits/trust_limits.json"

    def setUp(self):
        self.limits = json.loads(self.LIMITS.read_text())

    def schema_problems(self, mutate=None):
        doc = copy.deepcopy(self.limits)
        if mutate:
            mutate(doc)
        fn = getattr(checks, "check_limits_schema", None)
        if fn is None:
            self.fail("tools/packcheck/checks.py has no check_limits_schema(limits) (A609)")
        return fn(doc)

    def run_on_copy(self, mutate):
        """The whole packcheck run on a copy of the real packs folder whose limits file is mutated (the end-to-end proof)."""
        import shutil
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            f = dst / "fintech/limits/trust_limits.json"
            doc = json.loads(f.read_text())
            mutate(doc)
            f.write_text(json.dumps(doc))
            return checks.run(dst / "fintech_v1.json")

    def test_the_shipped_file_is_valid_against_the_v3_schema(self):
        self.assertEqual(self.schema_problems(), [])

    def test_the_shipped_file_holds_the_three_clarification_times_of_the_perd(self):
        """A803 item 1 (interim; REQ-AMB-006): options expiry 10 minutes, dormancy 30 minutes, expiry 72 hours, as the pack's own data."""
        self.assertEqual(self.limits["clarification_options_expiry_ms"], 600000)
        self.assertEqual(self.limits["clarification_dormancy_ms"], 1800000)
        self.assertEqual(self.limits["clarification_expiry_ms"], 259200000)

    def test_a_file_missing_a_clarification_time_or_holding_a_bad_one_fails(self):
        for member in ("clarification_options_expiry_ms", "clarification_dormancy_ms", "clarification_expiry_ms"):
            with self.subTest(member=member, case="missing"):
                problems = self.schema_problems(lambda d, m=member: d.pop(m))
                self.assertIn(member, " | ".join(msg for _, msg in problems))
                self.assertTrue(self.run_on_copy(lambda d, m=member: d.pop(m)), "checks.run accepted a limits file without " + member)
            for bad in (0, -1, 600000.5, "600000", None, True):
                with self.subTest(member=member, value=bad):
                    self.assertTrue(self.schema_problems(lambda d, m=member, v=bad: d.__setitem__(m, v)))

    def test_a_v2_shaped_file_fails(self):
        def v2(d):
            d["schema_version"] = "2.0"
            for m in ("clarification_options_expiry_ms", "clarification_dormancy_ms", "clarification_expiry_ms"):
                d.pop(m)
        self.assertTrue(self.schema_problems(v2))
        self.assertTrue(self.run_on_copy(v2), "checks.run accepted a v2-shaped limits file")

    def test_a_file_missing_the_ceiling_fails(self):
        problems = self.schema_problems(lambda d: d.pop("confirmation_ttl_ceiling_ms"))
        self.assertTrue(problems)
        self.assertIn("confirmation_ttl_ceiling_ms", " | ".join(m for _, m in problems))
        self.assertTrue(self.run_on_copy(lambda d: d.pop("confirmation_ttl_ceiling_ms")), "checks.run accepted a limits file without the ceiling")

    def test_a_v1_shaped_file_fails(self):
        def v1(d):
            d["schema_version"] = "1.0"
            d.pop("confirmation_ttl_ceiling_ms")
        self.assertTrue(self.schema_problems(v1))
        self.assertTrue(self.run_on_copy(v1), "checks.run accepted a v1-shaped limits file")

    def test_a_file_with_an_unknown_member_fails(self):
        self.assertTrue(self.schema_problems(lambda d: d.__setitem__("an_unknown_member", 1)))
        self.assertTrue(self.run_on_copy(lambda d: d.__setitem__("an_unknown_member", 1)), "checks.run accepted a limits file with an unknown member")

    def test_the_schema_is_the_v3_json_schema_not_a_hand_written_rule(self):
        """A value the JSON Schema bounds (the ceiling above 600000) fails through the schema even though no hand-written packcheck rule names it."""
        self.assertTrue(self.schema_problems(lambda d: d.__setitem__("confirmation_ttl_ceiling_ms", 600001)))


class CandidateLabels(unittest.TestCase):
    """A555 (interim, relayed, not yet committed; REQ-AMB-004, REQ-AMB-003). The disambiguation block of a node that searches candidates carries the pack's question key for OPTIONS mode, the
    OPTIONS label template and the fixed order of askable attributes with a label template each. A template names only the candidate attributes a label may show (never an id or a
    reference), holds no digit of its own, and never puts two placeholders side by side, so no label can show a digit run the masking rule forbids (REQ-AMB-004, AGENT-13)."""

    NODE = "fin.payments.exception.investigate"

    @staticmethod
    def plain():
        """The real pack without the one value a source may leave out (AMB-03: the other party's suffix), so each case below has one reason to fail. The real pack itself is checked whole."""
        base, graphs = real()
        optional = {f["key"] for f in base["candidate_features"] if f.get("source_role") == "PARTY_CONTAINER_SUFFIX"}
        base["candidate_features"] = [f for f in base["candidate_features"] if f["key"] not in optional]
        for d in (n["disambiguation"] for n in base["intent_nodes"] if "disambiguation" in n):
            if "display_template_fallback" in d:
                d["display_template"] = d.pop("display_template_fallback")
            if "attribute_order" in d:
                d["attribute_order"] = [a for a in d["attribute_order"] if a["name"] not in optional]
        return base, graphs

    def problems(self, mutate):
        base, graphs = self.plain()
        mutate(next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)["disambiguation"])
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "disambiguation"]

    def test_the_real_pack_declares_the_three_members_for_the_node_that_searches_candidates(self):
        base, graphs = real()
        d = next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)["disambiguation"]
        self.assertTrue(d["options_key"] and d["display_template"])
        self.assertEqual([a["name"] for a in d["attribute_order"]], ["occurred_at", "recipient_last4", "counterparty_ordinal", "account_last4", "amount_minor"])
        self.assertIn("{attr:recipient_last4}", d["display_template"])
        self.assertNotIn("{attr:recipient_last4}", d["display_template_fallback"])  # what a set without it reads
        self.assertEqual([c for c, _ in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs)], [])
        out = next(n for n in base["intent_nodes"] if n["node_id"] == "fin.meta.out_of_scope")
        self.assertNotIn("disambiguation", out)

    def test_the_real_packs_wording_for_a_set_without_the_account_may_not_show_it(self):
        """AMB-03 (AGENT-13; EL on noema#1819): the shipped shape itself, both wordings together; the mutation cases below run without the optional field."""
        for name, wording in (("it shows the account too", "to the one ending {attr:recipient_last4}"), ("there is none", None)):
            with self.subTest(name):
                base, graphs = real()
                d = next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)["disambiguation"]
                if wording is None:
                    del d["display_template_fallback"]
                else:
                    d["display_template_fallback"] = wording
                self.assertTrue([m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "disambiguation" and "display_template_fallback" in m])

    def test_a_good_change_is_accepted(self):
        self.assertEqual(self.problems(lambda d: None), [])

        def good(d):
            d["attribute_order"][0]["label_template"] = "around {attr:occurred_at}"
            d["display_template"] = "{attr:amount_minor} {attr:currency} to recipient {attr:counterparty_ordinal}"
        self.assertEqual(self.problems(good), [])

    def suffix_problems(self, mutate, role="PARTY_CONTAINER_SUFFIX"):
        """AMB-03: the pack with a field of the role a source may leave out, shown in the label and asked by, and the wording for a set that lacks it."""
        base, graphs = self.plain()
        base["candidate_features"].append({"key": "other_last4", "value_type": "STRING", "source_role": role})
        for n in base["intent_nodes"]:
            if "disambiguation" in n:
                d = n["disambiguation"]
                d["display_template_fallback"], d["display_template"] = d["display_template"], "{attr:amount_minor}, to the one ending {attr:other_last4}"
                d["attribute_order"].append({"name": "other_last4", "question_key": "fin.clarify.by_other_account", "label_template": "the one ending {attr:other_last4}"})
                mutate(d)
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c in ("disambiguation", "schema")]

    def test_a_label_may_show_the_other_partys_suffix_when_the_pack_says_how_a_set_without_it_reads(self):
        self.assertEqual(self.suffix_problems(lambda d: None), [])
        cases = {
            "no wording for a set without it": lambda d: d.pop("display_template_fallback"),
            "that wording needs it too": lambda d: d.__setitem__("display_template_fallback", "the one ending {attr:other_last4}"),
            "that wording names no field": lambda d: d.__setitem__("display_template_fallback", "a transfer"),
            "that wording names an unknown field": lambda d: d.__setitem__("display_template_fallback", "{attr:nope}"),
            "that wording holds a digit": lambda d: d.__setitem__("display_template_fallback", "{attr:amount_minor} on day 5"),
        }
        for name, mutate in cases.items():
            self.assertTrue(self.suffix_problems(mutate), name)

    def test_a_field_of_another_role_is_not_made_labelable_by_its_name(self):
        self.assertTrue(any("other_last4" in m for m in self.suffix_problems(lambda d: None, role="PARTY_KNOWN")))

    def test_wording_for_a_set_without_a_value_the_display_never_shows_is_refused(self):
        self.assertTrue(self.problems(lambda d: d.__setitem__("display_template_fallback", "{attr:amount_minor}")))

    def test_an_attribute_that_is_not_a_labelable_candidate_field_is_refused(self):
        for name in ("candidate_id", "resource_ref", "beneficiary_alias_match", "currency", "nope", "schema_version"):
            def bad(d, name=name):
                d["attribute_order"][0] = {"name": name, "question_key": "fin.clarify.by_x", "label_template": "{attr:%s}" % name}
            self.assertTrue(self.problems(bad), name)

    def test_an_attribute_or_a_key_listed_twice_is_refused(self):
        def dup_name(d):
            d["attribute_order"].append(dict(d["attribute_order"][0], question_key="fin.clarify.by_other"))
        def dup_key(d):
            d["attribute_order"][1]["question_key"] = d["attribute_order"][0]["question_key"]
        def options_key_reused(d):
            d["options_key"] = d["attribute_order"][0]["question_key"]
        for case in (dup_name, dup_key, options_key_reused):
            self.assertTrue(self.problems(case), case.__name__)

    def test_a_template_names_only_known_candidate_attributes_and_an_attribute_label_only_its_own(self):
        cases = {
            "an unknown placeholder": lambda d: d.__setitem__("display_template", "{attr:nope}"),
            "an id placeholder": lambda d: d.__setitem__("display_template", "{attr:candidate_id}"),
            "a fact placeholder": lambda d: d.__setitem__("display_template", "{fact:payment.amount}"),
            "a bare brace": lambda d: d.__setitem__("display_template", "{amount_minor}"),
            "an unclosed brace": lambda d: d.__setitem__("display_template", "{attr:amount_minor"),
            "a brace beside a good placeholder": lambda d: d.__setitem__("display_template", "{attr:amount_minor} {fact:payment.amount}"),
            "a lone opening brace beside a good placeholder": lambda d: d.__setitem__("display_template", "{attr:amount_minor} {"),
            "a stray closing brace": lambda d: d.__setitem__("display_template", "amount_minor}"),
            "another attribute in an attribute label": lambda d: d["attribute_order"][0].__setitem__("label_template", "{attr:account_last4}"),
            "no placeholder in an attribute label": lambda d: d["attribute_order"][0].__setitem__("label_template", "the time"),
            "no placeholder in the display": lambda d: d.__setitem__("display_template", "a transfer"),
        }
        for name, case in cases.items():
            self.assertTrue(self.problems(case), name)

    def test_a_template_holds_no_digit_of_its_own_and_no_two_placeholders_touch(self):
        cases = {
            "a digit in the display": lambda d: d.__setitem__("display_template", "{attr:amount_minor} sent on the 5th"),
            "a digit run in an attribute label": lambda d: d["attribute_order"][0].__setitem__("label_template", "{attr:occurred_at} 20000"),
            "a fullwidth digit": lambda d: d.__setitem__("display_template", "{attr:amount_minor} ５"),
            "an arabic-indic digit": lambda d: d.__setitem__("display_template", "{attr:amount_minor} ٥"),
            "two placeholders side by side": lambda d: d.__setitem__("display_template", "{attr:amount_minor}{attr:account_last4}"),
        }
        for name, case in cases.items():
            self.assertTrue(self.problems(case), name)

    def test_the_three_members_go_together(self):
        for member in ("options_key", "display_template", "attribute_order"):
            self.assertTrue(self.problems(lambda d, m=member: d.pop(m)), member)

    def test_a_filler_word_that_denies_or_doubts_is_refused(self):
        """AMB-03 (REQ-AMB-005; AGENT-20): a filler word is ignored in a person's answer, so "not the one ending 8372" would select that one. The refused words are those the schema's own description names."""
        denied = re.search(r"denies or doubts \(([^)]*)\)", json.loads((ROOT / "contracts/schemas/intent-node.v2.json").read_text())["properties"]["disambiguation"]["properties"]["answer_words"]["description"]).group(1)
        for word in re.findall(r"`([^`]+)`", denied):
            for said in (word, word + ".", "'" + word):
                found = self.problems(lambda d, w=said: d.__setitem__("answer_words", ["the", w]))
                self.assertTrue(any("answer_words" in m and self.NODE in m for m in found), (said, found))
        self.assertEqual(self.problems(lambda d: d.__setitem__("answer_words", ["the", "one", "ending", "note"])), [])
        self.assertEqual(checks.answer_words_denied({"description": "The filler words."}), None)  # a schema that names none refuses the member, it does not allow every word

    def test_a_node_that_names_only_its_filler_words_has_them_checked(self):
        def only(d):
            for member in checks.LABEL_MEMBERS:
                d.pop(member)
            d["answer_words"] = ["not"]
        self.assertTrue(any("answer_words" in m for m in self.problems(only)))

    def test_a_node_that_does_not_search_candidates_declares_none(self):
        base, graphs = real()
        base["intent_nodes"][1]["disambiguation"] = dict(next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)["disambiguation"])
        hits = [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "disambiguation"]
        self.assertTrue(hits, hits)

    def test_the_allowed_attributes_follow_the_candidates_contract(self):
        schema = json.loads((ROOT / "contracts/schemas/candidates-response.v2.json").read_text())
        fields = set(schema["$defs"]["Candidate"]["properties"])
        shown = fields - {"candidate_id", "resource_ref", "beneficiary_alias_match", "recipient_match", "counterparty_ref"}
        self.assertEqual(checks.LABEL_ATTRIBUTES, frozenset(shown | {"counterparty_ordinal"}))  # what a template may show: the recipient by its ordinal (A778 D1)
        self.assertEqual(checks.ASKABLE_ATTRIBUTES, checks.LABEL_ATTRIBUTES - {"currency"})  # the currency is shown with the amount; it is not asked by itself


    def test_a_template_holds_no_number_of_any_kind_and_no_invisible_separator(self):
        """A555 (REQ-AMB-004, AGENT-13): `\\d` misses superscripts, circled digits, fractions and roman numerals (Unicode categories Nl and No), and a zero-width or bidi character
        between two placeholders keeps them apart to the eye of a program and together to the eye of a customer. Both are refused in the literal text."""
        cases = {
            "a superscript digit": "{attr:amount_minor} \u00b2",
            "a circled digit": "{attr:amount_minor} \u2460",
            "a vulgar fraction": "{attr:amount_minor} \u00bd",
            "a roman numeral": "{attr:amount_minor} \u216b",
            "a zero-width space between two placeholders": "{attr:amount_minor}\u200b{attr:account_last4}",
            "a zero-width joiner between two placeholders": "{attr:amount_minor}\u200d{attr:account_last4}",
            "a right-to-left override": "{attr:amount_minor} \u202e",
            "a control character": "{attr:amount_minor}\u0007",
        }
        for name, text in cases.items():
            self.assertTrue(self.problems(lambda d, text=text: d.__setitem__("display_template", text)), name)
            self.assertTrue(self.problems(lambda d, text=text: d["attribute_order"][0].__setitem__("label_template", text.replace("amount_minor", "occurred_at").replace("account_last4", "occurred_at"))), name + " (attribute label)")

    def test_a_plain_separator_between_placeholders_is_accepted(self):
        for sep in (" ", ", ", " - ", " to "):
            self.assertEqual(self.problems(lambda d, sep=sep: d.__setitem__("display_template", "{attr:amount_minor}" + sep + "{attr:account_last4}")), [], repr(sep))


class OutcomeBindings(unittest.TestCase):
    """A723 (interim, relayed; REQ-VER-001, REQ-EXE-006; INV-24): the pack's optional `outcome_bindings`: per write capability, the outcome definition it verifies against, where each
    predicate variable of that definition gets its value (PLAN_PARAM:<param>, INTENT_ID or SUBJECT) and the capability's retry safety. The core holds none of it (INV-14). All data is SYNTHETIC."""

    CAP = "fin.cap.route_to_internal_owner"

    def hits(self, base):
        return [m for c, m in checks.run(WORK / "fintech_v1.json", pack=base) if c == "outcome_bindings"]

    def with_binding(self, **changes):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == self.CAP)
        b.update(changes)
        return base

    def test_the_real_pack_binds_each_of_its_writes_that_can_be_bound(self):
        base, _ = real(WORK)
        got = {b["capability_id"]: b for b in base["outcome_bindings"]}
        self.assertEqual(sorted(got), ["fin.cap.create_escalation_case", "fin.cap.log_complaint_reference", "fin.cap.place_dispute_hold", "fin.cap.record_investigation_evidence", "fin.cap.refund_unmatched_charge", "fin.cap.reverse_failed_debit", "fin.cap.route_to_internal_owner"])
        # A1316 (changes an assertion): the route binds the subject too, and declares which variable is the subject; the evidence write's subject is the plan's case.
        self.assertEqual(got[self.CAP]["variables"], {"subject_resource": "SUBJECT", "case_id": "PLAN_PARAM:case_id", "planned_queue": "PLAN_PARAM:owner_queue"})
        self.assertEqual(got[self.CAP]["subject_variable"], "subject_resource")
        self.assertEqual(got["fin.cap.record_investigation_evidence"]["subject_variable"], "case_id")
        self.assertEqual(self.hits(base), [])

    def test_the_complaint_outcome_binds_its_epoch_from_the_subjects_current_epoch(self):
        """A740 (interim, relayed): EPOCH is the fourth source, the subject's current logical resolution epoch (the NextEpoch port)."""
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.log_complaint_reference")
        self.assertEqual(b["variables"], {"subject_resource": "SUBJECT", "logical_resolution_epoch": "EPOCH"})
        self.assertEqual(self.hits(base), [])

    def test_epoch_binds_only_an_integer_variable(self):
        """SR on #1026 (A740): EPOCH is the subject's current logical resolution epoch, a whole number: a variable of another type is refused."""
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.log_complaint_reference")
        b["variables"]["subject_resource"] = "SUBJECT"
        b["variables"]["planned_queue"] = "EPOCH"
        base["outcome_definitions"] = [dict(o, success_predicate=o["success_predicate"] + " and planned_queue == planned_queue") if o["outcome_id"] == b["outcome_id"] else o for o in base["outcome_definitions"]]
        self.assertTrue(any("EPOCH" in m and "Integer" in m for m in self.hits(base)), self.hits(base))

    def test_epoch_needs_a_subject_in_the_same_binding(self):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.log_complaint_reference")
        del b["variables"]["subject_resource"]
        self.assertTrue(any("EPOCH" in m and "SUBJECT" in m for m in self.hits(base)), self.hits(base))

    def test_a_binding_has_at_most_one_epoch(self):
        base, _ = real(WORK)
        base["predicate_variables"]["second_epoch"] = {"type": "Integer"}
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.log_complaint_reference")
        b["variables"]["second_epoch"] = "EPOCH"
        base["outcome_definitions"] = [dict(o, success_predicate=o["success_predicate"] + " and second_epoch == second_epoch") if o["outcome_id"] == b["outcome_id"] else o for o in base["outcome_definitions"]]
        self.assertTrue(any("EPOCH" in m and "once" in m for m in self.hits(base)), self.hits(base))

    def test_disclosure_says_how_a_bound_param_is_written_and_defaults_to_hashed(self):
        """A774 (interim, relayed): an optional `disclosure` per binding, from a PLAN_PARAM of that binding to VERBATIM, MASKED or HASHED; a param it does not list is HASHED."""
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.record_investigation_evidence")
        b["disclosure"] = {"case_id": "MASKED", "payload": "HASHED"}
        self.assertEqual(self.hits(base), [])
        self.assertEqual(checks.disclosure_of(b, "case_id"), "MASKED")
        self.assertEqual(checks.disclosure_of(b, "payload"), "HASHED")
        self.assertEqual(checks.disclosure_of({"variables": {}}, "any_param"), "HASHED")

    def test_verbatim_is_refused_for_a_reference_an_identifier_an_account_or_a_name(self):
        for name in ("account_number", "holder_name", "payer_ref", "iban", "subject_id"):
            self.assertFalse(checks.verbatim_allowed(name, "String"), name)
        self.assertFalse(checks.verbatim_allowed("beneficiary", "Reference"))

    def _verbatim_case_binding(self, mutate):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == self.CAP)
        b["disclosure"] = {"case_id": "VERBATIM"}
        mutate(b)
        return base

    def test_a1317_the_case_and_the_queue_may_be_verbatim_only_in_a_binding_with_a_well_formed_subject_variable(self):
        """A1317: INTERNAL_PARAMS (case_id, owner_queue) are VERBATIM-able only where the binding declares subject_variable explicitly, among its variables, read by its predicate."""
        self.assertEqual(checks.INTERNAL_PARAMS, frozenset({"case_id", "owner_queue"}))
        base = self._verbatim_case_binding(lambda b: None)
        self.assertEqual([m for m in self.hits(base) if "VERBATIM" in m], [])
        for name in ("account_number", "holder_name", "payer_ref", "iban", "subject_id"):
            self.assertFalse(checks.verbatim_allowed(name, "String"), name)
        self.assertFalse(checks.verbatim_allowed("case_id", "Reference"))

    def test_a1317_a_binding_with_no_subject_variable_is_refused(self):
        base = self._verbatim_case_binding(lambda b: b.pop("subject_variable"))
        self.assertTrue(any("subject_variable is required" in m for m in self.hits(base)), self.hits(base))
        self.assertTrue(any("VERBATIM" in m and "case_id" in m for m in self.hits(base)), self.hits(base))

    def test_a1317_a_subject_variable_that_is_not_one_of_its_variables_is_refused(self):
        base = self._verbatim_case_binding(lambda b: b.__setitem__("subject_variable", "no_such_variable"))
        self.assertTrue(any("subject_variable must be one of" in m for m in self.hits(base)), self.hits(base))
        self.assertTrue(any("VERBATIM" in m and "case_id" in m for m in self.hits(base)), self.hits(base))

    def test_a1317_a_subject_variable_the_predicate_never_reads_is_refused(self):
        def mutate(b):
            b["variables"]["unread_extra"] = next(v for k, v in b["variables"].items() if k != b["subject_variable"] and v != "EPOCH")
            b["subject_variable"] = "unread_extra"
        base = self._verbatim_case_binding(mutate)
        self.assertTrue(any("never reads subject_variable" in m for m in self.hits(base)), self.hits(base))
        self.assertTrue(any("VERBATIM" in m and "case_id" in m for m in self.hits(base)), self.hits(base))

    # A1522: a binding's declared subject_variable (declared, among its variables, read by its predicate) may disclose the PLAN_PARAM it is sourced from VERBATIM, whatever its name.
    def _acct_binding(self, mutate=lambda b, base: None, disclosure=None):
        base = json.loads((PACKS / "acct_v1.json").read_text())
        b = base["outcome_bindings"][0]
        b["disclosure"] = {"subject_ref": "VERBATIM"} if disclosure is None else disclosure
        mutate(b, base)
        return base, b

    def acct_hits(self, base):
        return [m for c, m in checks.run(PACKS / "acct_v1.json", pack=base) if c == "outcome_bindings"]

    def test_a1522_the_declared_subjects_param_may_be_verbatim_whatever_its_name(self):
        base, _ = self._acct_binding()
        self.assertEqual([m for m in self.acct_hits(base) if "VERBATIM" in m], [])

    def test_a1522_no_subject_variable_refuses_it(self):
        base, _ = self._acct_binding(lambda b, base: b.pop("subject_variable"))
        self.assertTrue(any("VERBATIM" in m and "subject_ref" in m for m in self.acct_hits(base)), self.acct_hits(base))

    def test_a1522_a_subject_variable_that_is_not_one_of_the_variables_refuses_it(self):
        base, _ = self._acct_binding(lambda b, base: b.__setitem__("subject_variable", "no_such_variable"))
        self.assertTrue(any("VERBATIM" in m and "subject_ref" in m for m in self.acct_hits(base)), self.acct_hits(base))

    def test_a1522_a_subject_variable_the_predicate_never_reads_refuses_it(self):
        def mutate(b, base):
            base["predicate_variables"]["unread_extra"] = {"type": "String"}
            b["variables"]["unread_extra"] = "PLAN_PARAM:channel"
            b["subject_variable"] = "unread_extra"
        base, _ = self._acct_binding(mutate)
        self.assertTrue(any("VERBATIM" in m and "subject_ref" in m for m in self.acct_hits(base)), self.acct_hits(base))

    def test_a1522_another_identifier_param_of_a_binding_with_a_declared_subject_is_still_refused(self):
        def mutate(b, base):
            base["predicate_variables"]["other_resource"] = {"type": "Reference"}
            b["variables"]["other_resource"] = "PLAN_PARAM:other_ref"
        base, _ = self._acct_binding(mutate, {"subject_ref": "VERBATIM", "other_ref": "VERBATIM"})
        hits = self.acct_hits(base)
        self.assertTrue(any("VERBATIM" in m and "other_ref" in m for m in hits), hits)
        self.assertFalse(any("VERBATIM" in m and "subject_ref" in m for m in hits), hits)

    def test_a1522_an_identifier_param_in_a_binding_whose_subject_is_not_that_param_is_still_refused(self):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == self.CAP)
        b["variables"]["extra_resource"] = "PLAN_PARAM:account_number"
        b["disclosure"] = {"account_number": "VERBATIM"}
        self.assertTrue(any("VERBATIM" in m and "account_number" in m for m in self.hits(base)), self.hits(base))

    def test_a1522_the_default_stays_hashed_and_the_name_rule_is_unchanged(self):
        self.assertEqual(checks.DEFAULT_DISCLOSURE, "HASHED")
        self.assertEqual(checks.disclosure_of({"variables": {}}, "subject_ref"), "HASHED")
        self.assertFalse(checks.verbatim_allowed("subject_ref", "Reference"))
        self.assertFalse(checks.verbatim_allowed("subject_ref", "String"))

    def test_verbatim_is_refused_by_the_params_name_even_when_the_variable_is_not_a_reference(self):
        for name in ("account_number", "holder_name", "case_ref", "iban"):
            self.assertFalse(checks.verbatim_allowed(name, "String"), name)
        self.assertTrue(checks.verbatim_allowed("payload", "String"))
        self.assertFalse(checks.verbatim_allowed("payload", "Reference"))

    def test_verbatim_is_accepted_for_a_param_that_is_not_an_identifier(self):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == "fin.cap.record_investigation_evidence")
        b["disclosure"] = {"payload": "VERBATIM"}
        self.assertEqual(self.hits(base), [])

    def test_a_disclosure_names_only_a_plan_param_of_its_own_binding(self):
        base, _ = real(WORK)
        b = next(x for x in base["outcome_bindings"] if x["capability_id"] == self.CAP)
        b["disclosure"] = {"payload": "HASHED"}
        self.assertTrue(any("disclosure" in m and "payload" in m for m in self.hits(base)), self.hits(base))

    def test_a_binding_names_the_capabilitys_own_outcome_and_retry_safety(self):
        base, _ = real(WORK)
        caps = {c["capability_id"]: c for c in base["capabilities"]}
        for b in base["outcome_bindings"]:
            self.assertEqual(b["outcome_id"], caps[b["capability_id"]]["expected_outcome"], b["capability_id"])
            self.assertEqual(b["retry_safety"], caps[b["capability_id"]]["retry_safety"], b["capability_id"])

    def test_a_capability_the_pack_does_not_declare_is_refused(self):
        self.assertTrue(any("not declared" in m for m in self.hits(self.with_binding(capability_id="fin.cap.not_declared"))))

    def test_a_prohibited_or_read_only_capability_is_refused(self):
        for cap in ("fin.cap.transfer_funds", "fin.cap.lookup_transaction"):
            hits = self.hits(self.with_binding(capability_id=cap))
            self.assertTrue(any(cap in m and "write" in m for m in hits), (cap, hits))

    def test_an_outcome_other_than_the_capabilitys_is_refused(self):
        self.assertTrue(any("expected_outcome" in m for m in self.hits(self.with_binding(outcome_id="fin.outcome.exception.case_opened"))))

    def test_a_retry_safety_other_than_the_capabilitys_is_refused(self):
        self.assertTrue(any("retry_safety" in m for m in self.hits(self.with_binding(retry_safety="NONE"))))

    def test_a_variable_the_pack_does_not_declare_is_refused(self):
        self.assertTrue(any("predicate variable" in m for m in self.hits(self.with_binding(variables={"case_id": "PLAN_PARAM:case_id", "not_a_variable": "SUBJECT"}))))

    def test_a_variable_the_outcomes_predicate_never_reads_is_refused(self):
        self.assertTrue(any("never reads" in m for m in self.hits(self.with_binding(variables={"case_id": "PLAN_PARAM:case_id", "planned_queue": "PLAN_PARAM:owner_queue", "intent_id": "INTENT_ID"}))))

    def test_a_plan_param_that_is_not_an_input_of_the_capability_is_refused(self):
        self.assertTrue(any("input" in m for m in self.hits(self.with_binding(variables={"case_id": "PLAN_PARAM:case_id", "planned_queue": "PLAN_PARAM:queue_name"}))))

    def test_a_capability_bound_twice_is_refused(self):
        base, _ = real(WORK)
        base["outcome_bindings"].append(dict(base["outcome_bindings"][0]))
        self.assertTrue(any("twice" in m for m in self.hits(base)))

    def test_a_pack_with_no_bindings_is_valid(self):
        base, _ = real(WORK)
        del base["outcome_bindings"]
        self.assertEqual(self.hits(base), [])


class HandoffRoutes(unittest.TestCase):
    """A531 (interim, relayed, not yet committed; REQ-TRU-004, REQ-AG-002). The pack's `handoff_routes`: which reason code goes to a handoff, to a queue of the pack's own
    routing allowlist, for which intent nodes (absent: all). The route is data; a free-form destination is not representable. All data is SYNTHETIC."""

    ROUTE = {"reason_code": "NO_RUNNABLE_CAPABILITY", "owner_queue": "PAYMENTS_OPERATIONS"}

    def routing(self, base):
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base) if c == "routing" and "handoff" in m]

    def with_routes(self, routes):
        base, _ = real()
        base["handoff_routes"] = routes
        return base

    def test_the_real_pack_routes_no_runnable_capability_to_a_queue_of_its_own_allowlist(self):
        base, _ = real()
        routes = {r["reason_code"]: r for r in base.get("handoff_routes", [])}
        self.assertIn("NO_RUNNABLE_CAPABILITY", routes)
        self.assertIn(routes["NO_RUNNABLE_CAPABILITY"]["owner_queue"], base["routing_allowlist"])
        self.assertNotIn("intent_nodes", routes["NO_RUNNABLE_CAPABILITY"])

    def test_a_route_to_a_queue_outside_the_allowlist_is_refused(self):
        hits = self.routing(self.with_routes([{**self.ROUTE, "owner_queue": "NOT_A_QUEUE"}]))
        self.assertTrue(any("allowlist" in m for m in hits), hits)

    def test_a_reason_code_routed_twice_is_refused(self):
        hits = self.routing(self.with_routes([self.ROUTE, dict(self.ROUTE)]))
        self.assertTrue(any("twice" in m for m in hits), hits)

    def test_an_intent_node_the_pack_does_not_declare_is_refused(self):
        hits = self.routing(self.with_routes([{**self.ROUTE, "intent_nodes": ["fin.not.a.node"]}]))
        self.assertTrue(any("intent node" in m for m in hits), hits)

    def test_a_route_for_a_declared_node_and_a_distinct_reason_passes(self):
        base, _ = real()
        node = base["intent_nodes"][0]["node_id"]
        base["handoff_routes"] = [self.ROUTE, {"reason_code": "INSUFFICIENT_EVIDENCE", "owner_queue": base["routing_allowlist"][0], "intent_nodes": [node]}]
        self.assertEqual(self.routing(base), [])
        self.assertEqual([p for p in checks.run(PACKS / "fintech_v1.json", pack=base) if p[0] in ("schema", "reasons")], [])

    def test_a_reason_code_that_is_not_a_core_code_is_refused(self):
        hits = [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=self.with_routes([{**self.ROUTE, "reason_code": "fin.reason.permitted"}]))]
        self.assertTrue(any("fin.reason.permitted" in m for m in hits), hits)


class Compensation(unittest.TestCase):
    """A631, A647 (interim, relayed; REQ-CAP-004, REQ-AG-001, BD-08): the PERD's compensation rules, by packcheck. A REVERSIBLE or COMPENSABLE capability declares a compensation; an
    IRREVERSIBLE one declares ESCALATE_ONLY and nothing else; an INVERSE_CAPABILITY names a capability that is itself registered, not prohibited and not the capability itself; a
    prohibited capability declares no compensation and has no adapter. All data is SYNTHETIC."""

    def hits(self, base):
        return [m for c, m in checks.run(WORK / "fintech_v1.json", pack=base) if c == "compensation"]

    def cap(self, base, cid):
        return next(c for c in base["capabilities"] if c["capability_id"] == cid)

    def test_the_real_pack_and_the_conformance_packs_declare_compensation_by_the_rules(self):
        base, _ = real(WORK)
        self.assertEqual(self.hits(base), [])
        for path in CONFORMANCE:
            pack = json.loads(path.read_text())
            self.assertEqual([m for c, m in checks.run(path, pack=pack) if c == "compensation"], [], path.name)

    def test_the_two_irreversible_writes_of_the_pack_declare_escalate_only(self):
        base, _ = real(WORK)
        for cid in ("fin.cap.log_complaint_reference", "fin.cap.record_investigation_evidence"):
            c = self.cap(base, cid)
            self.assertEqual(c["consequence_profile"]["irreversibility"], "IRREVERSIBLE", cid)
            self.assertEqual(c["compensation"], "ESCALATE_ONLY", cid)

    def test_no_prohibited_capability_declares_a_compensation(self):
        base, _ = real(WORK)
        prohibited = [c for c in base["capabilities"] if c["prohibited"]]
        self.assertTrue(prohibited)
        for c in prohibited:
            self.assertNotIn("compensation", c, c["capability_id"])
            self.assertNotIn("inverse_mapping", c, c["capability_id"])

    def test_an_irreversible_capability_that_declares_anything_but_escalate_only_is_refused(self):
        for value in ("NONE_REQUIRED", "INVERSE_CAPABILITY"):
            base, _ = real(WORK)
            c = self.cap(base, "fin.cap.log_complaint_reference")
            c["compensation"] = value
            if value == "INVERSE_CAPABILITY":
                c["inverse_mapping"] = {"capability_id": "fin.cap.route_to_internal_owner", "parameters": {"case_id": "case_id"}}
            self.assertTrue(any("IRREVERSIBLE" in m for m in self.hits(base)), (value, self.hits(base)))

    def test_a_reversible_or_compensable_capability_with_no_declared_compensation_is_refused(self):
        for cid in ("fin.cap.route_to_internal_owner", "fin.cap.create_escalation_case"):
            base, _ = real(WORK)
            del self.cap(base, cid)["compensation"]
            # The descriptor's own schema already requires it of every allowed capability (the `else` of its prohibited rule), so the refusal may come as a schema error: either way the pack is refused.
            every = checks.run(WORK / "fintech_v1.json", pack=base)
            self.assertTrue(any("compensation" in m and (cid in m or c == "schema") for c, m in every), (cid, every))

    def test_an_inverse_capability_must_be_registered_not_prohibited_and_not_itself(self):
        for target, why in (("fin.cap.not_in_the_pack", "registered"), ("fin.cap.transfer_funds", "prohibited"), ("fin.cap.create_escalation_case", "itself")):
            base, _ = real(WORK)
            c = self.cap(base, "fin.cap.create_escalation_case")
            c["compensation"] = "INVERSE_CAPABILITY"
            c["inverse_mapping"] = {"capability_id": target, "parameters": {"case_id": "case_id"}}
            self.assertTrue(any(why in m for m in self.hits(base)), (why, self.hits(base)))

    def test_an_inverse_capability_that_is_a_registered_allowed_other_capability_passes(self):
        base, _ = real(WORK)
        c = self.cap(base, "fin.cap.create_escalation_case")
        c["compensation"] = "INVERSE_CAPABILITY"
        c["inverse_mapping"] = {"capability_id": "fin.cap.route_to_internal_owner", "parameters": {"case_id": "case_id"}}
        self.assertEqual(self.hits(base), [])

    def test_a_prohibited_capability_that_declares_a_compensation_or_carries_an_adapter_is_refused(self):
        base, _ = real(WORK)
        self.cap(base, "fin.cap.transfer_funds")["compensation"] = "ESCALATE_ONLY"
        self.assertTrue(any("fin.cap.transfer_funds" in m and "prohibited" in m for m in self.hits(base)), self.hits(base))


class TenantZoneAndGraphLink(unittest.TestCase):
    """A647, A650, A645 (interim, relayed): `tenant_zone` is a pack member, an IANA zone name (the synthetic tenant uses Africa/Lagos), and an intent node names the action graph
    its write capability comes from (`action_graph`), a graph the pack declares. All data is SYNTHETIC."""

    def problems(self, base):
        return checks.run(PACKS / "fintech_v1.json", pack=base)

    def test_the_real_pack_declares_the_synthetic_tenant_zone(self):
        base, _ = real()
        self.assertEqual(base.get("tenant_zone"), "Africa/Lagos")
        self.assertEqual([p for p in self.problems(base) if p[0] in ("schema", "tenant_zone")], [])

    def test_a_zone_that_is_not_an_iana_name_is_refused(self):
        for bad in ("Lagos", "africa/lagos", "Africa/Nowhere", "UTC+1", "", "Africa/Lagos "):
            base, _ = real()
            base["tenant_zone"] = bad
            self.assertTrue([p for p in self.problems(base) if p[0] in ("schema", "tenant_zone")], bad)

    def test_the_investigation_node_names_a_graph_that_only_reads(self):
        base, graphs = real()
        node = next(n for n in base["intent_nodes"] if n["node_id"] == "fin.payments.exception.investigate")
        self.assertEqual(node.get("action_graph"), "fin.graph.investigate")  # A2309: a request to escalate has no write to run, so it goes to the console
        self.assertIn(node["action_graph"], {g["graph_id"] for g in graphs.values()})
        self.assertEqual([p for p in self.problems(base) if p[0] in ("schema", "references", "graph_link")], [])

    def test_a_node_that_names_a_graph_the_pack_does_not_declare_is_refused(self):
        base, _ = real()
        next(n for n in base["intent_nodes"] if n["node_id"] == "fin.payments.exception.investigate")["action_graph"] = "fin.graph.not_there"
        self.assertTrue(any("fin.graph.not_there" in m for _, m in self.problems(base)), self.problems(base))


class WriteWhenLink(unittest.TestCase):
    """SR's request on noema#935 (REQ-TRU-004, REQ-CAP-001; INV-01): the Writes rule reads a node with no `write_when` as never writing, so the pack data alone decides the less
    scrutinised direction. Packcheck therefore ties the two: an intent node whose `action_graph` holds a call to an allowed capability that writes (a risk class above R0) must carry a
    `write_when`. A node with no graph, or a graph that only reads, needs none. All data is SYNTHETIC."""

    NODE = "fin.payments.exception.investigate"

    def problems(self, base, graphs):
        return [m for c, m in checks.run(WORK / "fintech_v1.json", pack=base, graphs_override=graphs) if c == "write_when"]

    def test_the_real_pack_ties_its_writing_node_to_a_write_when(self):
        base, graphs = real(WORK)
        self.assertEqual(self.problems(base, graphs), [])

    def test_a_node_whose_graph_writes_and_has_no_write_when_is_refused(self):
        base, graphs = real(WORK)
        node = next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)
        self.assertIn("write_when", node)
        del node["write_when"]
        found = self.problems(base, graphs)
        self.assertEqual(len(found), 1, found)
        self.assertIn(self.NODE, found[0])
        self.assertIn("fin.graph.escalate", found[0])
        self.assertIn("fin.cap.create_escalation_case", found[0])

    def test_the_message_names_no_value_beyond_the_ids(self):
        base, graphs = real(WORK)
        del next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)["write_when"]
        for message in self.problems(base, graphs):
            self.assertNotIn("{", message)

    def test_a_node_whose_graph_only_reads_needs_no_write_when(self):
        base, graphs = real(WORK)
        node = next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)
        del node["write_when"]
        node["action_graph"] = "fin.graph.investigate"
        self.assertEqual(self.problems(base, graphs), [])

    def test_a_node_with_no_graph_needs_no_write_when(self):
        base, graphs = real(WORK)
        node = next(n for n in base["intent_nodes"] if n["node_id"] == "fin.meta.out_of_scope")
        self.assertNotIn("action_graph", node)
        self.assertNotIn("write_when", node)
        self.assertEqual(self.problems(base, graphs), [])

    def test_an_internal_capability_is_not_a_write(self):
        base, graphs = real(WORK)
        caps = {c["capability_id"]: c for c in base["capabilities"]}
        self.assertEqual(caps["fin.cap.reconcile_transaction_state"]["risk_class"], "R0_internal")
        self.assertEqual(caps["fin.cap.record_investigation_evidence"]["risk_class"], "R1_append_only")

    def test_a_graph_the_pack_does_not_declare_is_the_graph_links_to_refuse_not_this_checks(self):
        base, graphs = real(WORK)
        node = next(n for n in base["intent_nodes"] if n["node_id"] == self.NODE)
        del node["write_when"]
        node["action_graph"] = "fin.graph.not_there"
        self.assertEqual(self.problems(base, graphs), [])
        self.assertTrue(any(c == "graph_link" for c, _ in checks.run(WORK / "fintech_v1.json", pack=base, graphs_override=graphs)))


def rules_file(version=1, window=None):
    """The real rule set, as version 1 (no window) or as version 2 with one window on every compared pair and single-valued field (a test value, not a ruling)."""
    doc = json.loads((PACKS / "fintech/recon_rules/rules.v1.json").read_text())
    doc["version"] = version
    for entry in doc["incompatible"] + doc["single_valued"]:
        if window is None:
            entry.pop("convergence_window_seconds", None)  # the shipped rule set is version 2 with its windows (PCK-05): a version 1 document has none
        else:
            entry["convergence_window_seconds"] = window
    return doc


class ReconRuleSet(unittest.TestCase):
    """A659 (interim, relayed, not yet committed; REQ-RES-005; AGENT-15): the pack's rules file is checked against `recon-rule-set.v1`. From version 2 every compared pair and every
    single-valued field declares `convergence_window_seconds` (at least 0, A708); version 1 declares none. That a window equals the smaller freshness limit of its sources (A641) is not
    checked here: it needs the evidence mapping's entity-to-source link and is checked with the manifest (test_manifest.ConvergenceWindows, PCK-05)."""

    def problems(self, doc):
        fn = getattr(checks, "check_recon_rules", None)
        self.assertIsNotNone(fn, "tools/packcheck/checks.py has no check_recon_rules(doc) (A659)")
        return fn(doc)

    def test_the_real_rule_set_is_a_valid_version_2(self):
        self.assertEqual(self.problems(json.loads((PACKS / "fintech/recon_rules/rules.v1.json").read_text())), [])

    def test_a_version_1_rule_set_with_no_window_is_valid(self):
        self.assertEqual(self.problems(rules_file()), [])

    def test_a_version_2_rule_set_with_every_window_is_valid(self):
        self.assertEqual(self.problems(rules_file(2, 60)), [])

    def test_every_compared_pair_and_every_single_valued_field_needs_its_window_in_version_2(self):
        for section in ("incompatible", "single_valued"):
            for i in range(len(rules_file()[section])):
                doc = rules_file(2, 60)
                del doc[section][i]["convergence_window_seconds"]
                found = self.problems(doc)
                self.assertTrue(found and all(c == "recon_rules" for c, _ in found), (section, i, found))
                self.assertIn("convergence_window_seconds", " ".join(m for _, m in found))

    def test_a_window_is_a_whole_number_of_seconds_of_at_least_zero(self):
        for bad in (-1, 1.5, "60", None, True, [60]):
            doc = rules_file(2, 60)
            doc["incompatible"][0]["convergence_window_seconds"] = bad
            self.assertTrue(self.problems(doc), repr(bad))

    def test_a_window_of_zero_is_valid_in_version_2_it_means_no_lag_allowed(self):
        """A708 (REQ-RES-005): zero is a declared window with no tolerance, the fail-closed value, and is not the absence of the member."""
        doc = rules_file(2, 60)
        doc["incompatible"][0]["convergence_window_seconds"] = 0
        doc["single_valued"][0]["convergence_window_seconds"] = 0
        self.assertEqual(self.problems(doc), [])

    def test_a_pending_value_may_say_how_long_to_wait_and_only_in_whole_seconds(self):
        """REQ-RES-005 (RES-05): `wait_seconds` on a pending marker is optional and a whole number of seconds of at least 0."""
        for good, value in ((True, 0), (True, 60), (False, -1), (False, 1.5), (False, "60"), (False, None), (False, True)):
            doc = rules_file(2, 60)
            doc["pending_markers"] = [{"entity": "credit", "field": "state", "values": ["PENDING"], "wait_seconds": value}]
            self.assertEqual(self.problems(doc) == [], good, repr(value))

    def test_version_1_declares_no_window(self):
        doc = rules_file(1)
        doc["incompatible"][0]["convergence_window_seconds"] = 60
        self.assertTrue(self.problems(doc))

    def test_the_old_member_name_and_any_unknown_member_are_refused(self):
        doc = rules_file(2, 60)
        doc["incompatible"][0]["window_seconds"] = 60
        self.assertTrue(self.problems(doc))
        doc = rules_file(2, 60)
        doc["window_seconds"] = 60
        self.assertTrue(self.problems(doc))

    def test_a_document_that_is_not_a_rule_set_is_refused_not_raised(self):
        for bad in ([], "x", 3, None):
            self.assertTrue(self.problems(bad), repr(bad))

    def test_the_messages_name_the_place_and_never_a_value(self):
        doc = rules_file(2, 60)
        doc["incompatible"][0]["convergence_window_seconds"] = "SECRET-LOOKING-VALUE"
        for _, message in self.problems(doc):
            self.assertNotIn("SECRET-LOOKING-VALUE", message)


class SlotGates(unittest.TestCase):
    """UND-18 (A603, interim; AGENT-16). `understanding.slot_gates` names the OPTIONAL closed-vocabulary slots the model service asks first as a yes/no gate, each with the assertion
    threshold in integer basis points (the Architect's interim 9000, a Founder decision to confirm). The threshold range is the schema's; what a gate may name is packcheck's: a slot that
    exists, is optional and has a closed list of values, named once. All data is SYNTHETIC."""

    GATE = {"slot": "requested_remedy", "assertion_threshold_bp": 9000}

    def hits(self, gates):
        base, _ = real()
        if gates is None:
            base["understanding"].pop("slot_gates", None)
        else:
            base["understanding"]["slot_gates"] = gates
        return [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base) if c == "understanding" and "gate" in m]

    def test_the_real_pack_gates_the_optional_remedy_slot_at_the_interim_value(self):
        base, _ = real()
        self.assertEqual(base["understanding"]["slot_gates"], [self.GATE])
        self.assertEqual(self.hits([self.GATE]), [])

    def test_a_pack_without_gates_is_valid(self):
        self.assertEqual(self.hits(None), [])

    def test_a_gate_on_a_required_slot_is_refused(self):
        self.assertTrue(any("required" in m for m in self.hits([{**self.GATE, "slot": "question_type"}])))

    def test_a_gate_on_a_slot_without_a_closed_list_is_refused(self):
        self.assertTrue(any("closed" in m for m in self.hits([{**self.GATE, "slot": "amount"}])))

    def test_a_gate_on_a_slot_no_node_declares_is_refused(self):
        self.assertTrue(any("no node" in m for m in self.hits([{**self.GATE, "slot": "no_such_slot"}])))

    def test_a_gated_slot_name_declared_by_two_nodes_is_refused(self):
        base, _ = real()
        other = json.loads(json.dumps(next(n for n in base["intent_nodes"] if n["node_id"] == "fin.meta.out_of_scope")))
        other["node_id"] = "fin.other.node"
        other["slots"] = [{"name": "requested_remedy", "type": "Reference", "required": False, "references": "capability"}]
        base["intent_nodes"].append(other)
        hits = [m for c, m in checks.run(PACKS / "fintech_v1.json", pack=base) if c == "understanding" and "gate" in m]
        self.assertTrue(any("more than one node" in m for m in hits), hits)

    def test_a_slot_gated_twice_is_refused(self):
        self.assertTrue(any("twice" in m for m in self.hits([self.GATE, {**self.GATE, "assertion_threshold_bp": 8000}])))


class PrincipalHeldSlots(unittest.TestCase):
    """A1396 (GW1; AGENT-15): a slot with `resolution: principal_held` is resolved by Trust from the subjects of its kind the session's principal holds. It is a Resource slot of a kind the pack
    declares, it is never asked for (no `question_key`), and a node has one such slot at most. SYNTHETIC."""

    @staticmethod
    def pack(**slot):
        base = {"name": "subject_resource", "type": "Resource", "resource_kind": "acct.customer", "required": True, "resolution": "principal_held"}
        base.update(slot)
        return {"resource_kinds": ["acct.customer"], "intent_nodes": [{"node_id": "acct.contact.update", "slots": [base]}]}

    def found(self, pack):
        return [m for c, m in checks.check_principal_held(pack) if c == "principal_held"]

    def test_a_resource_slot_of_a_declared_kind_passes(self):
        self.assertEqual(self.found(self.pack()), [])

    def test_a_slot_that_is_not_a_resource_is_refused(self):
        self.assertTrue(any("Resource" in m for m in self.found(self.pack(type="Reference"))))

    def test_a_kind_the_pack_does_not_declare_is_refused(self):
        self.assertTrue(any("resource_kinds" in m for m in self.found(self.pack(resource_kind="acct.other"))))

    def test_a_slot_with_no_kind_is_refused(self):
        pack = self.pack()
        del pack["intent_nodes"][0]["slots"][0]["resource_kind"]
        self.assertTrue(any("resource_kind" in m for m in self.found(pack)))

    def test_a_held_slot_is_never_asked_for(self):
        self.assertTrue(any("question_key" in m for m in self.found(self.pack(question_key="acct.clarify.which"))))

    def test_a_node_has_one_held_slot_at_most(self):
        pack = self.pack()
        pack["intent_nodes"][0]["slots"].append(dict(pack["intent_nodes"][0]["slots"][0], name="other_resource"))
        self.assertTrue(any("one" in m for m in self.found(pack)))
