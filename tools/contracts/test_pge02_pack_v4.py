"""PGE-02, R43 (2 Jan 2027; AGENT-15): pack.v4 is pack.v3 plus a required `channels`, and is otherwise the same document. SYNTHETIC fixtures only (AGENT-25)."""
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
S = ROOT / "contracts" / "schemas"


def load(n):
    return json.loads((S / n).read_text())


class PackV4(unittest.TestCase):
    def test_it_is_pack_v3_plus_channels_and_nothing_else(self):
        v3, v4 = load("pack.v3.json"), load("pack.v4.json")
        self.assertEqual(v4["$id"], "https://contracts.noema.invalid/pack.v4.json")
        self.assertEqual(set(v4["properties"]) - set(v3["properties"]), {"channels"})
        self.assertEqual(set(v3["properties"]) - set(v4["properties"]), set())
        self.assertEqual(v4["required"], v3["required"] + ["channels"])
        self.assertEqual(v4["$defs"], v3["$defs"])
        for k in v3["properties"]:
            if k != "schema_version":
                self.assertEqual(v4["properties"][k], v3["properties"][k], k)
        self.assertEqual(v4["properties"]["schema_version"]["pattern"], "^4\\.[0-9]+$")

    def test_channels_is_required_has_no_default_and_is_closed(self):
        c = load("pack.v4.json")["properties"]["channels"]
        self.assertNotIn("default", c)
        self.assertEqual(c["minItems"], 1)
        self.assertTrue(c["uniqueItems"])
        self.assertEqual(c["items"]["enum"], ["agent", "apis", "web"])


if __name__ == "__main__":
    unittest.main()
