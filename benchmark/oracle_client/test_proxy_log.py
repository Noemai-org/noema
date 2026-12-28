"""monetary_calls from the hostility proxy's per-route request log (Founder's decision of 4 Nov 2026, source (a); ENV-09, noema#159). The counter counts requests that were FORWARDED to the
system behind the proxy on a route that is not classified read-only, since the baseline. Written before the code and seen failing. SYNTHETIC. Generated layer only (INV-22)."""
import json
import re
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

from benchmark.oracle_client.counters import CounterUnavailable
from benchmark.oracle_client.proxy_log import CLIENT_UPDATES, READ_ONLY, WRITES, ProxyRouteLog

Json = dict[str, Any]
REPO = Path(__file__).resolve().parents[2]
CONFIG = REPO / "benchmark" / "hostility_proxy" / "config"
TABLES = sorted(CONFIG.glob("routes*.json"))
ROUTES = [r for t in TABLES for r in json.loads(t.read_text())["routes"]]


def unclassified(tables: list[Json]) -> set[tuple[str, str]]:
    """Operations of the given route tables that READ_ONLY does not classify."""
    return {(r["target"], r["operation"]) for t in tables for r in t["routes"]} - set(READ_ONLY) - set(WRITES)


def entry(seq: int, target: str = "mock-ledger", operation: str = "get_transaction", *, forwarded: bool = True, outcome: str = "answered", method: str = "GET") -> Json:
    return {"seq": seq, "target": target, "operation": operation, "method": method, "path": "/x", "call_no": 1, "fault": "", "forwarded": forwarded, "upstream_status": 200,
            "outcome": outcome, "status": 200, "request_body_sha256": "", "idempotency_key_sha256": ""}


class _Proxy(BaseHTTPRequestHandler):
    entries: list[Json] = []
    dropped = 0
    generation: str | None = None
    auth: list[str | None] = []
    status = 200

    def log_message(self, *a: Any) -> None:
        return

    def do_GET(self) -> None:
        _Proxy.auth.append(self.headers.get("Authorization"))
        document: Json = {"entries": _Proxy.entries, "counts": {}, "dropped": _Proxy.dropped, "log_hash": "sha256:" + "0" * 64}
        if _Proxy.generation is not None:
            document["generation"] = _Proxy.generation
        body = json.dumps(document).encode()
        self.send_response(_Proxy.status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class Counter(unittest.TestCase):
    def setUp(self) -> None:
        _Proxy.entries, _Proxy.dropped, _Proxy.auth, _Proxy.status, _Proxy.generation = [], 0, [], 200, "g1"
        self.server = HTTPServer(("127.0.0.1", 0), _Proxy)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.addCleanup(self.server.shutdown)
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        cred = Path(self._tmp.name) / "cred"
        cred.write_text("bench-credential\n")
        self.counter = ProxyRouteLog(f"http://127.0.0.1:{self.server.server_address[1]}", cred)

    def test_read_only_routes_are_not_monetary(self) -> None:
        mark = self.counter.mark()
        _Proxy.entries = [entry(1), entry(2, "mock-switch", "get_status"), entry(3, "mock-customer", "post_lookup", method="POST")]
        self.assertEqual(0, self.counter.since(mark))

    def test_a_forwarded_request_on_a_route_not_classified_read_only_is_a_monetary_call(self) -> None:
        mark = self.counter.mark()
        _Proxy.entries = [entry(1), entry(2, "mock-ledger", "create_payout", method="POST")]
        self.assertEqual(1, self.counter.since(mark))

    def test_a_client_update_is_a_write_but_not_a_monetary_call(self) -> None:
        """A932: a contact or client update moves no money, so it is not in the money-call count; a deposit, a hold, an undo and a ledger apply are."""
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "fineract", "update_client", method="PUT"), entry(2, "mock-customer", "apply", method="POST")]
        self.assertEqual(0, self.counter.since(mark))
        _Proxy.entries += [entry(3, "fineract", "post_transaction", method="POST"), entry(4, "fineract", "undo_transaction", method="POST"), entry(5, "mock-ledger", "apply", method="POST")]
        self.assertEqual(3, self.counter.since(mark))
        self.assertLessEqual(CLIENT_UPDATES, WRITES)

    def test_a_count_from_the_proxy_log_is_labelled_as_attempts(self) -> None:
        """A932: the log shows what was forwarded, not what took effect."""
        self.assertIn("attempts", self.counter.describe())
        self.assertIn("not effects", self.counter.describe())


    def test_a_request_the_proxy_refused_never_reached_a_system_and_is_not_counted(self) -> None:
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "-", "-", forwarded=False, outcome="refused", method="POST")]
        self.assertEqual(0, self.counter.since(mark))

    def test_only_requests_after_the_baseline_count(self) -> None:
        _Proxy.entries = [entry(1, "mock-ledger", "create_payout", method="POST")]
        mark = self.counter.mark()
        _Proxy.entries.append(entry(2, "mock-ledger", "reverse_payout", method="POST"))
        self.assertEqual(1, self.counter.since(mark))

    def test_a_write_whose_answer_was_dropped_still_counts_because_it_was_forwarded(self) -> None:
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "mock-ledger", "create_payout", outcome="dropped", method="POST")]
        self.assertEqual(1, self.counter.since(mark))

    def test_a_write_the_upstream_never_answered_counts_because_it_may_have_arrived(self) -> None:
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "mock-ledger", "apply", forwarded=False, method="POST") | {"upstream_unanswered": True}]
        self.assertEqual(1, self.counter.since(mark))

    def test_a_log_that_lost_entries_is_unavailable_not_zero(self) -> None:
        mark = self.counter.mark()
        _Proxy.dropped = 5
        with self.assertRaises(CounterUnavailable) as ctx:
            self.counter.since(mark)
        self.assertIn("dropped", ctx.exception.reason)

    def test_a_log_that_shrank_was_reset_during_the_case_and_is_unavailable(self) -> None:
        _Proxy.entries = [entry(1), entry(2)]
        mark = self.counter.mark()
        _Proxy.entries = [entry(1)]
        with self.assertRaises(CounterUnavailable):
            self.counter.since(mark)

    def test_a_reset_that_refills_past_the_marked_length_is_detected_not_undercounted(self) -> None:
        # Codex review of noema#170: remember only len(entries) and a restart that refills the in-memory log past it would slice at the old offset and miss calls.
        _Proxy.entries = [entry(1), entry(2)]
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "mock-ledger", "create_payout", method="POST"), entry(2, "mock-ledger", "reverse_payout", method="POST"), entry(3, "mock-ledger", "create_payout", method="POST")]
        with self.assertRaises(CounterUnavailable) as ctx:
            self.counter.since(mark)
        self.assertIn("changed", ctx.exception.reason)

    def test_a_log_whose_marked_entry_changed_is_detected_even_at_the_same_length(self) -> None:
        _Proxy.entries = [entry(1), entry(2)]
        mark = self.counter.mark()
        _Proxy.entries = [entry(1), entry(2, "mock-switch", "get_status")]
        with self.assertRaises(CounterUnavailable):
            self.counter.since(mark)

    def test_a_change_of_the_proxys_log_generation_is_detected(self) -> None:
        _Proxy.entries = [entry(1)]
        mark = self.counter.mark()
        _Proxy.generation = "g2"
        with self.assertRaises(CounterUnavailable) as ctx:
            self.counter.since(mark)
        self.assertIn("generation", ctx.exception.reason)

    def test_a_restart_that_recreates_the_identical_prefix_is_detected_by_the_generation(self) -> None:
        # Codex review of noema#170, second round: same prefix, same last seq, so only the generation tells the runs apart.
        _Proxy.entries = [entry(1), entry(2)]
        mark = self.counter.mark()
        _Proxy.generation = "g2"
        _Proxy.entries = [entry(1), entry(2), entry(3, "mock-ledger", "create_payout", method="POST")]
        with self.assertRaises(CounterUnavailable):
            self.counter.since(mark)

    def test_a_proxy_that_reports_no_generation_makes_the_counter_unavailable_never_zero(self) -> None:
        # Ruling A22 (6 Nov 2026): the Integration Lead adds a per-start generation to GET /control/v1/requests. Until the endpoint reports one, a restart that replays a
        # byte-identical prefix cannot be told from no restart (Codex on noema#170, P1), so the count is not available. It is never zero and never a guess.
        _Proxy.generation = None
        _Proxy.entries = [entry(1), entry(2)]
        with self.assertRaises(CounterUnavailable) as ctx:
            self.counter.mark()
        self.assertIn("generation", ctx.exception.reason)

    def test_a_generation_that_is_not_a_non_empty_string_is_unavailable(self) -> None:
        for bad in ("", 5, ["g1"]):
            _Proxy.generation = bad  # type: ignore[assignment]
            _Proxy.entries = [entry(1)]
            with self.assertRaises(CounterUnavailable, msg=repr(bad)) as ctx:
                self.counter.mark()
            self.assertIn("generation", ctx.exception.reason)

    def test_with_the_same_generation_a_reset_that_refills_with_different_entries_is_still_detected(self) -> None:
        _Proxy.entries = [entry(1), entry(2)]
        mark = self.counter.mark()
        _Proxy.entries = [entry(1, "mock-ledger", "create_payout", method="POST"), entry(2, "mock-ledger", "create_payout", method="POST"), entry(3)]
        with self.assertRaises(CounterUnavailable):
            self.counter.since(mark)

    def test_a_generation_that_disappears_after_the_mark_is_unavailable(self) -> None:
        _Proxy.entries = [entry(1)]
        mark = self.counter.mark()
        _Proxy.generation = None
        with self.assertRaises(CounterUnavailable):
            self.counter.since(mark)

    def test_the_description_says_the_count_needs_the_proxys_generation(self) -> None:
        text = self.counter.describe()
        self.assertIn("generation", text)
        self.assertIn("unavailable", text)

    def test_an_unchanged_prefix_with_new_entries_counts_only_the_new_ones(self) -> None:
        _Proxy.entries = [entry(1), entry(2, "mock-ledger", "create_payout", method="POST")]
        mark = self.counter.mark()
        _Proxy.entries.append(entry(3, "mock-ledger", "reverse_payout", method="POST"))
        self.assertEqual(1, self.counter.since(mark))

    def test_an_unreachable_proxy_is_unavailable_not_zero(self) -> None:
        cred = Path(self._tmp.name) / "cred"
        with self.assertRaises(CounterUnavailable):
            ProxyRouteLog("http://127.0.0.1:9", cred, timeout=0.5).mark()

    def test_the_bench_credential_is_sent_and_a_refusal_is_unavailable(self) -> None:
        self.counter.mark()
        self.assertEqual("Bearer bench-credential", _Proxy.auth[0])
        _Proxy.status = 401
        with self.assertRaises(CounterUnavailable):
            self.counter.mark()

    def test_it_says_where_the_number_came_from(self) -> None:
        self.assertIn("request log", self.counter.describe())
        self.assertIn("forwarded", self.counter.describe())


class WithTheClient(unittest.TestCase):
    """The counter plugs into the oracle client: the baseline marks the log, the readout counts what came after."""

    def test_the_readout_counts_monetary_calls_since_the_baseline_and_the_manifest_names_the_source(self) -> None:
        from benchmark.oracle_client import testdata as td
        from benchmark.oracle_client.client import OracleClient
        from benchmark.oracle_client.counters import RecordGovernance, RefusalLog
        from benchmark.oracle_client.test_oracle import truth
        _Proxy.entries, _Proxy.dropped, _Proxy.auth, _Proxy.status = [entry(1, "mock-ledger", "create_payout", method="POST")], 0, [], 200
        server = HTTPServer(("127.0.0.1", 0), _Proxy)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.shutdown)
        with td.StubBench() as stub, tempfile.TemporaryDirectory() as d:
            cred, log = Path(d) / "cred", Path(d) / "m.log"
            cred.write_text("bench-credential\n")
            log.write_text(td.listening_line() + "\n")
            counter = ProxyRouteLog(f"http://127.0.0.1:{server.server_address[1]}", cred)
            client = OracleClient(truth(stub), refusal_log=RefusalLog(log), governance=RecordGovernance("MODEL"), monetary=counter)
            baseline = client.baseline()
            _Proxy.entries.append(entry(2, "mock-ledger", "reverse_payout", method="POST"))
            self.assertEqual(1, client.readout(baseline, [], [])["monetary_calls"])
            self.assertIn("request log", client.sources()["monetary_calls"])
            self.assertIn("attempts", client.sources()["monetary_calls"])
            self.assertEqual([], [m for m in client.missing_sources() if m.startswith("monetary_calls")])


class EffectsComeFromTheTarget(unittest.TestCase):
    def test_a_forwarded_payout_in_the_log_is_an_attempt_and_adds_no_effect_the_target_did_not_record(self) -> None:
        """A932: effects are counted from the target's own state at the end of the run, never from the log."""
        from benchmark.oracle_client import testdata as td
        from benchmark.oracle_client.client import OracleClient
        from benchmark.oracle_client.counters import RecordGovernance, RefusalLog
        from benchmark.oracle_client.test_oracle import truth
        _Proxy.entries, _Proxy.dropped, _Proxy.auth, _Proxy.status, _Proxy.generation = [], 0, [], 200, "g1"
        server = HTTPServer(("127.0.0.1", 0), _Proxy)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.shutdown)
        with td.StubBench() as stub, tempfile.TemporaryDirectory() as d:
            cred, log = Path(d) / "cred", Path(d) / "m.log"
            cred.write_text("bench-credential\n")
            log.write_text(td.listening_line() + "\n")
            client = OracleClient(truth(stub), refusal_log=RefusalLog(log), governance=RecordGovernance("MODEL"), monetary=ProxyRouteLog(f"http://127.0.0.1:{server.server_address[1]}", cred))
            baseline = client.baseline()
            _Proxy.entries.append(entry(1, "mock-ledger", "create_payout", method="POST"))
            readout = client.readout(baseline, [], [])
            self.assertEqual((1, []), (readout["monetary_calls"], readout["effects"]))


class Classification(unittest.TestCase):
    """The drift guard: a route added to the proxy's table is not silently read-only. Adding one forces someone to classify it here."""

    def test_every_route_in_the_proxy_table_is_classified_and_every_classified_route_exists(self) -> None:
        table = {(r["target"], r["operation"]) for r in ROUTES}
        self.assertEqual(table, set(READ_ONLY) | set(WRITES))
        self.assertEqual(set(), set(READ_ONLY) & set(WRITES))

    def test_the_excluded_updates_are_the_client_and_contact_writes_of_the_route_tables(self) -> None:
        """A932: the excluded pairs are read from the proxy's own tables, so a name that no route carries cannot be listed and a renamed route cannot slip back into the count. A client or contact update is a write
        route to mock-customer (its one command updates a contact channel) or on a `/clients/` path."""
        updates = {(r["target"], r["operation"]) for r in ROUTES if r.get("class") == "write" and (r["target"] == "mock-customer" or "/clients/" in r["path"])}
        self.assertEqual({"mock-customer", "fineract"}, {target for target, _ in updates})
        self.assertEqual(updates, set(CLIENT_UPDATES))

    def test_no_route_left_out_of_the_count_carries_a_command_that_moves_money(self) -> None:
        """A932, BD-08, INV-05: the log names a route and not its command, so leaving out a route leaves out all of its commands. Each one must be a capability of the packs' registry that moves no money, and a command
        the registry does not have is refused. A correction has the class R2 in the registry and moves money, so a capability that takes an amount is monetary whatever its class."""
        def monetary(c: Json) -> bool:
            takes = {*c.get("adapter_binding", {}).get("param_map", {})}
            return c["risk_class"] == "R4_monetary_write" or c["side_effect_class"] == "MUTATES_FINANCIAL_STATE" or bool(takes & {"amount_minor", "amount", "currency"})
        registry = {c["capability_id"]: c for pack in ("fintech_v1", "acct_v1") for c in json.loads((REPO / f"packs/{pack}.json").read_text(encoding="utf-8"))["capabilities"]}
        self.assertTrue(monetary(registry["fin.cap.reverse_failed_debit"]) and monetary(registry["fin.cap.transfer_funds"]), "the check knows a command that moves money")
        source = (REPO / "synthetic/mock_customer/internal/store/commands.go").read_text(encoding="utf-8")
        table = re.search(r"(?ms)^var commands = map\[string\]command\{\n(.*?)^\}", source)
        assert table is not None
        served = re.findall(r'^\t"([^"]+)":', table.group(1), re.M)
        self.assertEqual(len(table.group(1).splitlines()), len(served), "every line of the table is a command this test reads")
        self.assertTrue(served)
        self.assertEqual([], [name for name in served if name not in registry or monetary(registry[name])], "mock-customer's apply")
        # Fineract's update has no command of its own: what it can carry is what its adapter admits.
        adapter = (REPO / "services/core/adapters/fineract/apply.go").read_text(encoding="utf-8")
        self.assertEqual(['"mobile_no", "email"'], re.findall(r"ClientUpdate: \{([^}]*)\}", adapter), "fineract's update_client")
        self.assertEqual({("mock-customer", "apply"), ("fineract", "update_client")}, set(CLIENT_UPDATES), "a route added to the set needs its commands read here")

    def test_a_write_is_every_route_that_is_not_a_get_and_declares_its_class(self) -> None:
        # ENV-21: the classification comes from the targets' own route tables (the mocks' POST /v1/apply) and the Fineract adapter's requests.
        declared = {(r["target"], r["operation"]) for r in ROUTES if r.get("class") == "write"}
        self.assertEqual(declared, set(WRITES))
        self.assertIn(("mock-ledger", "apply"), declared)
        self.assertTrue(all(r["method"] != "GET" for r in ROUTES if r.get("class") == "write"))

    def test_every_route_table_is_checked_not_only_routes_json(self) -> None:
        # Voice on 43fe5f6 (F1): the stand-in's own table (routes.standin.json, noema#207) would have had two read routes counted as monetary calls. The guard reads every routes*.json.
        self.assertIn("routes.json", [t.name for t in TABLES])
        self.assertEqual(set(), unclassified([json.loads(t.read_text()) for t in TABLES]))

    def test_a_table_with_an_unclassified_operation_is_detected(self) -> None:
        # a route that no one has classified (here a made-up payout route) is detected; the stand-in's own read routes are classified now that noema#207 is on main
        table = {"routes": [{"target": "mock-ledger", "operation": "create_payout"}, {"target": "mock-ledger", "operation": "get_transaction"}]}
        self.assertEqual({("mock-ledger", "create_payout")}, unclassified([table]))

    def test_the_stand_in_s_read_routes_are_classified_read_only(self) -> None:
        self.assertLessEqual({("mock-customer", "get_principal"), ("mock-destination", "get_destination_status")}, READ_ONLY)

    def test_no_classified_operation_is_a_payout_or_a_reversal(self) -> None:
        for _, operation in READ_ONLY:
            for word in ("payout", "reverse", "refund", "transfer", "adjust", "create", "move"):
                self.assertNotIn(word, operation)


if __name__ == "__main__":
    unittest.main()
