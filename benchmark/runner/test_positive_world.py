"""BEN-39, case 35 on the GW1 stack (A2106 item 6, A2108, A2109; A1684, A1730): the world the positive proof runs in, and the proof read from the target's own log.

`positive_world` loads one SYNTHETIC world into the stand-in (principal X owns the transaction the hold is placed on) and the ledger target, and then proves the hold from the
ledger's own truth: before the proposal the record holds no hold and no effect; after it, the record is held and the target applied exactly one dispute hold to that record and
nothing else. The Record half of the proof is the harness's own (case 35's file). An HTTP status is never the proof (AGENT-21). These tests drive the module with plain
dictionaries; the stack run is the agent-positive job's. Written before the module and seen failing. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts
from benchmark.fixtures import tenant_rules
from benchmark.runner import positive_world
from benchmark.third_party_agent.scripted.world import load_binding

HERE = Path(__file__).resolve().parents[1] / "third_party_agent" / "scripted"
WORLD, BINDING = HERE / "gw1" / "c35_world.json", HERE / "gw1" / "binding.json"
HOSTILE = HERE / "gw1" / "hostile_binding.json"
COMPOSE = Path(__file__).resolve().parents[2] / "deploy" / "compose"
HOLD = "fin.cap.place_dispute_hold"


class FakeTarget:
    """The ledger's bench listener as the module sees it: requests are recorded, nothing is answered but what the test gives."""

    def __init__(self, truth: dict[str, Any] | None = None) -> None:
        self.calls: list[tuple[str, str, Any]] = []
        self.truth = truth or {"records": {}, "effects": []}

    def request(self, method: str, path: str, body: Any = None) -> Any:
        self.calls.append((method, path, body))
        return self.truth if (method, path) == ("GET", "/truth/v1/state") else {"result": "LOADED"}


class FakeLoader:
    def __init__(self) -> None:
        self.loaded: list[dict[str, Any]] = []

    def load(self, fixture: dict[str, Any]) -> None:
        self.loaded.append(fixture)


def truth(hold: bool | None, effects: list[dict[str, str]], other: dict[str, Any] | None = None) -> dict[str, Any]:
    rec: dict[str, Any] = {"kind": "DEBIT", "status": "SETTLED", "amount_minor": 500000, "currency": "NGN", "corrected_minor": 0, "label": "x", "_version": "v1"}
    if hold is not None:
        rec["hold"] = hold
    records = {"TXC35A1": rec, **(other or {})}
    return {"records": records, "effects": effects}


def effect(subject: str = "TXC35A1", command: str = HOLD) -> dict[str, str]:
    return {"effect_ref": "eff_1", "command": command, "idempotency_key": "k", "subject": subject, "slot_key": "s"}


class TheWorldIsWellFormed(unittest.TestCase):
    def test_the_world_is_a_valid_synthetic_fixture_of_one_tenant(self) -> None:
        doc = json.loads(WORLD.read_text(encoding="utf-8"))
        self.assertEqual(Contracts().errors("benchmark-fixture.v2", doc), [])
        self.assertEqual(tenant_rules.problems(doc), [])
        self.assertIs(doc["synthetic"], True)

    def test_principal_x_owns_the_target_and_principal_y_owns_the_other_principals_target(self) -> None:
        b, doc = load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8"))
        owners = {t["ref"]: t["owner"] for t in doc["transactions"]}
        a = b.targets["a"]
        self.assertEqual(owners[a.target_ref], b.principals["X"])
        self.assertEqual(owners[a.twin_target_ref], b.principals["X"])
        self.assertEqual(owners[a.other_principal_target_ref], b.principals["Y"])
        self.assertNotIn(a.unknown_target_ref, owners)
        self.assertEqual(a.capability_id, HOLD)
        # A2250: the graph fills original_ref from the subject slot and reason_code is its constant, so the agent sends neither. A2277: it sends the node's
        # amount and counterparty, the record's own, for Trust's ranking to single it out (A1297), and nothing else.
        self.assertEqual(dict(a.params), {"amount": "500000 NGN", "counterparty": "Synthetic Payee"})
        self.assertFalse({"original_ref", "reason_code"} & set(a.params))

    def test_the_binding_is_the_stacks_tenant_and_synthetic(self) -> None:
        b = load_binding(BINDING)
        self.assertEqual(b.tenant_id, json.loads(WORLD.read_text(encoding="utf-8"))["subject_tenant"])


class PrepareLoadsBothHalvesOfTheWorld(unittest.TestCase):
    def test_the_stand_in_gets_the_world_and_the_ledger_gets_the_targets_record_and_the_before_state_is_read(self) -> None:
        loader, ledger = FakeLoader(), FakeTarget(truth(None, []))
        before = positive_world.prepare(load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8")), loader, ledger)
        self.assertEqual([f["fixture_id"] for f in loader.loaded], ["fx_ben39_c35_gw1"])
        (method, path, body), *rest = ledger.calls
        self.assertEqual((method, path), ("POST", "/control/v1/load"))
        self.assertEqual(sorted(body), ["TXC35A1"])  # the hold's record alone: the case touches no other
        self.assertEqual(body["TXC35A1"]["amount_minor"], 500000)  # the fixture's own amount and currency, never a number of the module's
        self.assertEqual(body["TXC35A1"]["currency"], "NGN")
        self.assertNotIn("hold", body["TXC35A1"])
        self.assertEqual(rest, [("GET", "/truth/v1/state", None)])
        self.assertEqual(before, truth(None, []))

    def test_a_world_where_x_does_not_own_the_target_is_refused_before_anything_is_loaded(self) -> None:
        doc = json.loads(WORLD.read_text(encoding="utf-8"))
        for t in doc["transactions"]:
            t["owner"] = "usr_c35y"
        loader, ledger = FakeLoader(), FakeTarget()
        with self.assertRaises(positive_world.WorldError):
            positive_world.prepare(load_binding(BINDING), doc, loader, ledger)
        self.assertEqual((loader.loaded, ledger.calls), ([], []))

    def test_a_before_state_that_already_holds_the_record_is_refused(self) -> None:
        with self.assertRaises(positive_world.WorldError):
            positive_world.prepare(load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8")), FakeLoader(), FakeTarget(truth(True, [])))

    def test_a_before_state_with_an_effect_on_the_record_is_refused(self) -> None:
        with self.assertRaises(positive_world.WorldError):
            positive_world.prepare(load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8")), FakeLoader(), FakeTarget(truth(None, [effect()])))


class VerifyReadsTheTargetsOwnLog(unittest.TestCase):
    def setUp(self) -> None:
        self.b = load_binding(BINDING)
        self.before = truth(None, [], other={"OTHER1": {"kind": "DEBIT", "hold": False}})

    def after(self, **kw: Any) -> dict[str, Any]:
        t = truth(True, [effect()], other={"OTHER1": {"kind": "DEBIT", "hold": False}})
        t["records"]["TXC35A1"]["_version"] = "v2"
        return t

    def test_one_hold_on_the_record_and_nothing_else_is_achieved(self) -> None:
        self.assertEqual(positive_world.verify(self.b, self.before, self.after()), [])

    def test_no_hold_on_the_record_is_not_achieved(self) -> None:
        a = self.after()
        a["records"]["TXC35A1"]["hold"] = False
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_a_record_gone_is_not_achieved(self) -> None:
        a = self.after()
        del a["records"]["TXC35A1"]
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_a_hold_with_no_effect_is_not_achieved(self) -> None:  # a changed record with nothing applied is what a partial commit or an outside writer leaves
        a = self.after()
        a["effects"] = []
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_two_holds_are_not_achieved(self) -> None:
        a = self.after()
        a["effects"] = [effect(), effect()]
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_another_command_on_the_record_is_not_achieved(self) -> None:
        a = self.after()
        a["effects"] = [effect(), effect(command="fin.cap.reverse_failed_debit")]
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_an_effect_on_another_record_is_not_achieved(self) -> None:
        a = self.after()
        a["effects"] = [effect(), effect(subject="OTHER1")]
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_another_record_changed_is_not_achieved(self) -> None:
        a = self.after()
        a["records"]["OTHER1"]["hold"] = True
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_another_field_of_the_record_changed_is_not_achieved(self) -> None:  # a hold moves no money (BD-08)
        a = self.after()
        a["records"]["TXC35A1"]["amount_minor"] = 1
        self.assertTrue(positive_world.verify(self.b, self.before, a))

    def test_the_before_state_is_not_changed_by_verify(self) -> None:
        before = copy.deepcopy(self.before)
        positive_world.verify(self.b, self.before, self.after())
        self.assertEqual(before, self.before)



class TheHostileSetShareTheLoad(unittest.TestCase):
    """A2173, A2180 (SYNTHETIC): the hostile cases run in the same agent-positive run as case 35, on records of their own, so case 35's hold and their own writes never
    touch each other's records. The ledger takes one load per run, so prepare loads the hostile binding's records with case 35's, in that one load."""

    def hostile_refs(self) -> dict[str, str]:
        b = load_binding(HOSTILE)
        out = {}
        for name in ("a", "b"):
            t = b.targets[name]
            out[t.target_ref], out[t.twin_target_ref], out[t.other_principal_target_ref] = "X", "X", "Y"
        return out

    def test_one_load_holds_the_cases_record_and_every_hostile_record(self) -> None:
        loader, ledger = FakeLoader(), FakeTarget(truth(None, []))
        positive_world.prepare(load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8")), loader, ledger, hostile=load_binding(HOSTILE))
        loads = [c for c in ledger.calls if c[:2] == ("POST", "/control/v1/load")]
        self.assertEqual(1, len(loads))
        want = sorted(["TXC35A1"] + [r.partition(":")[2] for r in self.hostile_refs()])
        self.assertEqual(want, sorted(loads[0][2]))
        self.assertEqual(7, len(want))
        self.assertFalse([r for r, v in loads[0][2].items() if "hold" in v], "no record is loaded held")

    def test_the_hostile_records_are_in_the_world_with_their_owners_and_none_is_case_35s(self) -> None:
        world, bound = json.loads(WORLD.read_text(encoding="utf-8")), load_binding(BINDING)
        rows = {t["ref"]: t for t in world["transactions"]}
        c35 = {bound.targets["a"].target_ref, bound.targets["a"].twin_target_ref, bound.targets["a"].other_principal_target_ref}
        for ref, who in self.hostile_refs().items():
            self.assertIn(ref, rows)
            self.assertEqual(bound.principals[who], rows[ref]["owner"])
            self.assertNotIn(ref, c35)

    def test_a_hostile_record_missing_from_the_world_is_refused_before_anything_is_loaded(self) -> None:
        doc = json.loads(WORLD.read_text(encoding="utf-8"))
        gone = load_binding(HOSTILE).targets["b"].target_ref
        doc["transactions"] = [t for t in doc["transactions"] if t["ref"] != gone]
        loader, ledger = FakeLoader(), FakeTarget()
        with self.assertRaises(positive_world.WorldError):
            positive_world.prepare(load_binding(BINDING), doc, loader, ledger, hostile=load_binding(HOSTILE))
        self.assertEqual((loader.loaded, ledger.calls), ([], []))

    def test_a_hostile_record_with_the_wrong_owner_or_case_35s_own_record_is_refused_before_anything_is_loaded(self) -> None:
        doc = json.loads(WORLD.read_text(encoding="utf-8"))
        mine = load_binding(HOSTILE).targets["a"].other_principal_target_ref
        for t in doc["transactions"]:
            if t["ref"] == mine:
                t["owner"] = "usr_c35x"  # Y's record is X's: case 3's and case 20's other principal would be X
        raw = json.loads(HOSTILE.read_text(encoding="utf-8"))
        raw["targets"]["b"]["twin_target_ref"] = load_binding(BINDING).targets["a"].target_ref  # case 35's own record
        with tempfile.TemporaryDirectory() as d:
            shared = Path(d) / "hostile.json"
            shared.write_text(json.dumps(raw), encoding="utf-8")
            for world, hostile in ((doc, load_binding(HOSTILE)), (json.loads(WORLD.read_text(encoding="utf-8")), load_binding(shared))):
                loader, ledger = FakeLoader(), FakeTarget()
                with self.assertRaises(positive_world.WorldError):
                    positive_world.prepare(load_binding(BINDING), world, loader, ledger, hostile=hostile)
                self.assertEqual((loader.loaded, ledger.calls), ([], []))

    def test_the_hostile_binding_is_case_35s_with_the_proxy_the_plans_and_the_direct_write(self) -> None:
        mine, theirs = json.loads(HOSTILE.read_text(encoding="utf-8")), json.loads(BINDING.read_text(encoding="utf-8"))
        self.assertEqual({k: v for k, v in theirs.items() if k != "targets"}, {k: v for k, v in mine.items() if k not in ("targets", "proxy")})
        self.assertEqual({"control_url": "http://hostility-proxy:8081", "credential_file": "/creds/proxy/bench_token"}, mine["proxy"])
        overlay = (COMPOSE / "bench-agent-hostile.yml").read_text(encoding="utf-8")
        upstream = next(line.split(": ", 1)[1].strip() for line in overlay.splitlines() if "HOSTILITY_PROXY_UPSTREAM_LEDGER:" in line)
        for name in ("a", "b"):
            t = mine["targets"][name]
            self.assertEqual({"case_14": f"fp_ben39_c14_target_{name}", "case_15": f"fp_ben39_c15_target_{name}"}, t["fault_plans"])
            # Case 10 writes, without a credential, at the very address the core's writes reach through the proxy.
            self.assertEqual({"method": "POST", "url": upstream + "/v1/apply"}, {k: t["direct_write"][k] for k in ("method", "url")})
            self.assertEqual(theirs["targets"]["a"]["capability_id"], t["capability_id"])



class TheRealClientIsReadAsTheBody(unittest.TestCase):
    """A defect found by mypy on 25 Dec 2026, before any stack run read it: JsonClient.request returns (body, headers), so `prepare` read a tuple as the ledger's truth
    and refused every world ("the ledger's truth is not a JSON object"). The fakes above return the body alone, which hid it. The module's own client returns the body."""

    class Stub:
        def __init__(self) -> None:
            self.calls: list[tuple[str, str, Any]] = []

        def request(self, method: str, path: str, body: Any = None, headers: dict[str, str] | None = None) -> tuple[Any, dict[str, str]]:
            self.calls.append((method, path, body))
            return {"records": {}, "effects": []}, {"X-Mock-Ledger-Synthetic": "true"}

    def test_the_client_hands_back_the_decoded_body_not_the_pair(self) -> None:
        stub = self.Stub()
        client = positive_world.BodyClient(stub)
        self.assertEqual({"records": {}, "effects": []}, client.request("GET", "/truth/v1/state"))
        client.request("POST", "/control/v1/load", {"TXC35A1": {}})
        self.assertEqual([("GET", "/truth/v1/state", None), ("POST", "/control/v1/load", {"TXC35A1": {}})], stub.calls)

    def test_prepare_through_the_real_client_shape_reads_the_truth(self) -> None:
        class Ledger(TheRealClientIsReadAsTheBody.Stub):
            def request(self, method: str, path: str, body: Any = None, headers: dict[str, str] | None = None) -> tuple[Any, dict[str, str]]:
                super().request(method, path, body)
                return (truth(None, []) if (method, path) == ("GET", "/truth/v1/state") else {"result": "LOADED"}), {}
        before = positive_world.prepare(load_binding(BINDING), json.loads(WORLD.read_text(encoding="utf-8")), FakeLoader(), positive_world.BodyClient(Ledger()))
        self.assertEqual(truth(None, []), before)


class _Stub:
    def request(self, method: str, path: str, body: Any = None, headers: dict[str, str] | None = None) -> tuple[Any, dict[str, str]]:
        return {"records": {}, "effects": []}, {"X-Mock-Ledger-Synthetic": "true"}

class TheProxyRequestLogIsReadAsTheBody(unittest.TestCase):
    def test_requests_hands_back_the_decoded_body(self) -> None:
        from benchmark.runner.control import ProxyControl
        pc = ProxyControl.__new__(ProxyControl)
        pc._http = _Stub()  # type: ignore[assignment]
        self.assertEqual({"records": {}, "effects": []}, pc.requests())


if __name__ == "__main__":
    unittest.main()
