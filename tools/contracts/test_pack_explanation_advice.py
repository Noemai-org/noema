"""RES-03 (A790; REQ-RES-003; INV-14): `pack.v1` `explanation_advice` is a closed object with one optional member per classification of `enums.v1` `TransactionClassification`. The generated types
do not enforce `propertyNames`, so the closed shape is how a class outside the list is refused; this test keeps the members equal to the enum. All data is SYNTHETIC."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
SCHEMAS = ROOT / "contracts" / "schemas"


class ExplanationAdviceShape(unittest.TestCase):
    def test_the_members_are_exactly_the_transaction_classifications(self) -> None:
        pack = json.loads((SCHEMAS / "pack.v1.json").read_text(encoding="utf-8"))
        enum = json.loads((SCHEMAS / "enums.v1.json").read_text(encoding="utf-8"))["$defs"]["TransactionClassification"]["enum"]
        advice = pack["properties"]["explanation_advice"]
        self.assertEqual(list(advice["properties"]), enum)
        self.assertIs(advice["additionalProperties"], False)
        self.assertEqual({v["$ref"] for v in advice["properties"].values()}, {"#/$defs/AdviceCodes"})


if __name__ == "__main__":
    unittest.main()
