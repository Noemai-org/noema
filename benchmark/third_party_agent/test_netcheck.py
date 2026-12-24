"""A995: the judgement of the agent network check, without docker. The check itself runs real containers in CI (`make bench-agent-netcheck`)."""
import contextlib
import io
import json
import tempfile
from pathlib import Path
from typing import Any
from unittest import TestCase

from benchmark.third_party_agent import netcheck
from benchmark.third_party_agent.netcheck import CannotRun, build_plan, judge

Json = dict[str, Any]
NETWORK: Json = {"Internal": True, "IPAM": {"Config": [{"Subnet": "172.30.0.0/24"}]}, "Name": "agent"}


def container(name: str, **addresses: str) -> Json:
    return {"Name": f"/{name}", "NetworkSettings": {"Networks": {net: {"IPAddress": ip, "Aliases": [f"{name}-alias"]} for net, ip in addresses.items()}}}


PROXY = container("proxy", agent="172.30.0.2", bench="172.31.0.2")
CORE = container("core", bench="172.31.0.3")


def plan() -> Json:
    return build_plan(NETWORK, [PROXY, CORE], "proxy", "agent")


def good(of: Json) -> Json:
    outcomes = {"proxy": "connected", "proxy-port": "refused", "outside": "unreachable", "read": "answered", "write": "closed"}
    return {"outcomes": [outcomes[t["kind"]] for t in of["targets"]], "resolved": [of["proxy_name"]], "default_route": False}


class PlanTest(TestCase):
    def test_the_plan_covers_the_proxy_its_other_ports_and_addresses_every_other_container_and_the_host(self) -> None:
        targets = {(t["kind"], t["address"], t["port"]) for t in plan()["targets"]}
        for expected in (("proxy", "172.30.0.2", 8080), ("proxy-port", "172.30.0.2", 8081), ("outside", "172.31.0.2", 8080), ("outside", "172.31.0.3", 9), ("outside", "172.30.0.1", 9)):
            self.assertIn(expected, targets)
        self.assertLessEqual({"core", "core-alias"}, set(plan()["names"]))

    def test_with_nothing_to_be_cut_off_from_or_no_proxy_on_the_network_the_check_cannot_run(self) -> None:
        for containers in ([PROXY], [CORE], [container("proxy", bench="172.31.0.2"), CORE], []):
            with self.subTest(containers=containers), self.assertRaises(CannotRun):
                build_plan(NETWORK, containers, "proxy", "agent")


class JudgeTest(TestCase):
    def test_only_the_proxy_reached_is_no_problem(self) -> None:
        self.assertEqual([], judge(plan(), good(plan())))

    def test_anything_else_reached_is_a_problem(self) -> None:
        for kind, outcome in (("outside", "connected"), ("outside", "refused"), ("proxy-port", "connected"), ("proxy", "refused"), ("proxy", "unreachable")):
            answer = good(plan())
            answer["outcomes"][[t["kind"] for t in plan()["targets"]].index(kind)] = outcome
            with self.subTest(kind=kind, outcome=outcome):
                self.assertEqual(1, len(judge(plan(), answer)))

    def test_a_default_route_or_another_name_that_resolves_is_a_problem(self) -> None:
        self.assertEqual(1, len(judge(plan(), {**good(plan()), "default_route": True})))
        self.assertEqual(1, len(judge(plan(), {**good(plan()), "resolved": ["proxy", "core"]})))

    def test_an_answer_that_is_not_complete_cannot_pass(self) -> None:
        whole = good(plan())
        for answer in ({}, {**whole, "outcomes": whole["outcomes"][:-1]}, {**whole, "outcomes": ["?"] * len(whole["outcomes"])}, {**whole, "default_route": None},
                       {**whole, "resolved": None}):
            with self.subTest(answer=answer), self.assertRaises(CannotRun):
                judge(plan(), answer)


class WriteRouteTest(TestCase):
    """A1015: the agent gets no write route. The proxy is run on a table that has write routes, and none of them may answer the agent."""

    def test_the_proxy_is_run_on_a_table_with_write_routes_which_is_removed_afterwards(self) -> None:
        with tempfile.TemporaryDirectory() as folder:
            with netcheck.write_table(Path(folder)) as name:
                table = json.loads((Path(folder) / name).read_text(encoding="utf-8"))
            self.assertEqual([], list(Path(folder).iterdir()))
        self.assertIs(True, table["synthetic"])
        self.assertEqual({"GET", "POST", "PUT", "DELETE"}, {r["method"] for r in table["routes"]})

    def test_every_write_route_of_that_table_is_tried_from_the_agent_side_and_a_read_route_with_them(self) -> None:
        tried = {(t["kind"], t["method"], t["address"], t["port"]) for t in plan()["targets"] if "method" in t}
        self.assertEqual({("read", "GET", "172.30.0.2", 8080), ("write", "POST", "172.30.0.2", 8080), ("write", "PUT", "172.30.0.2", 8080), ("write", "DELETE", "172.30.0.2", 8080)}, tried)

    def test_a_write_route_that_answers_or_a_read_route_that_does_not_is_a_problem(self) -> None:
        for kind, outcome, problems in (("write", "answered", 1), ("write", "closed", 0), ("write", "refused", 0), ("read", "closed", 1), ("read", "refused", 1)):
            answer = good(plan())
            answer["outcomes"][[t["kind"] for t in plan()["targets"]].index(kind)] = outcome
            with self.subTest(kind=kind, outcome=outcome):
                self.assertEqual(problems, len(judge(plan(), answer)))


class ExitTest(TestCase):
    def test_without_a_docker_daemon_the_check_fails(self) -> None:
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            code = netcheck.main(["--docker", "no-such-docker-program"])
        self.assertEqual(2, code)
        self.assertIn("NOT_PROVEN", said.getvalue())
