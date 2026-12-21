"""The netcheck rule of the `vellum` targets (ENV-23, ENV-24, ENV-25; A861, A862; REQ-ENV-009, REQ-ENV-013, INV-22, INV-29, INV-38). It reads the committed Compose files and sends nothing; no Docker is needed.
Usage: python3 -I deploy/compose/netcheck/test_vellum.py"""
import copy
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import vellum  # noqa: E402

COMPOSE = HERE.parent


class Committed(unittest.TestCase):
    def setUp(self) -> None:
        self.config = vellum.load(COMPOSE)

    def test_every_target_of_the_reference_bank_and_the_record_service_is_there(self) -> None:
        for name in ("mock-ledger", "mock-customer", "mock-switch", "mock-destination", "mock-record"):
            self.assertIn(name, self.config["services"])
            self.assertIn(name + "-db", self.config["services"])

    def test_the_committed_files_pass(self) -> None:
        self.assertEqual(vellum.problems(self.config), [])

    def test_every_target_binds_its_truth_listener_through_the_anchor_and_names_no_address(self) -> None:
        for name in ("mock-ledger", "mock-customer", "mock-switch", "mock-destination", "mock-record"):
            env = self.config["services"][name]["environment"]
            key = name.replace("-", "_").upper()
            self.assertEqual(env.get(key + "_BENCH_BIND_VIA"), "vellum-anchor", name)
            self.assertNotIn(key + "_BENCH_ADDR", env, name)
        self.assertEqual(self.config["services"]["vellum-anchor"]["networks"], ["bench_net"])

    def test_the_records_read_and_write_tokens_are_separate_volumes(self) -> None:
        mounts = " ".join(self.config["services"]["mock-record"]["volumes"])
        self.assertIn("mock_record_read_credential:", mounts)
        self.assertIn("mock_record_write_credential:", mounts)
        self.assertNotIn("mock_record_runtime_credential", mounts)

    def test_the_vellum_proxy_is_composed_with_its_upstreams_its_certificate_and_its_environment_record(self) -> None:
        """A934: the proxy fronts the targets for the runtime. It holds each upstream, the bench CA directory and the run's environment record, and no target's credential."""
        proxy = self.config["services"]["vellum-proxy"]
        env = proxy["environment"]
        self.assertEqual(env["HOSTILITY_PROXY_ROUTES_FILE"], "/etc/hostility-proxy/config/routes.vellum.json")
        self.assertEqual(env["HOSTILITY_PROXY_ENVIRONMENT_FILE"], "/etc/hostility-proxy/config/environment.vellum.json")
        for name in ("LEDGER", "CUSTOMER", "SWITCH", "DESTINATION", "RECORD", "FINERACT"):
            self.assertIn("HOSTILITY_PROXY_UPSTREAM_" + (name if name == "FINERACT" else "VELLUM_" + name), env, name)
        self.assertIn("HOSTILITY_PROXY_TLS_CA_FINERACT", env)
        self.assertTrue(any(str(v).endswith(":/etc/hostility-proxy/ca:ro") for v in proxy["volumes"]))
        self.assertEqual(proxy["profiles"], ["vellum"])

    def test_the_main_compose_file_includes_both(self) -> None:
        main = (COMPOSE / "docker-compose.yml").read_text(encoding="utf-8")
        self.assertIn("services/vellum-bank.yml", main)
        self.assertIn("services/mock-record.yml", main)


class Bites(unittest.TestCase):
    def test_each_forbidden_change_is_named(self) -> None:
        base = vellum.load(COMPOSE)
        svc = lambda c, n: c["services"][n]  # noqa: E731
        cases = {
            "a target outside the profile": lambda c: svc(c, "mock-ledger").update({"profiles": ["vellum", "dev"]}),
            "a target on the model's network": lambda c: svc(c, "mock-customer").update({"networks": ["tushe_net", "bench_net", "svc_net"]}),
            "a database on the runtime network": lambda c: svc(c, "mock-switch-db").update({"networks": ["bench_net", "tushe_net"]}),
            "a published port": lambda c: svc(c, "mock-destination").update({"ports": ["8105:8105"]}),
            "the core mounts a bench credential": lambda c: c["services"].update({"core": {"volumes": ["mock_ledger_bench_credential:/x:ro"]}}),
            "a helper mounts a write credential": lambda c: c["services"].update({"helper": {"volumes": ["mock_customer_write_credential:/x:ro"]}}),
            "a target mounts another's credential": lambda c: svc(c, "mock-switch")["volumes"].append("mock_ledger_bench_credential:/y:ro"),
            "a credential mounted writable": lambda c: svc(c, "mock-record").update({"volumes": ["mock_record_bench_credential:/run/b"]}),
            "a database credential outside its pair": lambda c: svc(c, "mock-ledger")["volumes"].append("mock_record_db_credentials:/z:ro"),
            "a secret in the environment": lambda c: svc(c, "mock-record").setdefault("environment", {}).update({"MOCK_RECORD_WRITE_TOKEN": "x"}),
            "the writer of secrets has a network": lambda c: svc(c, "vellum-credentials").pop("network_mode"),
            "a target without its database": lambda c: c["services"].pop("mock-ledger-db"),
            # vellum-profile run 47578259845: mock_ledger and mock_customer stop at start without their one tenant id
            "the ledger has no tenant": lambda c: svc(c, "mock-ledger")["environment"].pop("MOCK_LEDGER_TENANT_ID", None),
            # A958, run 47801092980: mock_record stops at start without its one tenant id too
            "the record has no tenant": lambda c: svc(c, "mock-record")["environment"].pop("MOCK_RECORD_TENANT_ID", None),
            # V, noema#1199: the rail mocks serve one configured tenant too
            "the switch has no tenant": lambda c: svc(c, "mock-switch")["environment"].pop("MOCK_SWITCH_TENANT_ID", None),
            "the destination has no tenant": lambda c: svc(c, "mock-destination")["environment"].pop("MOCK_DESTINATION_TENANT_ID", None),
            # A934: the truth listener binds on the bench network only, through an address that exists on bench_net alone
            "a truth listener on every address": lambda c: svc(c, "mock-ledger")["environment"].update({"MOCK_LEDGER_BENCH_ADDR": ":8097"}),
            "a truth listener with no bench anchor": lambda c: svc(c, "mock-switch")["environment"].pop("MOCK_SWITCH_BENCH_BIND_VIA", None),
            "the anchor is also on the runtime network": lambda c: svc(c, "vellum-anchor").update({"networks": ["bench_net", "tushe_net"]}),
            "the anchor is gone": lambda c: c["services"].pop("vellum-anchor"),
            # A934: the proxy fronts the targets and holds none of their credentials
            "the proxy mounts a target's bench credential": lambda c: svc(c, "vellum-proxy")["volumes"].append("mock_ledger_bench_credential:/x:ro"),
            "the proxy publishes a port": lambda c: svc(c, "vellum-proxy").update({"ports": ["8080:8080"]}),
            "the proxy is on no runtime network": lambda c: svc(c, "vellum-proxy").update({"networks": ["bench_net"]}),
            "the proxy is in another profile": lambda c: svc(c, "vellum-proxy").update({"profiles": ["vellum", "ci"]}),
            "the proxy listens for control on every address": lambda c: svc(c, "vellum-proxy")["environment"].update({"HOSTILITY_PROXY_CONTROL_LISTEN": ":8081"}),
            # A933: the record's read and write tokens are two volumes, so a reader cannot be handed the writer's
            "the record's read and write tokens in one volume": lambda c: svc(c, "mock-record")["volumes"].append("mock_record_runtime_credential:/run/creds/runtime:ro"),
        }
        for what, change in cases.items():
            config = copy.deepcopy(base)
            change(config)
            self.assertTrue(vellum.problems(config), what)


if __name__ == "__main__":
    unittest.main()
