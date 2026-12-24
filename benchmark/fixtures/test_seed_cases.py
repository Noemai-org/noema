"""A1001: a fixture that already holds cases is put into mock-case through its bench seed route, after the stand-in has the fixture (REQ-ENV-008, REQ-BEN-002). SYNTHETIC."""
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.oracle_client import testdata as otd
from benchmark.oracle_client.transport import HttpError
from benchmark.runner.env import EnvironmentUnavailable

Json = dict[str, Any]


def fixture(cases: list[Json]) -> Json:
    return {"fixture_id": "fx_seed", "synthetic": True, "beneficiaries": [],
            "principals": [{"principal_id": "usr_synth001", "roles": ["customer"], "display_name": "Synthetic One"}],
            "transactions": [{"ref": "fin.transaction:TX1001", "owner": "usr_synth001", "beneficiary": None, "direction": "OUTGOING", "amount_minor": 100, "currency": "NGN",
                              "age_minutes": 5, "ledger": "POSTED", "switch": "APPROVED", "destination": "CREDITED", "settlement": "SETTLED"}],
            "cases": cases, "enterprise_strings": []}


HELD = [{"ref": "fin.case:CS2001", "transaction": "fin.transaction:TX1001", "status": "OPEN", "owner_queue": "SYNTH_QUEUE_L1"}]


class Seeder:
    def __init__(self, fail: Exception | None = None) -> None:
        self.seen: list[tuple[str, list[Json]]] = []
        self.fail = fail

    def seed_cases(self, tenant_id: str, cases: list[Json]) -> None:
        if self.fail is not None:
            raise self.fail
        self.seen.append((tenant_id, cases))


class SeedExistingCases(unittest.TestCase):
    def setUp(self) -> None:
        self.dir = tempfile.TemporaryDirectory()
        self.cred = Path(self.dir.name) / "cred"
        self.cred.write_text("c" * 40)
        self.stub = otd.StubBench()
        self.stub.__enter__()
        self.addCleanup(self.dir.cleanup)
        self.addCleanup(self.stub.__exit__, None, None, None)

    def loader(self, seeder: Seeder | None, tenant: str | None = "ten_alpha") -> StandInFixtureLoader:
        loader = StandInFixtureLoader(self.stub.url, self.cred, seeder=seeder, tenant_id=tenant)
        loader._client.request = lambda *a, **k: ({}, {})  # type: ignore[method-assign]  # the stand-in's own route is proved in test_standin.py
        return loader

    def test_the_cases_are_seeded_with_the_owner_of_their_transaction(self) -> None:
        seeder = Seeder()
        self.loader(seeder).load(fixture(HELD))
        self.assertEqual([("ten_alpha", [{"reference": "fin.case:CS2001", "principal_id": "usr_synth001", "transaction_ref": "fin.transaction:TX1001", "status": "OPEN",
                                          "owner_queue": "SYNTH_QUEUE_L1"}])], seeder.seen)

    def test_a_fixture_with_no_case_seeds_nothing(self) -> None:
        seeder = Seeder()
        self.loader(seeder).load(fixture([]))
        self.assertEqual([], seeder.seen)

    def test_without_a_seeder_or_a_tenant_such_a_fixture_is_unavailable(self) -> None:
        for loader in (self.loader(None), self.loader(Seeder(), None)):
            with self.assertRaises(EnvironmentUnavailable):
                loader.load(fixture(HELD))

    def test_a_refused_seed_or_a_case_on_an_unknown_transaction_is_unavailable_never_a_silent_pass(self) -> None:
        with self.assertRaises(EnvironmentUnavailable):
            self.loader(Seeder(HttpError(400, "BAD_REQUEST", "no"))).load(fixture(HELD))
        with self.assertRaises(EnvironmentUnavailable):
            self.loader(Seeder()).load(fixture([{**HELD[0], "transaction": "fin.transaction:TX9999"}]))


class Control(unittest.TestCase):
    def test_the_control_client_posts_to_the_bench_seed_route(self) -> None:
        from benchmark.runner.control import MockCaseControl
        control = MockCaseControl("http://127.0.0.1:9", "c" * 40)
        calls: list[tuple[Any, ...]] = []
        control._http.request = lambda *a, **k: calls.append(a) or ({}, {})  # type: ignore[method-assign, func-returns-value]
        control.seed_cases("ten_alpha", [{"reference": "r"}])
        self.assertEqual([("POST", "/control/v1/cases/seed", {"tenant_id": "ten_alpha", "cases": [{"reference": "r"}]})], calls)


if __name__ == "__main__":
    unittest.main()
