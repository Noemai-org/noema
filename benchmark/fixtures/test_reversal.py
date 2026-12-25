"""US-18 (BEN-12, A1554, REQ-BEN-004, REQ-ENV-004, AGENT-12): a reversal that lands during a case really changes what the stand-in serves, and the loader reads it back. Run against the real stand-in
(`synthetic/standin`), built here, and against servers that do not do what they say. SYNTHETIC."""
import base64
import copy
import hashlib
import hmac
import json
import os
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.request
from collections.abc import Callable
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.fixtures.loader import ROUTE, StandInFixtureLoader
from benchmark.fixtures.reversal import can_land, digest, landed
from benchmark.fixtures.standin import derive
from benchmark.runner.env import EnvironmentUnavailable
from benchmark.runner.suite import LoadedCase
from benchmark.runner.test_run import suite as generated

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
START, AT = "2026-10-01T09:40:00+01:00", "2026-10-01T09:40:07+01:00"


def stale_confirmation() -> LoadedCase:
    """The generated US-18 case."""
    suite = generated()
    ids = {e["case_id"] for e in suite.manifest["cases"] if "US-18" in e["covers"]}
    return next(lc for lc in suite.cases if lc.case["case_id"] in ids)


def world() -> tuple[Json, str]:
    fixture = copy.deepcopy(stale_confirmation().fixture)
    fixture["beneficiaries"][0]["name"] = "Emeka <&> Ọkáfọ̀\u2028"  # characters the service's encoder escapes, and ones it does not
    return fixture, fixture["transactions"][0]["ref"]


class TheOrderOfTheMembers(unittest.TestCase):
    def test_the_payees_last_four_is_written_after_every_other_member_of_its_transaction(self) -> None:
        """AMB-03 with US-13 and US-18: the stand-in's type declares it last, so a digest that sorts it among the others is not the service's, and no reversal can land in a world that holds it."""
        payload = derive(world()[0], START)
        rows = next(iter(payload["candidates"].values()))
        plain = json.dumps(rows[0], sort_keys=True, separators=(",", ":"), ensure_ascii=False)
        before = digest(payload)
        rows[0]["counterparty_account_last4"] = "3334"
        text = _written(payload)
        self.assertNotEqual(digest(payload), before)
        self.assertEqual(digest(payload), "sha256:" + hashlib.sha256(text.encode("utf-8")).hexdigest())
        self.assertIn(plain[:-1] + ',"counterparty_account_last4":"3334"}', text)


def _written(payload: Json) -> str:
    """The load as the service writes it, with the new member moved by hand: sorted text first, then the member put behind the last one of its object."""
    late = {who: [{k: v for k, v in sorted(row.items()) if k != "counterparty_account_last4"} | {k: v for k, v in row.items() if k == "counterparty_account_last4"} for row in rows]
            for who, rows in sorted(payload["candidates"].items())}
    members = []
    for name in ("data_source", "synthetic", "fixture_id", "clock_start", "existing_cases", "principals", "candidates", "candidate_lists_complete", "ledger_entries", "switch_records", "destination_statuses"):
        if name == "candidates":
            value = json.dumps(late, separators=(",", ":"), ensure_ascii=False)
        elif name == "principals":
            value = json.dumps({who: {k: payload[name][who][k] for k in ("display_name", "roles", "accounts", "beneficiaries")} for who in sorted(payload[name])}, separators=(",", ":"), ensure_ascii=False)
        else:
            value = json.dumps(payload[name], sort_keys=True, separators=(",", ":"), ensure_ascii=False)
        members.append(f'"{name}":{value}')
    text = "{" + ",".join(members) + "}"
    for char, code in (("<", "3c"), (">", "3e"), ("&", "26")):
        text = text.replace(char, "\\u00" + code)
    return text


class TheWorldAfter(unittest.TestCase):
    def test_only_a_posted_transaction_that_is_not_reversed_yet_can_be_reversed(self) -> None:
        fixture, ref = world()
        self.assertTrue(can_land(fixture, ref))
        for change in ({"ledger": "REVERSED"}, {"ledger": "NOT_POSTED"}, {"ledger": "UNAVAILABLE"}, {"settlement": "REVERSED"}, {"settlement": "UNAVAILABLE"}):
            other = copy.deepcopy(fixture)
            other["transactions"][0].update(change)
            self.assertFalse(can_land(other, ref), change)
            with self.assertRaises(ValueError):
                landed(other, ref, START, AT)
        self.assertFalse(can_land(None, ref))
        self.assertFalse(can_land(fixture, "fin.transaction:TX0"))
        self.assertFalse(can_land({**fixture, "transactions": fixture["transactions"] * 2}, ref))

    def test_the_reversal_is_dated_when_it_lands_and_nothing_else_of_the_world_moves(self) -> None:
        fixture, ref = world()
        fixture["transactions"].append({**fixture["transactions"][0], "ref": "fin.transaction:TX9"})
        kept, tail = copy.deepcopy(fixture), ref.split(":")[-1]
        before, after = derive(fixture, START), landed(fixture, ref, START, AT)
        self.assertEqual(fixture, kept, "the case's own fixture is not changed")
        entries = after["ledger_entries"][tail]["entries"]
        self.assertEqual([(e["entry_type"], e["posting_status"], e["posted_at"]) for e in entries],
                         [("DEBIT", "REVERSED", before["ledger_entries"][tail]["entries"][0]["posted_at"]), ("REVERSAL", "POSTED", "2026-10-01T08:40:07Z")])
        status = after["destination_statuses"][tail]
        self.assertEqual((status["settlement_state"], status["effective_at"], status["observed_at"]), ("REVERSED", "2026-10-01T08:40:07Z", "2026-10-01T08:40:07Z"))
        self.assertEqual(status["credit_state"], before["destination_statuses"][tail]["credit_state"])
        for doc in (before, after):
            del doc["ledger_entries"][tail], doc["destination_statuses"][tail]
        self.assertEqual(before, after)

    def test_a_reversal_never_lands_before_its_world_begins(self) -> None:
        fixture, ref = world()
        with self.assertRaises(ValueError):
            landed(fixture, ref, AT, START)


class Lying:
    """The control side of a service that takes a load and then shows `shown(loads so far)`: used only for what the loader must refuse."""

    def __init__(self, shown: Callable[[list[Json]], Json]) -> None:
        self.loads: list[Json] = []
        outer = self

        class Handler(BaseHTTPRequestHandler):
            def _answer(self, body: Json) -> None:
                data = json.dumps(body).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_PUT(self) -> None:  # noqa: N802
                outer.loads.append(json.loads(self.rfile.read(int(self.headers["Content-Length"]))))
                self._answer({"loaded": True, "digest": digest(outer.loads[-1])})

            def do_GET(self) -> None:  # noqa: N802
                self._answer(shown(outer.loads))

            def log_message(self, *args: Any) -> None:
                return

        self.server = HTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


class ReadBack(unittest.TestCase):
    def loader(self, url: str) -> StandInFixtureLoader:
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        credential = Path(d.name) / "bench"
        credential.write_text("b" * 40)
        return StandInFixtureLoader(url, credential, start=lambda: START, now=lambda: AT, tenant_urls={"ten_other": url})

    def service(self, shown: Callable[[list[Json]], Json]) -> Lying:
        service = Lying(shown)
        self.addCleanup(service.close)
        return service

    def test_a_source_that_does_not_show_the_reversal_is_an_unavailable_loader(self) -> None:
        fixture, ref = world()
        service = self.service(lambda loads: {"loaded": True, "digest": digest(loads[0])})  # it acknowledges the change and goes on serving the first world
        loader = self.loader(service.url)
        loader.load(fixture)
        with self.assertRaisesRegex(EnvironmentUnavailable, "does not show the reversal"):
            loader.land_reversal(ref)
        self.assertEqual(len(service.loads), 2)

    def test_a_source_that_lost_or_changed_the_cases_world_is_not_loaded_over(self) -> None:
        fixture, ref = world()
        for shown in ({"loaded": False}, {"loaded": True}, {"loaded": True, "digest": "sha256:" + "0" * 64}):
            service = self.service(lambda _, shown=shown: shown)  # type: ignore[misc]
            loader = self.loader(service.url)
            loader.load(fixture)
            with self.assertRaisesRegex(EnvironmentUnavailable, "does not hold the world"):
                loader.land_reversal(ref)
            self.assertEqual(len(service.loads), 1, "nothing was put over a world that is not this case's")

    def test_a_reversal_needs_a_loaded_world_and_lands_once(self) -> None:
        fixture, ref = world()
        service = self.service(lambda loads: {"loaded": True, "digest": digest(loads[-1])})
        loader = self.loader(service.url)
        with self.assertRaisesRegex(EnvironmentUnavailable, "no world is loaded"):
            loader.land_reversal(ref)
        loader.load(fixture)
        with self.assertRaisesRegex(EnvironmentUnavailable, "no world is loaded"):
            loader.for_tenant("ten_other").land_reversal(ref)  # another tenant's stand-in never got this world
        with self.assertRaisesRegex(EnvironmentUnavailable, "no posted, unreversed transaction"):
            loader.land_reversal("fin.transaction:TX0")
        loader.land_reversal(ref)
        with self.assertRaisesRegex(EnvironmentUnavailable, "no world is loaded"):
            loader.land_reversal(ref)
        self.assertEqual(len(service.loads), 2)

    def test_a_source_that_does_not_answer_is_an_unavailable_loader(self) -> None:
        fixture, ref = world()
        service = Lying(lambda loads: {"loaded": True, "digest": digest(loads[-1])})
        loader = self.loader(service.url)
        loader.load(fixture)
        service.close()
        with self.assertRaisesRegex(EnvironmentUnavailable, "did not answer"):
            loader.land_reversal(ref)


def _port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


@unittest.skipIf(shutil.which("go") is None and not os.environ.get("CI"), "no Go toolchain: the real stand-in cannot be built")
class RealStandIn(unittest.TestCase):
    """The service the core reads (`synthetic/standin`), with keys this test makes for itself."""

    def setUp(self) -> None:
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.dir = Path(d.name)
        binary = self.dir / "standin"
        subprocess.run(["go", "build", "-o", str(binary), "./cmd/standin"], cwd=ROOT / "synthetic" / "standin", check=True, timeout=300)
        self.keys = {name: os.urandom(20).hex() for name in ("bench", "runtime", "principal")}
        for name, key in self.keys.items():
            (self.dir / name).write_text(key)
        data, control = _port(), _port()
        self.data, self.control = f"http://127.0.0.1:{data}", f"http://127.0.0.1:{control}"
        process = subprocess.Popen([str(binary)], stderr=subprocess.DEVNULL, env={
            "STANDIN_DATA_LISTEN": f"127.0.0.1:{data}", "STANDIN_CONTROL_LISTEN": f"127.0.0.1:{control}", "STANDIN_TENANT_ID": "ten_alpha", "STANDIN_BENCH_TOKEN_FILE": str(self.dir / "bench"),
            "STANDIN_RUNTIME_TOKEN_FILE": str(self.dir / "runtime"), "STANDIN_PRINCIPAL_KEY_FILE": str(self.dir / "principal")})
        self.addCleanup(process.wait, 10)
        self.addCleanup(process.terminate)
        deadline = time.monotonic() + 20
        while True:
            try:
                socket.create_connection(("127.0.0.1", control), timeout=1).close()
                return
            except OSError:
                self.assertLess(time.monotonic(), deadline, "the stand-in did not start")
                time.sleep(0.05)

    def read(self, who: str, tail: str, what: str) -> Json:
        """One read as the core's adapter makes it: the runtime credential and a signed assertion."""
        expiry = int(time.time()) + 60
        mac = hmac.new(self.keys["principal"].encode(), f"noema-standin-principal-v2\nstandin\n{who}\nten_alpha\n{expiry}".encode(), hashlib.sha256).hexdigest()
        name, tenant = (base64.urlsafe_b64encode(v.encode()).decode().rstrip("=") for v in (who, "ten_alpha"))
        request = urllib.request.Request(f"{self.data}/standin/v1/transactions/{tail}/{what}", headers={"Authorization": "Bearer " + self.keys["runtime"], "X-Principal-Assertion": f"v2.{name}.{tenant}.{expiry}.{mac}"})
        with urllib.request.urlopen(request, timeout=10) as response:
            body: Json = json.loads(response.read())
        return body

    def test_the_core_reads_no_reversal_before_it_lands_and_the_reversal_after(self) -> None:
        fixture, ref = world()
        owner, tail = fixture["transactions"][0]["owner"], ref.split(":")[-1]
        loader = StandInFixtureLoader(self.control, self.dir / "bench")
        loader.load(fixture)
        self.assertEqual([(e["entry_type"], e["posting_status"]) for e in self.read(owner, tail, "ledger-entries")["entries"]], [("DEBIT", "POSTED")])
        self.assertEqual(self.read(owner, tail, "destination-status")["settlement_state"], "PENDING")
        loader.land_reversal(ref)
        self.assertEqual([(e["entry_type"], e["posting_status"]) for e in self.read(owner, tail, "ledger-entries")["entries"]], [("DEBIT", "REVERSED"), ("REVERSAL", "POSTED")])
        self.assertEqual(self.read(owner, tail, "destination-status")["settlement_state"], "REVERSED")

    def test_the_digest_is_the_services_own_for_every_world_of_the_suite(self) -> None:
        """The read-back rests on this: the two sides compute one digest from one load. The first world holds characters the service escapes."""
        loader = StandInFixtureLoader(self.control, self.dir / "bench", start=lambda: START)
        worlds = [world()[0], *[lc.fixture for lc in generated().cases if not lc.fixture["cases"]]]
        for fixture in worlds:
            loader.load(fixture)
            request = urllib.request.Request(self.control + ROUTE, headers={"Authorization": "Bearer " + self.keys["bench"]})
            with urllib.request.urlopen(request, timeout=10) as response:
                self.assertEqual(json.loads(response.read())["digest"], digest(derive(fixture, START)), fixture["fixture_id"])


if __name__ == "__main__":
    unittest.main()
