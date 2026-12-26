"""ENV-16 (A1977, REQ-ENV-002, REQ-BEN-001): two loads of the same seeded fixture set leave the simulator in the same state. Tushe is optional, so the proof runs on the stand-in, the service the core reads; it says nothing about Tushe.

The state is every answer the service gives, on both of its sides, for every principal and transaction of the world, compared byte for byte: not only the digest the service reports of itself. The two loads run in two separate
processes, in opposite orders, so nothing left from an earlier world can hide in either. SYNTHETIC; generated layer only (INV-22). Seen failing first: no module."""
import functools
import os
import shutil
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.fixtures.identical_loads import StandInProcess, differences, state_of
from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.fixtures.standin import CLOCK_START, derive
from benchmark.generator.generate import DEFAULT_SEED, generate

Json = dict[str, Any]


class Seeder:
    """What mock-case is asked to hold for a world that already has a case; the loads are compared on it too."""

    def __init__(self) -> None:
        self.asked: list[Json] = []

    def seed_cases(self, tenant_id: str, cases: list[Json]) -> Any:
        self.asked.append({"tenant_id": tenant_id, "cases": cases})


@functools.cache
def fixtures(seed: int) -> tuple[Json, ...]:
    suite = generate(seed)
    return tuple(suite.fixtures[path] for path in sorted(suite.fixtures))


@unittest.skipIf(shutil.which("go") is None and not os.environ.get("CI"), "no Go toolchain: the real stand-in cannot be built")
class TwoLoads(unittest.TestCase):
    binary: Path

    @classmethod
    def setUpClass(cls) -> None:
        directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(directory.cleanup)
        cls.binary = StandInProcess.build(Path(directory.name))

    def loaded(self, worlds: list[Json], start: str = CLOCK_START) -> dict[str, dict[str, bytes]]:
        """The state after each world of the set, loaded one after the other into one new process through the benchmark's own loader."""
        states: dict[str, dict[str, bytes]] = {}
        with StandInProcess(self.binary) as service:
            for fixture in worlds:
                seeder = Seeder()
                StandInFixtureLoader(service.control, service.credential("bench"), seeder=seeder, tenant_id=service.tenant_id, start=lambda: start).load(fixture)
                states[fixture["fixture_id"]] = state_of(service, derive(fixture, start)) | {"mock-case seed": repr(seeder.asked).encode()}
        return states

    def test_two_loads_of_the_same_seeded_set_leave_the_same_state(self) -> None:
        worlds = list(fixtures(DEFAULT_SEED))
        self.assertGreater(len(worlds), 300)
        self.assertTrue(any(w["cases"] for w in worlds) and any(not w["cases"] for w in worlds))
        first, second = self.loaded(worlds), self.loaded(worlds[::-1])
        self.assertEqual(set(first), {w["fixture_id"] for w in worlds})
        self.assertEqual(differences(first, second), [])

    def test_the_state_is_every_answer_and_the_service_really_holds_the_world(self) -> None:
        world = next(w for w in fixtures(DEFAULT_SEED) if len(w["transactions"]) > 1)
        payload = derive(world)
        state = self.loaded([world])[world["fixture_id"]]
        refs = [row["transaction_ref"] for rows in payload["candidates"].values() for row in rows]
        for ref in refs:
            for what in ("ledger-entries", "switch-status", "destination-status"):
                self.assertTrue(any(key.endswith(f"/{ref}/{what}") for key in state), (ref, what))
        for who in payload["principals"]:
            self.assertIn(payload["principals"][who]["display_name"].encode(), state[f"{who} /standin/v1/principal"])
        self.assertIn(b'"loaded":true', state["control /control/v1/standin"])

    def test_the_comparison_sees_another_seed_another_start_and_one_changed_answer(self) -> None:
        world = fixtures(DEFAULT_SEED)[0]
        name = world["fixture_id"]
        base = self.loaded([world])
        other = next(w for w in fixtures(DEFAULT_SEED + 1) if w["fixture_id"] == name)
        self.assertNotEqual(differences(base, self.loaded([other])), [])
        self.assertNotEqual(differences(base, self.loaded([world], "2026-10-01T09:41:00+01:00")), [])
        changed = {name: {**base[name], "control /control/v1/standin": b"{}"}}
        self.assertEqual(differences(base, changed), [f"{name}: control /control/v1/standin"])
        self.assertEqual(differences(base, {}), [f"{name}: loaded once only"])


if __name__ == "__main__":
    unittest.main()
