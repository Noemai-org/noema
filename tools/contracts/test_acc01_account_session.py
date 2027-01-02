"""ACC-01 (REQ-ACC-001, REQ-ACC-002; design v3.2 sections 6 and 13; INV-12, BD-05, AGENT-22).

What the two accounts contracts must never carry, and the one thing the schemas alone cannot say.
Synthetic fixtures only (AGENT-25).
"""
import json
import re
import unittest
from pathlib import Path

SCHEMAS = Path(__file__).resolve().parent.parent.parent / "contracts" / "schemas"
FORBIDDEN_MEMBERS = {"csrf", "token", "password", "synthetic", "decision", "grant_id", "grant", "approved", "approver", "tenant_name"}


def load(name):
    return json.loads((SCHEMAS / name).read_text(encoding="utf-8"))


class AccountsContractsTest(unittest.TestCase):
    def test_both_schemas_exist(self):
        for name in ("account-session.v1.json", "fresh-sign-in-proof.v1.json"):
            self.assertTrue((SCHEMAS / name).exists(), name)

    def test_no_member_a_page_or_an_agent_could_use_to_approve_or_to_borrow_a_session(self):
        # INV-12: identity comes only from the session. BD-05, AGENT-22: the accounts service asserts who a person is
        # and never approves, never sees a decision and never mints a grant (design 6, ruling closing A2440).
        for name in ("account-session.v1.json", "fresh-sign-in-proof.v1.json"):
            members = set(load(name)["properties"])
            self.assertFalse(members & FORBIDDEN_MEMBERS, (name, members & FORBIDDEN_MEMBERS))

    def test_the_proof_is_bound_to_one_action_and_one_session_and_is_single_use(self):
        proof = load("fresh-sign-in-proof.v1.json")
        for member in ("action_hash", "session_id", "origin", "expires_at", "signature", "single_use"):
            self.assertIn(member, proof["required"])
        self.assertEqual(proof["properties"]["single_use"]["const"], True)

    def test_the_proof_is_signed_by_the_accounts_identity_and_never_by_trust(self):
        key = load("fresh-sign-in-proof.v1.json")["properties"]["signature"]["properties"]["key_id"]["pattern"]
        self.assertTrue(re.search(key, "accounts.ed25519.1"))
        self.assertFalse(re.search(key, "trust.ed25519.1"))

    def test_the_session_has_the_four_roles_and_three_origins(self):
        s = load("account-session.v1.json")["properties"]
        self.assertEqual(set(s["roles"]["items"]["enum"]), {"administrator", "ops", "approver", "audit"})
        self.assertEqual(set(s["origin"]["enum"]), {"console", "developer", "website"})


if __name__ == "__main__":
    unittest.main()
