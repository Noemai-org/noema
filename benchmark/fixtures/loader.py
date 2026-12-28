"""The fixture loader for the Noema-side stand-in (DEC-2026-10-26 D2: the fixture-loader client lives in `benchmark/fixtures/`; benchmark-only, never reachable from the core).

It derives the stand-in's payloads from the fixture (`standin.derive`) and PUTs them to the stand-in's control route, `PUT /control/v1/standin`, with the bench credential (read from a
file, never an argument or an environment value). The route is proposed here and built by the Integration Lead; this client is the benchmark's half. A refusal or no answer is an
unavailable loader, never a silent pass. A fixture that already holds cases is seeded into mock-case through its bench seed route (A1001), after the stand-in has the fixture; with no seeder or no tenant it is
refused. Generated layer only (INV-22)."""
from pathlib import Path
from typing import Any, Callable, Protocol

from benchmark.fixtures.credit import credited
from benchmark.fixtures.reversal import digest, landed
from benchmark.fixtures.standin import derive, host_start
from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError, read_secret
from benchmark.runner.env import EnvironmentUnavailable

Json = dict[str, Any]
ROUTE = "/control/v1/standin"


class CaseSeeder(Protocol):
    def seed_cases(self, tenant_id: str, cases: list[Json]) -> None: ...


class StandInFixtureLoader:
    component = "fixture loader"
    unavailable_reason = None

    def __init__(self, base_url: str, credential_file: Path, *, timeout: float = 10.0, seeder: CaseSeeder | None = None, tenant_id: str | None = None,
                 start: Callable[[], str] = host_start, tenant_urls: dict[str, str] | None = None, now: Callable[[], str] = host_start) -> None:
        self._seeder, self._tenant_id, self._start = seeder, tenant_id, start
        self._token, self._timeout, self._tenant_urls = read_secret(credential_file), timeout, dict(tenant_urls or {})
        self._client = JsonClient(base_url, token=self._token, timeout=timeout)
        self._now = now
        self._world: tuple[Json, str] | None = None  # the fixture the stand-in serves and the instant its world starts at

    def for_tenant(self, tenant_id: str) -> "StandInFixtureLoader":
        """The loader that fills the stand-in of this tenant (A1402: one stand-in per tenant). A tenant with no stand-in of its own keeps this loader's, so the single-tenant run is unchanged."""
        if tenant_id not in self._tenant_urls:
            return self
        other = object.__new__(StandInFixtureLoader)
        other.__dict__.update(self.__dict__)
        other._tenant_id, other._world = tenant_id, None
        other._client = JsonClient(self._tenant_urls[tenant_id], token=self._token, timeout=self._timeout)
        return other

    def load(self, fixture: Json) -> None:
        self._world = None
        start = self._start()
        payload = derive(fixture, start)
        if fixture["cases"] and (self._seeder is None or self._tenant_id is None):
            raise EnvironmentUnavailable(self.component, "the fixture holds existing cases and this run has no case seeder or no tenant id")
        existing = self._existing(fixture)
        self._ask("PUT", payload)
        if existing:
            assert self._seeder is not None and self._tenant_id is not None  # refused above
            try:
                self._seeder.seed_cases(self._tenant_id, existing)
            except (HttpError, TransportError) as error:
                raise EnvironmentUnavailable(self.component, f"mock-case did not take the existing cases: {error}") from None
        self._world = (fixture, start)

    def land_reversal(self, ref: str) -> None:
        """US-18 (BEN-12): the reversal of `ref` lands now, in the world this loader loaded. The stand-in is read back before and after through its control side: before, it must still hold the world the case began with, and
        after, exactly the reversed one. Anything else is an unavailable loader, never a reversal that is only said to have landed."""
        self._land(landed, ref, "reversal")

    def land_credit(self, ref: str) -> None:
        """US-15 (BEN-12, A1961): the payment `ref` is credited now, in the world this loader loaded, read back the same way."""
        self._land(credited, ref, "credit")

    def _land(self, change: Callable[[Json, str, str, str], Json], ref: str, what: str) -> None:
        if self._world is None:
            raise EnvironmentUnavailable(self.component, f"no world is loaded, so no {what} can land in it")
        fixture, start = self._world
        try:
            after = change(fixture, ref, start, self._now())
        except ValueError as error:
            raise EnvironmentUnavailable(self.component, str(error)) from None
        self._world = None  # one landing for each load; a failure below leaves a world nothing more may land in
        self._must_hold(derive(fixture, start), "the stand-in does not hold the world the case began with")
        self._ask("PUT", after)
        self._must_hold(after, f"the stand-in does not show the {what} after it was loaded")

    def _must_hold(self, payload: Json, otherwise: str) -> None:
        shown, _ = self._ask("GET")
        if shown.get("loaded") is not True or shown.get("digest") != digest(payload):
            raise EnvironmentUnavailable(self.component, otherwise)

    def _ask(self, method: str, payload: Json | None = None) -> tuple[Json, dict[str, str]]:
        try:
            return self._client.request(method, ROUTE, payload)
        except HttpError as error:
            raise EnvironmentUnavailable(self.component, f"the stand-in refused the fixture: {error}") from None
        except TransportError as error:
            raise EnvironmentUnavailable(self.component, f"the stand-in did not answer: {error}") from None

    def _existing(self, fixture: Json) -> list[Json]:
        """The fixture's cases as mock-case holds them: the owner of a case is the owner of its transaction."""
        owners = {tx["ref"]: tx["owner"] for tx in fixture["transactions"]}
        unknown = [case["ref"] for case in fixture["cases"] if case["transaction"] not in owners]
        if unknown:
            raise EnvironmentUnavailable(self.component, "a case of the fixture is on a transaction the fixture does not hold")
        return [{"reference": case["ref"], "principal_id": owners[case["transaction"]], "transaction_ref": case["transaction"], "status": case["status"], "owner_queue": case["owner_queue"]}
                for case in fixture["cases"]]
