"""BEN-39 P2 (A1518; AGENT-15, AGENT-16): agent-ingress-settings.v1, the document that carries the Founder-owned agent settings.
The contract holds no value and no default: every member is required and none has a const or a default. SYNTHETIC values only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
MEMBERS = ["agent_token_lifetime_max_s", "proposal_signature_freshness_window_s", "proposal_signature_skew_s", "key_file_size_cap_bytes",
           "max_keys", "max_delegations", "max_delegation_depth", "replay_retention_s"]
DOC = {"schema_version": "1.0", "label": "SYNTHETIC", "agent_token_lifetime_max_s": 240, "proposal_signature_freshness_window_s": 40,
       "proposal_signature_skew_s": 10, "key_file_size_cap_bytes": 65536, "max_keys": 7, "max_delegations": 9, "max_delegation_depth": 1, "replay_retention_s": 61}


def errs(doc):
    return list(validator_for("agent-ingress-settings.v1", SCHEMAS, REGISTRY).iter_errors(doc))


class AgentIngressSettings(unittest.TestCase):
    def test_a_complete_document_is_valid(self):
        self.assertEqual(errs(DOC), [])

    def test_every_value_is_required(self):
        """A1518 (a): no default; a missing value is refused."""
        for m in MEMBERS:
            doc = dict(DOC)
            del doc[m]
            self.assertTrue(errs(doc), m)

    def test_every_value_is_a_positive_integer(self):
        for m in MEMBERS:
            for bad in (0, -1, 1.5, "1"):
                self.assertTrue(errs(dict(DOC, **{m: bad})), (m, bad))

    def test_the_contract_states_no_value(self):
        """A1518: the values live only in the decision record and the deployment configuration, never in a contract (AGENT-16)."""
        raw = json.loads((ROOT / "contracts" / "schemas" / "agent-ingress-settings.v1.json").read_text())
        for m in MEMBERS:
            spec = raw["properties"][m]
            self.assertFalse({"const", "default", "enum", "maximum", "examples"} & set(spec), m)

    def test_no_other_member(self):
        self.assertTrue(errs(dict(DOC, default_skew_s=1)))


if __name__ == "__main__":
    unittest.main()
