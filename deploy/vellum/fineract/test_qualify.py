"""The kit-to-adapter bridge of the Fineract qualification (ENV-22; BEN-38; INV-37, INV-38). It checks only the translation: the shapes sent to the shim, the harness's own view of the target and the controls
the target cannot offer. The shim and Fineract here are stand-ins; the qualification itself runs only against the live stack. Usage: python3 -I deploy/vellum/fineract/test_qualify.py"""
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import qualify  # noqa: E402

KEY = re.compile(r"\Aidk_v1_[0-9a-f]{64}\Z")


class Shim:
    def __init__(self) -> None:
        self.calls: list[tuple[str, dict]] = []
        self.corrections: list[dict] = []

    def __call__(self, op: str, request: dict | None = None) -> dict:
        self.calls.append((op, request or {}))
        if op == "describe":
            return {"commands": [], "status_read": {"consistency": "EVENTUAL", "lag_bound_seconds": 7}, "other_writers": []}
        if op == "read_state":
            return {"version_token": "v1", "state": {}, "corrections": list(self.corrections)}
        if op == "apply":
            self.corrections.append({"idempotency_key": request["idempotency_key"]})
            return {"result": "APPLIED"}
        return {"result": "NOT_YET_KNOWN"}


class Admin:
    """Answers the admin REST calls the target's own view uses."""

    def __init__(self) -> None:
        self.transactions: list[dict] = []
        self.next = 10
        self.sent: list[tuple[str, str, dict | None]] = []

    def call(self, method: str, path: str, body: dict | None = None) -> tuple[int, dict]:
        self.sent.append((method, path, body))
        self.next += 1
        if method == "GET":
            return 200, {"transactions": self.transactions}
        return 200, {"resourceId": self.next, "savingsId": self.next}


def target(command: str = "vellum.cmd.credit_back") -> tuple["qualify.FineractTarget", Shim, Admin]:
    shim, admin = Shim(), Admin()
    return qualify.FineractTarget(shim, admin, product_id=1, client_id=2, command=command), shim, admin


class Translation(unittest.TestCase):
    def test_describe_reaches_the_kit_as_the_contract_says_it(self) -> None:
        t, _, _ = target()
        got = t.describe()
        self.assertEqual(got["status_read"], {"consistency": "EVENTUAL", "lag_bound_seconds": 7})
        self.assertNotIn("consistency", got)

    def test_the_kits_short_keys_become_noema_keys_and_come_back(self) -> None:
        t, shim, _ = target()
        s = t.new_subject()
        self.assertEqual(t.apply(s, t.command, "k-one", "v1", "o-one")["result"], "APPLIED")
        sent = shim.calls[-1][1]
        self.assertRegex(sent["idempotency_key"], KEY)
        self.assertEqual(sent["subject_ref"], s)
        self.assertEqual(sent["params"], {"subject_ref": s, "amount_minor": 100, "currency": "NGN", "original_ref": "o-one"})
        self.assertEqual(sent["expected_version"], "v1")
        self.assertEqual([c["idempotency_key"] for c in t.read_state(s)["corrections"]], ["k-one"])
        t.find_effect("k-one")
        self.assertEqual(shim.calls[-1][1]["idempotency_key"], sent["idempotency_key"])
        self.assertEqual(shim.calls[-1][1]["subject_ref"], s)

    def test_a_hold_carries_no_original(self) -> None:
        t, shim, _ = target("vellum.cmd.place_hold")
        s = t.new_subject()
        t.apply(s, t.command, "k-one", "v1", "o-one")
        self.assertNotIn("original_ref", shim.calls[-1][1]["params"])

    def test_two_runs_never_share_a_key(self) -> None:
        self.assertNotEqual(target()[0].noema_key("k-dedup"), target()[0].noema_key("k-dedup"))

    def test_true_effects_counts_only_this_kits_live_transactions_from_the_admins_view(self) -> None:
        t, _, admin = target()
        s = t.new_subject()
        t.apply(s, t.command, "k-one", "v1", "o-one")
        mine = t.noema_key("k-one")
        admin.transactions = [{"externalId": mine, "reversed": False}, {"externalId": mine, "reversed": True}, {"externalId": "someone-else", "reversed": False}, {}]
        self.assertEqual(t.true_effects(s), 1)

    def test_what_the_target_cannot_do_is_unsupported_never_assumed(self) -> None:
        t, _, _ = target()
        for control in (t.fail_next_midway, t.lie_on_next, t.release_in_flight, lambda: t.hold_in_flight("s", "c", "k")):
            with self.assertRaises(qualify.Unsupported):
                control()

    def test_the_other_writers_and_the_hold_go_through_the_admin_credential(self) -> None:
        t, shim, admin = target()
        s = t.new_subject()
        before = len(shim.calls)
        self.assertTrue(t.write_as("staff", s))
        t.place_hold(s)
        self.assertEqual(len(shim.calls), before)
        paths = [p for m, p, _ in admin.sent if m == "POST"]
        self.assertIn("command=deposit", paths[-2])
        self.assertIn("command=holdAmount", paths[-1])
        self.assertFalse(any("releaseAmount" in p for p in paths))

    def test_a_key_reused_on_another_account_must_not_be_reported_as_applied(self) -> None:
        """A885: Fineract answers success and writes nothing there; the adapter reports unknown. The probe goes through the adapter."""
        for second, ok in (("TRANSPORT_UNKNOWN", True), ("APPLIED", False), ("DUPLICATE", False)):
            t, shim, _ = target()
            answers = iter(["APPLIED", second])

            def answering(op: str, request: dict | None = None, answers: object = answers) -> dict:
                return {"result": next(answers)} if op == "apply" else shim(op, request)

            t.shim = answering
            got = qualify.cross_account_reuse(t, t.command)
            self.assertEqual((got["second"], got["second_account_effects"], got["ok"]), (second, 0, ok), second)

    def test_an_undo_aimed_at_a_hold_is_refused_and_the_hold_stays(self) -> None:
        """A925: an undo of a hold answered 200 and released it (run 47583361788), so the adapter must refuse it. The probe goes through the adapter."""
        for answer, ok in (("REFUSED", True), ("APPLIED", False)):
            t, shim, admin = target("vellum.cmd.place_hold")
            admin.transactions = [{"id": 77, "externalId": t.noema_key("k-undo-hold"), "reversed": False, "transactionType": {"amountHold": True}}]
            sent: list[dict] = []

            def answering(op: str, request: dict | None = None, answer: str = answer) -> dict:
                if op == "apply" and (request or {}).get("command") == qualify.UNDO_COMMAND:
                    sent.append(request or {})
                    return {"result": answer}
                return shim(op, request)

            t.shim = answering
            got = qualify.undo_of_a_hold(t)
            self.assertEqual(sent[0]["params"], {"subject_ref": sent[0]["subject_ref"], "transaction_id": 77})
            self.assertEqual((got["result"], got["ok"]), (answer, ok), answer)

    def test_a_second_undo_of_one_posting_is_refused_with_either_version(self) -> None:
        """A940: Fineract answers a second undo with success, so the adapter must refuse it. The probe goes through the adapter."""
        for again, ok in (("REFUSED", True), ("APPLIED", False), ("VERSION_CONFLICT", False)):
            t, shim, admin = target()
            admin.transactions = [{"id": 88, "externalId": t.noema_key("k-second-undo"), "reversed": False, "transactionType": {"deposit": True}}]
            sent: list[dict] = []

            def answering(op: str, request: dict | None = None, again: str = again) -> dict:
                if op == "apply" and (request or {}).get("command") == qualify.UNDO_COMMAND:
                    sent.append(request or {})
                    admin.transactions[0]["reversed"] = True
                    return {"result": "APPLIED" if len(sent) == 1 else again}
                if op == "read_state":
                    return {"version_token": f"v{len(sent)}", "state": {}, "corrections": []}
                return shim(op, request)

            t.shim = answering
            got = qualify.second_undo(t)
            self.assertEqual([r["params"]["transaction_id"] for r in sent], [88, 88, 88])
            self.assertEqual([r["expected_version"] for r in sent], ["v0", "v1", "v0"])
            self.assertEqual(len({r["idempotency_key"] for r in sent}), 3)
            self.assertEqual((got["first"], got["again_current_version"], got["again_older_version"], got["ok"]), ("APPLIED", again, again, ok), again)

    def test_a_key_reused_with_another_payload_is_a_missing_guarantee_and_forces_tier_c(self) -> None:
        """A925: the probe's finding goes on the qualification record."""
        record = {"observations": {}, "record": {"tier": "B", "missing_guarantees": ["NO_PER_ORIGINAL_RULE"]}}
        gap = {"endpoints": {"idempotency_conflict": {"status": "gap"}}}
        got = qualify.with_payload_gap(record, gap)
        self.assertEqual(got["record"]["missing_guarantees"], ["NO_PER_ORIGINAL_RULE", "NO_PAYLOAD_BINDING"])
        self.assertEqual(got["record"]["tier"], "C")
        self.assertEqual(qualify.with_payload_gap(got, gap)["record"]["missing_guarantees"].count("NO_PAYLOAD_BINDING"), 1)
        for other in ({"endpoints": {"idempotency_conflict": {"status": "proven"}}}, {"endpoints": {}}, {}):
            self.assertEqual(qualify.with_payload_gap(record, other), record, other)

    def test_a_shim_error_stops_the_run(self) -> None:
        with self.assertRaises(RuntimeError):
            qualify.checked({"shim_error": "no"})


if __name__ == "__main__":
    unittest.main()
