"""ENV-22 (A874, A878): the probes of Fineract's idempotency key (FINERACT-2096 among them), of a second undo, and of the adapter's two least-privilege roles. Offline, against the double of fake_fineract.py;
the real answers come from the `vellum-stack` run. Usage: python3 -I deploy/vellum/fineract/test_probe_keys.py"""
import re
import sys
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import probe_keys  # noqa: E402
import roles  # noqa: E402
from fake_fineract import FakeFineract  # noqa: E402
from fineract_client import FineractClient  # noqa: E402


def client(fake: FakeFineract, user: str = "admin") -> FineractClient:
    return FineractClient(fake.url, tenant="vellum_bank", user=user, password="synthetic-probe-pw", verify_tls=False)


class Keys(unittest.TestCase):
    def test_one_key_sent_at_once_by_many_is_counted_on_the_account_and_never_called_proven_safe(self) -> None:
        with FakeFineract() as f:
            got = probe_keys.concurrent_same_key(client(f), 1, rounds=2, width=4)
        self.assertEqual(got["status"], "not_reproduced")
        self.assertEqual([r["transactions"] for r in got["rounds"]], [1, 1])
        with FakeFineract(expire_idempotency=True) as f:
            got = probe_keys.concurrent_same_key(client(f), 1, rounds=1, width=4)
        self.assertEqual(got["status"], "gap")
        self.assertEqual(got["rounds"][0]["transactions"], 4)

    def test_a_server_error_in_the_race_is_a_gap(self) -> None:
        with FakeFineract(error_on_replay=True) as f:
            got = probe_keys.concurrent_same_key(client(f), 1, rounds=1, width=4)
        self.assertEqual(got["status"], "gap")
        self.assertIn("500", got["rounds"][0]["http"])

    def test_a_key_replayed_for_another_account_is_a_gap(self) -> None:
        with FakeFineract() as f:
            got = probe_keys.key_across_accounts(client(f), 1, 2)
        self.assertEqual((got["status"], got["second_account_written"]), ("gap", False))

    def test_a_key_of_noema_length_is_recorded_as_accepted_or_refused(self) -> None:
        with FakeFineract() as f:
            self.assertEqual(probe_keys.noema_length_key(client(f), 1)["status"], "proven")
        with FakeFineract(reject_deposits_with_key=True) as f:
            self.assertEqual(probe_keys.noema_length_key(client(f), 1)["status"], "gap")

    def test_a_second_undo_must_be_refused(self) -> None:
        with FakeFineract(refuse_second_undo=True) as f:
            self.assertEqual(probe_keys.second_undo(client(f), 1)["status"], "proven")
        with FakeFineract() as f:
            self.assertEqual(probe_keys.second_undo(client(f), 1)["status"], "gap")


class Roles(unittest.TestCase):
    def test_the_roles_hold_is_dated_today_so_a_later_transaction_cannot_refuse_it(self) -> None:
        """Run 47544949839: "date.can.not.be.before.last.transaction.date" was recorded as a permission gap."""
        sent: dict[str, str] = {}

        class Recording:
            def call(self, method: str, path: str, body: dict | None = None, key: str | None = None) -> tuple[int, dict]:
                if "holdAmount" in path:
                    sent["date"] = body["transactionDate"]
                return 200, {"resourceId": 1}

        probe_keys.role_scope(Recording(), Recording(), 1, 1)
        self.assertEqual(sent["date"], datetime.now(timezone.utc).strftime("%d %B %Y"))

    def test_a_refused_write_carries_fineracts_error_code(self) -> None:
        """Run 47544148817: the write user's hold answered 400 and the record did not say why."""

        class Refusing:
            def call(self, method: str, path: str, body: dict | None = None, key: str | None = None) -> tuple[int, dict]:
                if "holdAmount" in path:
                    return 400, {"errors": [{"parameterName": "amount", "userMessageGlobalisationCode": "synthetic.code"}], "developerMessage": "not kept"}
                return 200, {"resourceId": 1}

        got = probe_keys.role_scope(Refusing(), Refusing(), 1, 1)
        self.assertEqual(got["refusal_codes"], {"hold": ["synthetic.code"]})

    def test_the_write_role_is_exactly_the_four_permissions_and_holds_no_release(self) -> None:
        self.assertEqual(sorted(roles.WRITE_PERMISSIONS), ["DEPOSIT_SAVINGSACCOUNT", "HOLDAMOUNT_SAVINGSACCOUNT", "UNDOTRANSACTION_SAVINGSACCOUNT", "UPDATE_CLIENT"])
        self.assertEqual(sorted(roles.READ_PERMISSIONS), ["READ_CLIENT", "READ_SAVINGSACCOUNT"])
        self.assertFalse([p for p in roles.WRITE_PERMISSIONS + roles.READ_PERMISSIONS if "RELEASE" in p])

    def test_generated_passwords_meet_the_policy_of_the_pinned_source_and_differ(self) -> None:
        policy = re.compile(r"^(?!.*(.)\1)(?!.*\s)(?=.*\d)(?=.*[a-z])(?=.*[A-Z])(?=.*[^\w\s]).{12,50}$")
        made = {roles.new_password() for _ in range(200)}
        self.assertEqual(len(made), 200)
        self.assertTrue(all(policy.match(p) for p in made))

    def test_the_roles_are_created_and_the_passwords_go_only_to_files(self) -> None:
        with FakeFineract() as f, tempfile.TemporaryDirectory() as d:
            self.assertEqual(roles.create(client(f), Path(d)), [])
            files = sorted(p.name for p in Path(d).iterdir())
            self.assertEqual(files, ["adapter-read.password", "adapter-write.password"])
            self.assertEqual(f.role_permissions["vellum-adapter-write"], sorted(roles.WRITE_PERMISSIONS))

    def test_the_write_role_is_read_back_and_must_hold_exactly_the_four(self) -> None:
        with FakeFineract() as f, tempfile.TemporaryDirectory() as d:
            self.assertEqual(roles.create(client(f), Path(d)), [])
            self.assertEqual(f.reads_of_roles(), 2)
        with FakeFineract() as f, tempfile.TemporaryDirectory() as d:
            f.extra_grants = ["RELEASEAMOUNT_SAVINGSACCOUNT"]
            failures = roles.create(client(f), Path(d))
            self.assertEqual(len(failures), 2, failures)
            self.assertIn("vellum-adapter-write: holds", failures[0])

    def test_no_probe_of_the_write_role_calls_a_release(self) -> None:
        # A878: releaseAmount is called with the bench admin credential only (probe.py), never with the adapter's credential.
        self.assertNotIn("releaseamount", (HERE / "probe_keys.py").read_text(encoding="utf-8").lower())

    def test_the_write_role_is_probed_for_what_it_may_and_may_not_do(self) -> None:
        with FakeFineract(forbid={"writer": ("withdrawal",), "reader": ("deposit",)}, refuse_second_undo=True) as f:
            got = probe_keys.role_scope(client(f, "writer"), client(f, "reader"), 1, 1)
        self.assertEqual(got["status"], "proven", got)
        with FakeFineract() as f:
            got = probe_keys.role_scope(client(f, "writer"), client(f, "reader"), 1, 1)
        self.assertEqual(got["status"], "gap")


if __name__ == "__main__":
    unittest.main()
