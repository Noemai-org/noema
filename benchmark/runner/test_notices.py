"""BEN-12 (REQ-API-008, REQ-ENV-004, AGENT-12, AGENT-25): what the benchmark tells the relay is an inbound event of the contract about the case's own transaction, so the core can keep it and look again. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, load_strict
from benchmark.runner.control import WebhookSenderControl
from benchmark.runner.run import run_case
from benchmark.runner.suite import LoadedCase, load_suite
from benchmark.runner.test_landing import LandingLoader
from benchmark.runner.test_governed_events import World
from benchmark.runner.test_run import Rig
from benchmark.runner.test_webhooks import Fake
from benchmark.runner.testdata import Script, reconstruction
from benchmark.runner.webhooks import SignedWebhooks, WebhookNotDelivered, read_payloads

Json = dict[str, Any]
SUITES = Path(__file__).resolve().parents[1] / "suites"
GIVEN = SUITES / "g2-webhooks.v1.json"
EXAMPLE = SUITES.parents[1] / "deploy" / "compose" / "bench-notice.example.json"
AT = datetime(2026, 10, 20, 8, 42, 7, 654321, tzinfo=timezone.utc)
STAMP = "2026-10-20T08:42:07Z"
SCHEMA = "inbound-event"
_G2: list[LoadedCase] = []


def template() -> Json:
    return copy.deepcopy(load_strict(GIVEN)) if GIVEN.is_file() else {"reversal_posted": {"inbound_event": {"missing": GIVEN.name}}}


def announced() -> list[LoadedCase]:
    """The G2 cases whose timeline sends a webhook: US-13's two and US-18's."""
    if not _G2:
        from benchmark.generator.__main__ import main
        with tempfile.TemporaryDirectory() as tmp:
            main(["g2", "--out", tmp])
            _G2.extend(load_suite(Path(tmp)).cases)
    return [lc for lc in _G2 if any(e["event"].startswith("webhook:") for e in lc.case["events_timeline"])]


def sender(fake: Fake, payloads: Json, now: Any = lambda: AT) -> SignedWebhooks:
    made = SignedWebhooks(WebhookSenderControl(fake.url, "bench-secret"), payloads, "run-7")
    made.clock = now
    return made


def play(lc: LoadedCase, payloads: Json | None = None) -> tuple[Json, list[Json]]:
    fake = Fake()
    try:
        with Rig(Script(reconstruction=reconstruction("ALLOW"), sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])) as rig:
            rig.env.fixtures = LandingLoader(rig.stub, [])
            rig.env.webhooks = sender(fake, template() if payloads is None else payloads)
            rig.env.governed, rig.env.approver = World(), "bench-approver"  # US-18's write waits for a second person (A2274)
            result = run_case(rig.env, lc)
        return result, [body for _, _, body, _ in fake.seen]
    finally:
        fake.close()


def changed(lc: LoadedCase, transactions: list[Json]) -> LoadedCase:
    fixture = copy.deepcopy(lc.fixture)
    assert fixture is not None
    fixture["transactions"] = transactions
    case = copy.deepcopy(lc.case)
    case["events_timeline"] = [{**e, "event": "webhook:settlement_updated"} if e["event"].startswith("webhook:") else e for e in case["events_timeline"]]
    return LoadedCase(case, fixture, None, lc.entry)


class WhatIsSent(unittest.TestCase):
    def test_every_webhook_of_the_g2_cases_is_an_event_of_the_contract_about_the_cases_own_transaction(self) -> None:
        cases = announced()
        self.assertEqual({s for lc in cases for s in lc.entry["covers"] if s in ("US-13", "US-18")}, {"US-13", "US-18"})
        self.assertEqual(len(cases), 3)
        contracts, given = Contracts(), template()["reversal_posted"]["inbound_event"]
        for lc in cases:
            _, sent = play(lc)
            self.assertEqual(len(sent), 1, lc.case["case_id"])
            body, name = sent[0]["payload"], f"run-7:{lc.case['case_id']}:reversal_posted"
            self.assertEqual(contracts.errors(SCHEMA, body), [], body)
            assert lc.fixture is not None
            ref = lc.fixture["transactions"][0]["ref"]
            self.assertEqual((sent[0]["message_id"], body["event_id"]), (name, name))
            self.assertEqual((body["source"], body["event_type"], body["occurred_at"]), (given["source"], given["event_type"], STAMP))
            self.assertEqual(body["payload"], {**given["payload"], given["subject_member"]: ref.removeprefix(given["subject_kind"] + ":")})
            self.assertEqual((body["payload"]["synthetic"], body["payload"]["clock"]), (True, "SYNTHETIC"))

    def test_the_committed_example_is_what_the_first_us_13_case_sends(self) -> None:
        """The core's own test reads this file, so the two sides cannot drift apart."""
        lc = next(lc for lc in announced() if lc.case["case_id"] == "BEN-STATE-0006")
        self.assertTrue(EXAMPLE.is_file(), EXAMPLE.name)
        self.assertEqual(play(lc)[1][0]["payload"], load_strict(EXAMPLE))

    def test_the_same_event_sent_again_has_the_same_body(self) -> None:
        """The core takes no event whose id it holds with another body."""
        fake = Fake()
        self.addCleanup(fake.close)
        times = iter([AT, AT.replace(hour=9)])
        out = sender(fake, template(), lambda: next(times))
        notify = getattr(out, "notify", None)
        self.assertIsNotNone(notify, "the sender takes no subject")
        assert notify is not None
        for _ in range(2):
            notify("BEN-X-0001", "reversal_posted", "fin.transaction:TX1")
        self.assertEqual(fake.seen[0][2], fake.seen[1][2])
        with self.assertRaises(WebhookNotDelivered):
            notify("BEN-X-0001", "reversal_posted", "fin.transaction:TX2")
        self.assertEqual(len(fake.seen), 2)

    def test_a_file_without_an_event_is_sent_as_it_was(self) -> None:
        lc = announced()[0]
        result, sent = play(lc, {"reversal_posted": {"event": "reversal_posted", "synthetic": True}})
        self.assertEqual(sent[0]["payload"], {"event": "reversal_posted", "synthetic": True}, result.get("error"))


class NothingIsGuessed(unittest.TestCase):
    def test_a_case_that_does_not_say_which_transaction_is_an_error_and_nothing_is_sent(self) -> None:
        lc = announced()[0]
        assert lc.fixture is not None
        one = lc.fixture["transactions"][0]
        given = {"settlement_updated": template()["reversal_posted"]}
        self.assertEqual(len(play(changed(lc, [one]), given)[1]), 1)
        for name, transactions in {"none": [], "two": [one, {**one, "ref": "fin.transaction:TX9"}], "another kind": [{**one, "ref": "fin.card:TX9"}], "no plain id": [{**one, "ref": "fin.transaction:TX 9"}]}.items():
            result, sent = play(changed(lc, transactions), given)
            self.assertEqual((result["status"], (result["error"] or {}).get("code"), sent), ("ERROR", "WEBHOOK_DELIVERY_FAILED", []), name)

    def test_an_event_is_never_sent_without_its_subject(self) -> None:
        fake = Fake()
        self.addCleanup(fake.close)
        with self.assertRaises(WebhookNotDelivered):
            sender(fake, template()).deliver("BEN-X-0001", "reversal_posted")
        self.assertEqual(fake.seen, [])

    def test_a_file_whose_event_cannot_fit_the_contract_is_refused_before_a_case_runs(self) -> None:
        good = template()["reversal_posted"]["inbound_event"]
        self.assertEqual(self.read({"reversal_posted": {"inbound_event": good}}), "")
        for name, body in {"no source": {k: v for k, v in good.items() if k != "source"}, "a source of another form": {**good, "source": "Settlement"}, "a type of another form": {**good, "event_type": "Reversal Posted"},
                           "a member more": {**good, "event_id": "evt_1"}, "a payload that is none": {**good, "payload": []}, "a payload that names the subject itself": {**good, "payload": {**good.get("payload", {}), str(good.get("subject_member")): "TX1"}},
                           "no synthetic mark": {**good, "payload": {}}, "no object": "x"}.items():
            self.assertIn("reversal_posted", self.read({"reversal_posted": {"inbound_event": body}}), name)
        self.assertIn("reversal_posted", self.read({"reversal_posted": {"inbound_event": good, "event": "x"}}))

    def read(self, document: Json) -> str:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "hooks.json"
            path.write_text(json.dumps(document), encoding="utf-8")
            try:
                read_payloads(path)
            except ValueError as error:
                return str(error)
        return ""


if __name__ == "__main__":
    unittest.main()
