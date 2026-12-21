"""GW1 (A1377, N3; REQ-CAP-006; INV-02, INV-14): a pack's sealed-fact declaration is exactly what trust/sealedfacts.Load reads, and it names a source and String members the pack's own descriptors declare. SYNTHETIC data."""
import copy
import json
import unittest
from pathlib import Path

from tools.packcheck import checks

ROOT = Path(__file__).resolve().parents[2]
DECL = json.loads((ROOT / "packs/acct/limits/sealed_facts.json").read_text())
PACK = json.loads((ROOT / "packs/acct_v1.json").read_text())


def problems(edit, pack=PACK) -> list:
    doc = copy.deepcopy(DECL)
    edit(doc)
    return checks.check_sealed_facts(doc, pack)


class SealedFactsDeclaration(unittest.TestCase):
    def test_the_shipped_declaration_passes(self) -> None:
        self.assertEqual(problems(lambda d: None), [])

    def test_an_unknown_member_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d.update(extra=1)))
        self.assertTrue(problems(lambda d: d["facts"][0].update(extra=1)))

    def test_a_source_the_pack_does_not_declare_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d.update(source="acct.src.nowhere")))

    def test_a_field_the_source_does_not_declare_or_that_is_not_a_string_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d["facts"][0].update(field="no_such_field")))
        self.assertTrue(problems(lambda d: d["facts"][0].update(field="status")))

    def test_an_unknown_form_a_repeated_name_or_a_reserved_name_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d["facts"][0].update(form="md5")))
        self.assertTrue(problems(lambda d: d["facts"][1].update(name=d["facts"][0]["name"])))
        self.assertTrue(problems(lambda d: d["facts"][0].update(name="original_magnitude")))

    def test_no_facts_is_refused(self) -> None:
        self.assertTrue(problems(lambda d: d.update(facts=[])))


if __name__ == "__main__":
    unittest.main()
