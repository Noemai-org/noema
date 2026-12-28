"""OBS-05 (P15; PERD 39.1 versioning; SoT PLAT-NFR-17; REQ-API-001, REQ-API-002; AGENT-15): the written /v1 compatibility promise (docs/api/v1-compatibility.md) is enforced where it
is mechanical. contracts/v1-public-surface.json pins, for every public contract, the surface a client can depend on (every path, its type, its required members, its closed or open
objects, its enumerations, its patterns and bounds) and the public routes. tools/contracts/v1_compat.py compares the committed schemas and the routes in the code with that pin:
a removed member, a new required member, a removed enumeration value, a changed type, pattern or bound, a removed contract or a removed route is BREAKING and fails; an added optional
member, an added enumeration value, a new route is ADDITIVE and passes (it is reported, and `--write` records it). The seeded defects below are each reported once, and the
committed tree reports none. SYNTHETIC schemas only (AGENT-25)."""
import copy
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import v1_compat as vc  # noqa: E402

ROOT = Path(__file__).resolve().parents[2]
ID = "https://contracts.noema.invalid/"


def schema(name, body):
    return {"$schema": "https://json-schema.org/draft/2020-12/schema", "$id": ID + name, **body}


BASE = {
    "common.v1.json": schema("common.v1.json", {"$defs": {"Id": {"type": "string", "pattern": "^id_[0-9A-Za-z]{2,32}$"}, "Kind": {"type": "string", "enum": ["A", "B"]}}}),
    "req.v1.json": schema("req.v1.json", {
        "type": "object", "additionalProperties": False, "required": ["request_id", "text"],
        "properties": {
            "request_id": {"$ref": ID + "common.v1.json#/$defs/Id"},
            "text": {"type": "string", "minLength": 1, "maxLength": 2000, "description": "words change nothing"},
            "kind": {"$ref": "#/$defs/Kind"},
            "tags": {"type": "array", "maxItems": 5, "items": {"type": "string"}},
            "either": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
        },
        "$defs": {"Kind": {"type": "string", "enum": ["X", "Y"]}},
    }),
}
ROUTES = {"POST /v1/things": {"request": "req.v1.json"}}
CODE_ROUTES = {"POST /v1/things"}


def golden_of(schemas=BASE, names=("req.v1.json",), routes=ROUTES):
    return vc.build_golden(schemas, list(names), routes)


def check(schemas=BASE, golden=None, code=CODE_ROUTES):
    golden = golden or golden_of()
    return vc.problems(golden, schemas, code)


def mutated(fn, base=BASE):
    s = copy.deepcopy(base)
    fn(s)
    return s


def kinds(ps):
    return sorted(p.kind for p in ps)


class Mutants(unittest.TestCase):
    def test_the_pinned_tree_has_no_problem(self):
        self.assertEqual(check(), [])

    def test_words_and_key_order_change_nothing(self):
        def f(s):
            body = s["req.v1.json"]
            body["properties"]["text"]["description"] = "other words"
            body["properties"] = dict(reversed(list(body["properties"].items())))
            body["required"] = ["text", "request_id"]
        self.assertEqual(check(mutated(f)), [])

    def test_a_removed_member_is_breaking(self):
        ps = check(mutated(lambda s: s["req.v1.json"]["properties"].pop("tags")))
        self.assertEqual(kinds(ps), ["BREAKING"] * len(ps))
        self.assertTrue(any("tags" in p.where for p in ps))

    def test_a_renamed_member_is_breaking(self):
        def f(s):
            s["req.v1.json"]["properties"]["labels"] = s["req.v1.json"]["properties"].pop("tags")
        ps = check(mutated(f))
        self.assertIn("BREAKING", kinds(ps))

    def test_a_new_required_member_is_breaking(self):
        def f(s):
            s["req.v1.json"]["properties"]["extra"] = {"type": "string"}
            s["req.v1.json"]["required"].append("extra")
        ps = check(mutated(f))
        self.assertIn("BREAKING", kinds(ps))
        self.assertTrue(any("required" in p.what for p in ps))

    def test_a_member_that_stops_being_required_is_breaking(self):
        ps = check(mutated(lambda s: s["req.v1.json"].__setitem__("required", ["request_id"])))
        self.assertIn("BREAKING", kinds(ps))

    def test_an_added_optional_member_is_additive_and_passes(self):
        ps = check(mutated(lambda s: s["req.v1.json"]["properties"].__setitem__("extra", {"type": "string"})))
        self.assertEqual(kinds(ps), ["ADDITIVE"])
        self.assertFalse(vc.failing(ps))

    def test_a_removed_enumeration_value_is_breaking_and_an_added_one_is_additive(self):
        removed = check(mutated(lambda s: s["req.v1.json"]["$defs"]["Kind"].__setitem__("enum", ["X"])))
        self.assertEqual(kinds(removed), ["BREAKING"])
        added = check(mutated(lambda s: s["req.v1.json"]["$defs"]["Kind"].__setitem__("enum", ["X", "Y", "Z"])))
        self.assertEqual(kinds(added), ["ADDITIVE"])
        swapped = check(mutated(lambda s: s["req.v1.json"]["$defs"]["Kind"].__setitem__("enum", ["X", "Z"])))
        self.assertIn("BREAKING", kinds(swapped))

    def test_a_choice_between_string_lists_is_one_list(self):
        """REC-19: `anyOf` of plain string lists accepts exactly the names of all of them, so the surface is that one list: a list that joins another adds names, and a name that goes is still seen."""
        kind, other = {"$ref": "#/$defs/Kind"}, {"$ref": ID + "common.v1.json#/$defs/Kind"}
        both = mutated(lambda s: s["req.v1.json"]["properties"].__setitem__("kind", {"description": "words", "anyOf": [kind, other]}))
        self.assertEqual([str(p) for p in check(both)], ['ADDITIVE: req.v1.json $.kind: enumeration value(s) added: "A", "B"'])
        pin = vc.rewrite(golden_of(), both, CODE_ROUTES)
        self.assertEqual(pin["contracts"]["req.v1.json"]["$.kind"], {"type": "string", "enum": ['"A"', '"B"', '"X"', '"Y"']})
        fewer = mutated(lambda s: s["common.v1.json"]["$defs"]["Kind"].__setitem__("enum", ["A"]), both)
        self.assertEqual([str(p) for p in check(fewer, pin)], ['BREAKING: req.v1.json $.kind: enumeration value(s) removed: "B"'])
        self.assertEqual(kinds(check(BASE, pin)), ["BREAKING"], "a branch that goes takes its names with it")

    def test_a_union_of_anything_else_is_still_read_branch_by_branch(self):
        kind = {"$ref": "#/$defs/Kind"}
        for what, union in {"another type": {"anyOf": [kind, {"type": "integer"}]}, "a free string": {"anyOf": [kind, {"type": "string"}]}, "a bounded list": {"anyOf": [kind, {"type": "string", "enum": ["A"], "maxLength": 1}]},
                            "a list of another type": {"anyOf": [kind, {"type": "integer", "enum": [1]}]}, "a list with no type": {"anyOf": [kind, {"enum": ["A"]}]}, "a condition": {"anyOf": [kind, {"type": "string", "enum": ["A"], "not": {"const": "A"}}]},
                            "a reference with a bound": {"anyOf": [kind, {**kind, "maxLength": 1}]}, "a reference that leads nowhere": {"anyOf": [kind, {"$ref": "gone.v1.json"}]},
                            "a list beside the choice": {"type": "string", "enum": ["X"], "anyOf": [kind]},
                            "exactly one of": {"oneOf": [kind, {"type": "string", "enum": ["X"]}]}, "all of": {"allOf": [kind, {"type": "string", "enum": ["X"]}]}}.items():
            with self.subTest(what):
                ps = check(mutated(lambda s, u=union: s["req.v1.json"]["properties"].__setitem__("kind", u)))
                self.assertTrue(vc.failing(ps), "a list that moved under this union is not the same list")

    def test_a_changed_type_pattern_or_bound_is_breaking(self):
        for name, fn in {
            "type": lambda s: s["req.v1.json"]["properties"]["text"].__setitem__("type", "integer"),
            "maxLength": lambda s: s["req.v1.json"]["properties"]["text"].__setitem__("maxLength", 1000),
            "minLength removed": lambda s: s["req.v1.json"]["properties"]["text"].pop("minLength"),
            "maxItems": lambda s: s["req.v1.json"]["properties"]["tags"].__setitem__("maxItems", 4),
            "new bound": lambda s: s["req.v1.json"]["properties"]["tags"].__setitem__("minItems", 1),
            "additionalProperties": lambda s: s["req.v1.json"].__setitem__("additionalProperties", True),
            "a union branch removed": lambda s: s["req.v1.json"]["properties"]["either"].__setitem__("oneOf", [{"type": "string"}]),
        }.items():
            self.assertIn("BREAKING", kinds(check(mutated(fn))), name)

    def test_a_change_in_a_referenced_definition_reaches_every_contract_that_uses_it(self):
        def f(s):
            s["common.v1.json"]["$defs"]["Id"]["pattern"] = "^id_[0-9]{2,32}$"
        ps = check(mutated(f))
        self.assertEqual(kinds(ps), ["BREAKING"])
        self.assertTrue(any("request_id" in p.where for p in ps))

    def test_a_removed_contract_is_breaking(self):
        s = copy.deepcopy(BASE)
        del s["req.v1.json"]
        self.assertEqual(kinds(check(s)), ["BREAKING"])

    def test_a_new_major_is_a_new_file_and_leaves_the_old_one_pinned(self):
        def f(s):
            s["req.v2.json"] = schema("req.v2.json", {"type": "object", "properties": {"other": {"type": "string"}}})
        self.assertEqual(check(mutated(f)), [])

    def test_a_removed_route_is_breaking_and_an_added_one_is_additive(self):
        self.assertEqual(kinds(check(code=set())), ["BREAKING"])
        self.assertEqual(kinds(check(code=CODE_ROUTES | {"GET /v1/others"})), ["ADDITIVE"])
        self.assertEqual(kinds(check(code={"POST /v1/thing"})), ["ADDITIVE", "BREAKING"])
        self.assertEqual(kinds(check(code={"GET /v1/things"})), ["ADDITIVE", "BREAKING"])

    def test_a_route_that_names_an_unpinned_contract_is_refused(self):
        g = golden_of()
        g["routes"]["POST /v1/things"]["response"] = "nowhere.v1.json"
        self.assertTrue(any("nowhere" in p.where or "nowhere" in p.what for p in check(golden=g)))

    def test_a_reference_cycle_does_not_loop(self):
        def f(s):
            s["req.v1.json"]["$defs"]["Node"] = {"type": "object", "properties": {"next": {"$ref": "#/$defs/Node"}}}
            s["req.v1.json"]["properties"]["tree"] = {"$ref": "#/$defs/Node"}
        s = mutated(f)
        g = vc.build_golden(s, ["req.v1.json"], ROUTES)
        self.assertEqual(vc.problems(g, s, CODE_ROUTES), [])

    def test_write_refuses_to_record_a_breaking_change_and_records_an_additive_one(self):
        g = golden_of()
        broken = mutated(lambda s: s["req.v1.json"]["properties"].pop("tags"))
        with self.assertRaises(vc.Refused):
            vc.rewrite(g, broken, CODE_ROUTES)
        grown = mutated(lambda s: s["req.v1.json"]["properties"].__setitem__("extra", {"type": "string"}))
        g2 = vc.rewrite(g, grown, CODE_ROUTES)
        self.assertEqual(vc.problems(g2, grown, CODE_ROUTES), [])
        # once recorded, removing the added member is breaking
        self.assertIn("BREAKING", kinds(vc.problems(g2, BASE, CODE_ROUTES)))

    def test_the_golden_is_canonical_and_a_rewrite_changes_nothing(self):
        g = golden_of()
        text = vc.dumps(g)
        self.assertEqual(vc.dumps(json.loads(text)), text)
        self.assertEqual(vc.dumps(vc.rewrite(g, BASE, CODE_ROUTES)), text)


class PinnedKeywords(unittest.TestCase):
    """What the golden records for `required` and `additionalProperties`, read from the golden itself: a change that drops or alters one is seen by the comparison only when the
    golden was built correctly, so these pin the recorded values (A1794, IO QA re-run: mutants PM9 and PM14). SYNTHETIC schemas."""

    def golden_node(self, body, path):
        s = copy.deepcopy(BASE)
        s["req.v1.json"]["properties"]["thing"] = body
        s["req.v1.json"]["$defs"]["Base"] = {"type": "object", "required": ["a", "c"], "additionalProperties": False}
        return vc.build_golden(s, ["req.v1.json"], ROUTES)["contracts"]["req.v1.json"][path]

    def test_required_in_a_ref_target_and_its_referrer_is_the_union(self):
        node = self.golden_node({"$ref": "#/$defs/Base", "required": ["b", "c"]}, "$.thing")
        self.assertEqual(node["required"], ["a", "b", "c"])

    def test_required_in_only_one_of_the_two_is_kept(self):
        self.assertEqual(self.golden_node({"$ref": "#/$defs/Base"}, "$.thing")["required"], ["a", "c"])
        self.assertEqual(self.golden_node({"$ref": "#/$defs/Base", "required": ["b"]}, "$.thing")["required"], ["a", "b", "c"])

    def test_additional_properties_is_recorded_as_a_boolean_or_a_schema(self):
        base = {"type": "object", "properties": {"p": {"type": "string"}}}
        for ap, recorded in ((False, False), (True, True), ({"type": "string"}, "schema")):
            node = self.golden_node({**base, "additionalProperties": ap}, "$.thing")
            self.assertIn("additionalProperties", node, ap)
            self.assertEqual(node["additionalProperties"], recorded, ap)
        self.assertNotIn("additionalProperties", self.golden_node(base, "$.thing"))

    def test_additional_properties_reached_through_a_ref_is_recorded(self):
        self.assertIs(self.golden_node({"$ref": "#/$defs/Base"}, "$.thing")["additionalProperties"], False)


class CommittedTree(unittest.TestCase):
    """The committed pin, the committed schemas, the routes in the code and the written promise agree."""

    @classmethod
    def setUpClass(cls):
        cls.golden = vc.load_golden()
        cls.schemas = vc.load_schemas()
        cls.code = vc.routes_in_code()

    def test_the_committed_schemas_and_routes_break_no_pin(self):
        ps = vc.problems(self.golden, self.schemas, self.code)
        self.assertEqual([p for p in ps if p.kind == "BREAKING"], [], "a breaking change to a /v1 contract or route: a new major is a new file (AGENT-15)")

    def test_every_additive_change_is_recorded(self):
        ps = vc.problems(self.golden, self.schemas, self.code)
        self.assertEqual(ps, [], "an additive change must be recorded: python3 tools/contracts/v1_compat.py --write")

    def test_the_code_serves_the_routes_the_pin_lists_and_no_other(self):
        self.assertGreaterEqual(len(self.code), 7, "the scan found too few routes: it no longer reads the code")
        self.assertEqual(sorted(self.code), sorted(self.golden["routes"]))

    def test_every_contract_a_route_names_is_pinned(self):
        for route, c in self.golden["routes"].items():
            for member in ("request", "response"):
                for name in ([c[member]] if isinstance(c.get(member), str) else c.get(member, [])):
                    self.assertIn(name, self.golden["contracts"], f"{route} {member} {name}")

    def test_the_error_catalogue_is_pinned(self):
        for name in ("errors.v2.json", "errors.v3.json", "errors.v4.json"):
            self.assertIn(name, self.golden["contracts"])

    def test_the_golden_is_the_canonical_file(self):
        text = (ROOT / "contracts" / "v1-public-surface.json").read_text()
        self.assertEqual(text, vc.dumps(json.loads(text)))
        self.assertLess(len(text.encode()), 1_000_000, "a file over 1 MB is refused by the added-file check")


class WrittenPromise(unittest.TestCase):
    """docs/api/v1-compatibility.md says what the pin enforces, and invents no number."""

    @classmethod
    def setUpClass(cls):
        cls.doc = (ROOT / "docs" / "api" / "v1-compatibility.md").read_text()
        cls.golden = vc.load_golden()

    def test_it_names_every_pinned_contract_and_every_route(self):
        for name in self.golden["contracts"]:
            self.assertIn(name, self.doc, f"{name} is pinned but the promise does not name it")
        for route in self.golden["routes"]:
            self.assertIn(route, self.doc, f"{route} is pinned but the promise does not name it")

    def test_the_notice_period_is_a_founder_value_and_not_a_number(self):
        self.assertIn("[FOUNDER VALUE]", self.doc)
        section = self.doc.split("## The deprecation rule", 1)[1].split("\n## ", 1)[0]
        self.assertEqual(re.findall(r"\b\d+\s*(?:day|week|month|year)s?\b", section, re.I), [], "the SoT gives no notice period: it must stay a [FOUNDER VALUE]")

    def test_it_states_the_four_parts_of_the_deprecation_rule(self):
        section = self.doc.split("## The deprecation rule", 1)[1].split("\n## ", 1)[0].lower()
        for word in ("announce", "dual", "new major", "remov"):
            self.assertIn(word, section)

    def test_it_says_what_it_does_not_promise(self):
        self.assertIn("## What is not promised", self.doc)


if __name__ == "__main__":
    unittest.main()
