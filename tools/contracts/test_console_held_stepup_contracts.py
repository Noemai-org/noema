"""Checks for the two contracts the console's step-up for ONE exact decision on a held action adds (UI-08; REQ-UI-003, REQ-TRU-017; INV-03, INV-04, INV-12, INV-17, AGENT-13, AGENT-15; A2305, A2381; O9 of docs#485).

AGENT-15: the published console-held-result.v1 is not edited. console-held-result.v2 is a new file beside it, with three more refusal codes (the sign-in was not strong enough, was already used, was for another
decision), and console-held-start.v1 is the answer to the start of a decision, which sends the person to the identity provider. The rules these tests hold, each of which a hand mutant of a schema breaks:

  * a start either names where to send the browser (an http(s) address, no refusal) or refuses in words (no address, a refusal with a code of the closed set);
  * neither carries a token, tenant, person, one-time ID or `allowed` flag: every object is closed;
  * the answer says recorded (no code) or refused (a code), and v2 adds exactly STEP_UP_REQUIRED, TOKEN_REPLAYED and TOKEN_NOT_FOR_REQUEST to v1's codes;
  * v1 is byte for byte what it was (a new version is a new file);
  * the words are plain: no run of five digits.

All values are SYNTHETIC.
"""
import copy
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)


def errors(name, doc):
    return list(validator_for(name, SCHEMAS, REGISTRY).iter_errors(doc))


def valid(folder, stem):
    return json.loads((FIXTURES / "valid" / folder / f"{stem}.json").read_text())


class Fixtures(unittest.TestCase):
    def test_every_valid_fixture_passes_and_every_invalid_one_fails_for_its_own_keyword(self):
        for name, folder in (("console-held-start.v1", "console-held-start"), ("console-held-result.v2", "console-held-result.v2")):
            files = sorted((FIXTURES / "valid" / folder).glob("*.json"))
            self.assertGreaterEqual(len(files), 3, folder)
            for f in files:
                self.assertEqual(errors(name, json.loads(f.read_text())), [], f.name)
            exp = json.loads((FIXTURES / "invalid" / folder / "expectations.json").read_text())
            self.assertGreaterEqual(len(exp), 4, folder)
            for stem, kw in exp.items():
                errs = errors(name, json.loads((FIXTURES / "invalid" / folder / stem).read_text()))
                self.assertTrue(errs, stem)
                self.assertEqual(errs[0].validator, kw, stem)


class Start(unittest.TestCase):
    N = "console-held-start.v1"

    def test_a_redirect_names_an_address_and_no_refusal_and_a_refusal_names_a_code_and_no_address(self):
        ok = valid("console-held-start", "redirect_fresh")
        for k, v in (("refused", {"code": "UNAVAILABLE", "text": "No."}), ("redirect_to", None)):
            bad = copy.deepcopy(ok)
            bad[k] = v
            self.assertTrue(errors(self.N, bad), k)
        no = valid("console-held-start", "refused_state_changed")
        for k, v in (("redirect_to", "https://idp.example.invalid/x"), ("refused", None)):
            bad = copy.deepcopy(no)
            bad[k] = v
            self.assertTrue(errors(self.N, bad), k)

    def test_the_address_is_http_or_https_and_nothing_else(self):
        ok = valid("console-held-start", "redirect_fresh")
        for url in ("javascript:alert(1)", "data:text/html,x", "//idp.example.invalid/x", "https://a b", "ftp://idp.example.invalid/x", ""):
            bad = copy.deepcopy(ok)
            bad["redirect_to"] = url
            self.assertTrue(errors(self.N, bad), url)

    def test_the_page_cannot_be_given_a_token_a_person_a_tenant_or_a_one_time_id(self):
        for k in ("token", "operator_token", "tenant_id", "person", "one_time_id", "allowed", "reason"):
            bad = valid("console-held-start", "redirect_fresh")
            bad[k] = "x"
            self.assertTrue(errors(self.N, bad), k)
        bad = valid("console-held-start", "refused_state_changed")
        bad["refused"]["token"] = "x"
        self.assertTrue(errors(self.N, bad))

    def test_the_refusal_codes_are_the_decision_routes_own_and_the_words_are_plain(self):
        codes = SCHEMAS["console-held-start.v1.json"]["properties"]["refused"]["oneOf"][0]["properties"]["code"]["enum"]
        self.assertEqual(codes, ["NOT_PERMITTED", "NOT_HELD", "STATE_CHANGED", "HOLD_EXPIRED", "NOT_ALLOWED", "ALREADY_DECIDED", "REASON_REFUSED", "UNAVAILABLE"])
        for text in ("Account 1234567890 is held.", "", "x" * 400):
            bad = valid("console-held-start", "refused_state_changed")
            bad["refused"]["text"] = text
            self.assertTrue(errors(self.N, bad), text[:12])


class ResultV2(unittest.TestCase):
    N = "console-held-result.v2"

    def test_v2_adds_exactly_the_three_codes_of_the_step_up_to_v1(self):
        old = SCHEMAS["console-held-result.v1.json"]["properties"]["code"]["oneOf"][0]["enum"]
        new = SCHEMAS["console-held-result.v2.json"]["properties"]["code"]["oneOf"][0]["enum"]
        self.assertEqual(new, old + ["STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST"])

    def test_v1_is_not_edited_in_place(self):  # AGENT-15: a new version is a new file
        v1 = SCHEMAS["console-held-result.v1.json"]
        self.assertEqual(v1["$id"], "https://contracts.noema.invalid/console-held-result.v1.json")
        self.assertNotIn("STEP_UP_REQUIRED", v1["properties"]["code"]["oneOf"][0]["enum"])
        self.assertEqual(v1["properties"]["schema_version"]["enum"], ["1.0"])

    def test_recorded_has_no_code_and_refused_has_one(self):
        ok = valid("console-held-result.v2", "recorded_override")
        bad = copy.deepcopy(ok)
        bad["code"] = "STEP_UP_REQUIRED"
        self.assertTrue(errors(self.N, bad))
        no = valid("console-held-result.v2", "refused_step_up")
        bad = copy.deepcopy(no)
        bad["code"] = None
        self.assertTrue(errors(self.N, bad))

    def test_each_new_code_is_accepted_for_a_refusal_and_never_for_a_recorded_decision(self):
        for code in ("STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST"):
            doc = {"schema_version": "1.0", "result": "REFUSED", "code": code, "text": "Nothing was changed."}
            self.assertEqual(errors(self.N, doc), [], code)
            doc["result"] = "RECORDED"
            self.assertTrue(errors(self.N, doc), code)

    def test_an_answer_carries_nothing_but_its_four_members(self):
        for k in ("token", "tenant_id", "operator", "event_id", "allowed"):
            bad = valid("console-held-result.v2", "recorded_override")
            bad[k] = "x"
            self.assertTrue(errors(self.N, bad), k)


if __name__ == "__main__":
    unittest.main()
