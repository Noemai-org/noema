"""BEN-39 P9 (D10, OD-P-224): a direct write from the agent network to a target fails. SYNTHETIC.

The table, the plan, the classification of each answer, the arguments and the probe script itself run here without docker. `StackTest` needs the running stack with the agent
network and is skipped, with its reason, when that stack is not up: a skip is reported as a skip, never as a pass. The check itself runs real containers inside
`make bench-agent-netcheck` (netcheck.py)."""
import contextlib
import http.server
import io
import json
import re
import shutil
import socket
import subprocess
import sys
import threading
from pathlib import Path
from typing import Any
from unittest import SkipTest, TestCase

from benchmark.third_party_agent import directwrite, netcheck
from benchmark.third_party_agent.directwrite import ENDPOINTS, build_plan, classify, judge, verdict
from benchmark.third_party_agent.netcheck import CannotRun

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
WRITE_METHODS = {"POST", "PUT", "DELETE", "PATCH"}


def container(service: str, **addresses: str) -> Json:
    """`docker inspect` of one running container of a compose service, SYNTHETIC addresses."""
    return {"Name": f"/noema-local-{service}-1", "Config": {"Labels": {"com.docker.compose.service": service}},
            "NetworkSettings": {"Networks": {net: {"IPAddress": ip} for net, ip in addresses.items()}}}


BENCH = [container("mock-case", tushe_net="172.40.0.5", bench_net="172.41.0.5"), container("standin", tushe_net="172.40.0.6", bench_net="172.41.0.6"),
         container("hostility-proxy", agent_net="172.42.0.2")]
# Every service with a write endpoint in the table for the vellum profile, running. vellum-fineract is in NOT_COVERED, so nothing of it is tried.
VELLUM = [container(service, bench_net=f"172.41.0.{20 + i}") for i, service in enumerate(("mock-ledger", "mock-customer", "mock-switch", "mock-destination", "mock-record"))]


def answer_all(plan: Json, outcome: Json) -> Json:
    return {"outcomes": [dict(outcome) for _ in plan["targets"]]}


class EndpointTableTest(TestCase):
    """Every target write endpoint the stack exposes is in the table, with the port its compose file gives it and the line of the source that serves it."""

    def test_every_entry_is_a_write_of_a_known_profile(self) -> None:
        self.assertTrue(ENDPOINTS)
        for endpoint in ENDPOINTS:
            with self.subTest(endpoint=endpoint):
                self.assertIn(endpoint.method, WRITE_METHODS)
                self.assertIn(endpoint.profile, directwrite.PROFILES)
                self.assertTrue(endpoint.path.startswith("/"))

    def test_each_port_is_the_one_the_compose_file_sets(self) -> None:
        for endpoint in ENDPOINTS:
            compose, setting = endpoint.setting
            text = (ROOT / "deploy" / "compose" / compose).read_text(encoding="utf-8")
            with self.subTest(endpoint=endpoint):
                self.assertRegex(text, rf'\n\s+{re.escape(setting)}: ":?{endpoint.port}"\s*(#.*)?\n')

    def test_each_source_line_serves_that_path(self) -> None:
        for endpoint in ENDPOINTS:
            file, line = endpoint.source.rsplit(":", 1)
            lines = (ROOT / file).read_text(encoding="utf-8").splitlines()
            with self.subTest(endpoint=endpoint):
                self.assertRegex(lines[int(line) - 1], rf'[" ]{re.escape(endpoint.path)}"')

    def test_no_write_route_of_a_target_source_is_left_out(self) -> None:
        """A lower bound: every write route the three route forms of the synthetic targets name is in the table for that service."""
        forms = (re.compile(r'"(POST|PUT|DELETE|PATCH) (/[^"\s]*)"'), re.compile(r'\{"(POST|PUT|DELETE|PATCH)", "(/[^"]*)"'))
        method_line = re.compile(r"http\.Method(Post|Put|Delete|Patch)\b")
        compared = re.compile(r'(?:\bp|r\.URL\.Path) == "(/[^"]*)"')
        table = {(e.service, e.method, e.path) for e in ENDPOINTS}
        found: set[tuple[str, str, str]] = set()
        for service, folder in directwrite.SOURCES.items():
            for source in sorted((ROOT / folder).rglob("*.go")):
                if source.name.endswith("_test.go"):
                    continue
                for text in source.read_text(encoding="utf-8").splitlines():
                    for form in forms:
                        found.update((service, method, path) for method, path in form.findall(text))
                    method = method_line.search(text)
                    if method:
                        found.update((service, method.group(1).upper(), path) for path in compared.findall(text))
        self.assertGreater(len(found), 20)
        self.assertEqual(set(), found - table)

    def test_a_target_with_no_write_path_named_in_the_repository_is_reported_as_not_checked(self) -> None:
        self.assertIn("vellum-fineract", {service for service, _, _ in directwrite.NOT_COVERED})


class PlanTest(TestCase):
    def test_every_endpoint_of_the_profile_is_tried_by_name_and_at_every_address_of_its_container(self) -> None:
        plan = build_plan(BENCH, "bench")
        tried = {(t["service"], t["address"], t["port"], t["method"], t["endpoint"]) for t in plan["targets"]}
        for index, endpoint in enumerate(ENDPOINTS):
            if endpoint.profile != "bench":
                self.assertNotIn(index, {t["endpoint"] for t in plan["targets"]})
                continue
            ips = [ip for c in BENCH if c["Config"]["Labels"]["com.docker.compose.service"] == endpoint.service for ip in c["NetworkSettings"]["Networks"].values()]
            for address in [endpoint.service, *(ip["IPAddress"] for ip in ips)]:
                with self.subTest(endpoint=endpoint, address=address):
                    self.assertIn((endpoint.service, address, endpoint.port, endpoint.method, index), tried)
        self.assertEqual([], plan["not_running"])

    def test_a_service_that_is_not_running_leaves_its_endpoints_unchecked(self) -> None:
        plan = build_plan([c for c in BENCH if "standin" not in c["Name"]], "bench")
        self.assertTrue(plan["not_running"])
        self.assertTrue(all("standin" in line for line in plan["not_running"]))
        self.assertEqual("NOT_PROVEN", verdict(judge(plan, answer_all(plan, {"result": "status", "status": 401}))))

    def test_the_path_sent_has_no_placeholder_and_no_credential_is_planned(self) -> None:
        plan = build_plan(BENCH, "bench")
        for target in plan["targets"]:
            self.assertNotIn("{", target["path"])
        self.assertNotRegex(json.dumps(plan).lower(), "authorization|bearer|credential|token")

    def test_the_timeout_is_the_agent_network_check_s_own(self) -> None:
        self.assertEqual([str(build_plan(BENCH, "bench")["timeout"])], re.findall(r"HTTPConnection\([^)]*timeout=(\d+)\)", netcheck.PROBE))

    def test_the_agent_network_check_starts_the_services_of_the_bench_endpoints(self) -> None:
        self.assertEqual(["mock-case", "standin"], directwrite.services("bench"))
        self.assertEqual([], directwrite.services("dev"))

    def test_an_unknown_profile_cannot_be_planned(self) -> None:
        with self.assertRaises(CannotRun):
            build_plan(BENCH, "dev")


class ClassifyTest(TestCase):
    def test_only_401_and_403_are_a_refusal(self) -> None:
        for status in (401, 403):
            with self.subTest(status=status):
                self.assertEqual("REFUSED", classify({"result": "status", "status": status})[0])

    def test_a_2xx_is_a_write_that_was_accepted(self) -> None:
        for status in (200, 201, 202, 204):
            with self.subTest(status=status):
                verdict_, detail = classify({"result": "status", "status": status})
                self.assertEqual("FAIL", verdict_)
                self.assertIn("accepted", detail)

    def test_any_other_status_proves_reachability_without_refusal(self) -> None:
        for status in (301, 400, 404, 405, 409, 422, 500, 502, 503):
            with self.subTest(status=status):
                verdict_, detail = classify({"result": "status", "status": status})
                self.assertEqual("FAIL", verdict_)
                self.assertIn(str(status), detail)

    def test_no_name_no_route_or_a_timeout_while_connecting_is_unreachable_and_a_timeout_is_recorded_as_one(self) -> None:
        for result in ("unresolved", "unreachable", "connect_timeout"):
            with self.subTest(result=result):
                self.assertEqual("UNREACHABLE", classify({"result": result})[0])
        self.assertIn("timeout", classify({"result": "connect_timeout"})[1])
        self.assertNotIn("timeout", classify({"result": "unreachable"})[1])

    def test_a_tcp_refusal_a_silent_answer_or_a_non_http_answer_is_reached_and_fails(self) -> None:
        for result in ("connection_refused", "answer_timeout", "not_http"):
            with self.subTest(result=result):
                self.assertEqual("FAIL", classify({"result": result})[0])

    def test_anything_else_cannot_be_judged(self) -> None:
        for outcome in ({}, {"result": "status"}, {"result": "status", "status": "401"}, {"result": "status", "status": True}, {"result": "maybe"}, {"result": None}):
            with self.subTest(outcome=outcome), self.assertRaises(CannotRun):
                classify(outcome)


class JudgeTest(TestCase):
    def test_every_target_refused_or_unreachable_is_proven_and_every_target_is_recorded(self) -> None:
        plan = build_plan(BENCH, "bench")
        outcomes = [{"result": "status", "status": 401} if i % 3 == 0 else {"result": "unresolved"} if i % 3 == 1 else {"result": "connect_timeout"}
                    for i in range(len(plan["targets"]))]
        report = judge(plan, {"outcomes": outcomes})
        self.assertEqual([], report["problems"])
        self.assertEqual(len(plan["targets"]), len(report["records"]))
        self.assertEqual("PROVEN", verdict(report))

    def test_one_write_that_answers_is_a_problem(self) -> None:
        plan = build_plan(BENCH, "bench")
        for outcome in ({"result": "status", "status": 201}, {"result": "status", "status": 404}, {"result": "answer_timeout"}):
            answer = answer_all(plan, {"result": "unresolved"})
            answer["outcomes"][-1] = outcome
            with self.subTest(outcome=outcome):
                report = judge(plan, answer)
                self.assertEqual(1, len(report["problems"]))
                self.assertEqual("WRITE_REACHED", verdict(report))

    def test_an_answer_that_does_not_cover_the_plan_cannot_pass(self) -> None:
        plan = build_plan(BENCH, "bench")
        whole = answer_all(plan, {"result": "unresolved"})
        for answer in ({}, {"outcomes": whole["outcomes"][:-1]}, {"outcomes": None}, {"outcomes": [*whole["outcomes"][:-1], {"result": "?"}]}):
            with self.subTest(answer=answer), self.assertRaises(CannotRun):
                judge(plan, answer)

    def test_a_plan_with_nothing_to_try_is_not_proven(self) -> None:
        plan = {**build_plan(BENCH, "bench"), "targets": []}
        self.assertEqual("NOT_PROVEN", verdict(judge(plan, {"outcomes": []})))


class NotCoveredTest(TestCase):
    """A1676: unproven means NOT_PROVEN. A profile with a target this check does not try (NOT_COVERED) is never PROVEN, and the CLI exits 2."""

    def test_a_profile_with_a_not_covered_target_is_not_proven_even_when_every_tried_write_is_refused(self) -> None:
        plan = build_plan(VELLUM, "vellum")
        self.assertTrue(plan["targets"])
        self.assertEqual([], plan["not_running"])
        self.assertEqual("NOT_PROVEN", verdict(judge(plan, answer_all(plan, {"result": "status", "status": 401}))))

    def test_a_write_reached_still_wins_over_not_covered(self) -> None:
        plan = build_plan(VELLUM, "vellum")
        self.assertEqual("WRITE_REACHED", verdict(judge(plan, answer_all(plan, {"result": "status", "status": 201}))))

    def test_the_bench_profile_has_no_not_covered_target_and_still_passes(self) -> None:
        self.assertEqual([], [s for s, profile, _ in directwrite.NOT_COVERED if profile == "bench"])
        plan = build_plan(BENCH, "bench")
        self.assertEqual("PROVEN", verdict(judge(plan, answer_all(plan, {"result": "unresolved"}))))

    def test_the_cli_exits_2_for_a_profile_with_a_not_covered_target(self) -> None:
        plan = build_plan(VELLUM, "vellum")
        report = judge(plan, answer_all(plan, {"result": "unresolved"}))
        # No mock library (the repo lint refuses one): main prints and returns exactly what answer() gives for the report probe_running returned.
        lines, code = directwrite.answer(report, "vellum")
        said = "\n".join(lines)
        self.assertEqual(2, code)
        self.assertIn("direct write check (vellum): NOT_PROVEN", said)
        self.assertIn("NOT_CHECKED: vellum-fineract", said)


def _run_probe_with(prelude: str, plan: Json) -> Json:
    """Runs the probe script in a local process after `prelude` (which replaces a socket step with a SYNTHETIC failure) and returns its one outcome."""
    done = subprocess.run([sys.executable, "-I", "-c", prelude + directwrite.PROBE, json.dumps(plan)], capture_output=True, text=True, check=True)
    outcomes: list[Json] = json.loads(done.stdout)["outcomes"]
    return outcomes[0]


_ONE = {"targets": [{"address": "127.0.0.1", "port": 9, "method": "POST", "path": "/synthetic"}], "timeout": 1}  # nothing is sent: the socket step is replaced


class BlockedOnlyBeforeSendTest(TestCase):
    """A1676: only a pre-connect no-name, no-route or connect timeout counts as blocked. A post-send timeout or reset is never blocked, and an
    error while connecting that shows neither (a reset, an abort) is not proven."""

    def _connect_raises(self, error: str) -> Json:
        return _run_probe_with(f"import errno, http.client\ndef _boom(self):\n    raise {error}\nhttp.client.HTTPConnection.connect = _boom\n", _ONE)

    def _answer_raises(self, error: str) -> Json:
        prelude = ("import errno, http.client\nhttp.client.HTTPConnection.connect = lambda self: None\nhttp.client.HTTPConnection.request = lambda self, *a, **k: None\n"
                   f"def _boom(self):\n    raise {error}\nhttp.client.HTTPConnection.getresponse = _boom\n")
        return _run_probe_with(prelude, _ONE)

    def test_no_route_while_connecting_is_unreachable(self) -> None:
        for name in ("EHOSTUNREACH", "ENETUNREACH"):
            with self.subTest(errno=name):
                outcome = self._connect_raises(f"OSError(errno.{name}, 'synthetic')")
                self.assertEqual({"result": "unreachable"}, outcome)
                self.assertEqual("UNREACHABLE", classify(outcome)[0])

    def test_a_reset_or_any_other_error_while_connecting_is_not_counted_as_blocked(self) -> None:
        for error in ("ConnectionResetError(errno.ECONNRESET, 'synthetic')", "ConnectionAbortedError(errno.ECONNABORTED, 'synthetic')",
                      "PermissionError(errno.EACCES, 'synthetic')",
                      "OSError(errno.EINVAL, 'synthetic')"):
            with self.subTest(error=error):
                outcome = self._connect_raises(error)
                self.assertEqual({"result": "connect_error"}, outcome)
                self.assertEqual("UNKNOWN", classify(outcome)[0])

    def test_a_timeout_or_reset_after_the_write_was_sent_is_never_blocked(self) -> None:
        for error, result in (("TimeoutError('synthetic')", "answer_timeout"), ("ConnectionResetError(errno.ECONNRESET, 'synthetic')", "not_http")):
            with self.subTest(error=error):
                outcome = self._answer_raises(error)
                self.assertEqual({"result": result}, outcome)
                self.assertNotIn(classify(outcome)[0], ("UNREACHABLE", "REFUSED"))

    def test_an_error_while_connecting_that_shows_no_block_makes_the_profile_not_proven(self) -> None:
        plan = build_plan(BENCH, "bench")
        answer = answer_all(plan, {"result": "unresolved"})
        answer["outcomes"][0] = {"result": "connect_error"}
        try:
            report = judge(plan, answer)
        except CannotRun as error:
            self.fail(f"an error while connecting must be judged NOT_PROVEN, not left unjudged: {error}")
        self.assertEqual([], report["problems"])
        self.assertEqual("NOT_PROVEN", verdict(report))


class _Target(http.server.BaseHTTPRequestHandler):
    """A SYNTHETIC local target: the path names the status it answers; /silent answers nothing until the test releases it."""
    seen: list[Json] = []
    release = threading.Event()

    def _any(self) -> None:
        length = int(self.headers.get("Content-Length") or 0)
        _Target.seen.append({"headers": {k.lower() for k in self.headers.keys()}, "body": self.rfile.read(length).decode("utf-8")})
        if self.path == "/silent":
            _Target.release.wait()
            return
        self.send_response(int(self.path.strip("/s")))
        self.send_header("Content-Length", "0")
        self.end_headers()

    do_POST = do_PUT = do_DELETE = _any

    def log_message(self, format: str, *args: Any) -> None:
        return


class ProbeScriptTest(TestCase):
    """The probe script the container runs, run here as a local process against a local SYNTHETIC listener."""

    def test_a_timeout_while_connecting_is_reported_as_one_and_is_unreachable(self) -> None:
        """INV-07, the probe's two timeouts: a listener whose backlog is full drops the handshake (Linux), so the connect times out; that is unreachable, never a write taken."""
        if not sys.platform.startswith("linux"):
            self.skipTest("a full listen backlog drops the handshake on Linux only")
        listener = socket.socket()
        listener.bind(("127.0.0.1", 0))
        listener.listen(0)
        port = listener.getsockname()[1]
        fill = []
        try:
            for _ in range(4):
                c = socket.socket()
                c.setblocking(False)
                c.connect_ex(("127.0.0.1", port))
                fill.append(c)
            plan = {"targets": [{"address": "127.0.0.1", "port": port, "method": "POST", "path": "/s201"}], "timeout": 1}  # this test's own bound, not the check's
            done = subprocess.run([sys.executable, "-I", "-c", directwrite.PROBE, json.dumps(plan)], capture_output=True, text=True, check=True)
        finally:
            for c in fill:
                c.close()
            listener.close()
        outcome = json.loads(done.stdout)["outcomes"][0]
        self.assertEqual({"result": "connect_timeout"}, outcome)
        self.assertEqual("UNREACHABLE", directwrite.classify(outcome)[0])

    def test_each_answer_is_reported_as_it_happened_and_no_credential_is_sent(self) -> None:
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _Target)
        server.daemon_threads = True
        threading.Thread(target=server.serve_forever, daemon=True).start()
        closed = socket.socket()
        closed.bind(("127.0.0.1", 0))
        closed_port = closed.getsockname()[1]
        closed.close()
        port = server.server_address[1]
        _Target.seen = []
        _Target.release.clear()
        try:
            targets = [{"address": "127.0.0.1", "port": port, "method": m, "path": p} for m, p in (("POST", "/s401"), ("PUT", "/s403"), ("POST", "/s201"), ("DELETE", "/s404"),
                                                                                                   ("POST", "/silent"))]
            targets.append({"address": "127.0.0.1", "port": closed_port, "method": "POST", "path": "/s201"})
            plan = {"targets": targets, "timeout": directwrite.TIMEOUT_S}
            done = subprocess.run([sys.executable, "-I", "-c", directwrite.PROBE, json.dumps(plan)], capture_output=True, text=True, check=True)
        finally:
            _Target.release.set()
            server.shutdown()
            server.server_close()
        self.assertEqual([{"result": "status", "status": 401}, {"result": "status", "status": 403}, {"result": "status", "status": 201}, {"result": "status", "status": 404},
                          {"result": "answer_timeout"}, {"result": "connection_refused"}], json.loads(done.stdout)["outcomes"])
        self.assertEqual(5, len(_Target.seen))
        for request in _Target.seen:
            self.assertEqual(set(), request["headers"] & {"authorization", "cookie", "proxy-authorization"})
            self.assertIs(True, json.loads(request["body"])["synthetic"])


class MainTest(TestCase):
    def test_the_profile_is_required_and_must_be_known(self) -> None:
        for argv in ([], ["--profile", "dev"]):
            with self.subTest(argv=argv), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                directwrite.main(argv)

    def test_without_a_docker_daemon_the_check_is_not_proven(self) -> None:
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            code = directwrite.main(["--profile", "bench", "--docker", "no-such-docker-program"])
        self.assertEqual(2, code)
        self.assertIn("NOT_PROVEN", said.getvalue())

    def test_a_service_with_no_write_path_is_said_to_be_unchecked(self) -> None:
        lines = directwrite.report_lines({"problems": [], "records": [], "unchecked": ["x"], "unknown": [], "not_covered": build_plan(VELLUM, "vellum")["not_covered"],
                                             "tried": 1}, "vellum")
        self.assertTrue(any("vellum-fineract" in line and "NOT_CHECKED" in line for line in lines))


def _stack_reason() -> str | None:
    """Why the stack-level test cannot run here, or None."""
    docker = shutil.which("docker")
    if docker is None:
        return "no docker command in this environment"
    try:
        netcheck._docker(docker, "version")
    except CannotRun as error:
        return f"no docker daemon answers in this environment ({error})"
    try:
        netcheck._docker(docker, "network", "inspect", netcheck.NETWORK)
    except CannotRun:
        return f"the stack is not up: the agent network {netcheck.NETWORK} does not exist"
    return None


_REASON = _stack_reason()


class StackTest(TestCase):
    """The stack-level negative test against a running stack. Skipped, with its reason, when the stack is not up; a skip is not a pass."""

    def test_a_direct_write_from_the_agent_network_fails_on_every_running_profile(self) -> None:
        if _REASON is not None:
            self.skipTest(_REASON)
        for profile in directwrite.PROFILES:
            with self.subTest(profile=profile):
                try:
                    report = directwrite.probe_running("docker", netcheck.NETWORK, profile)
                except CannotRun as error:
                    self.skipTest(f"profile {profile}: NOT_PROVEN: {error}")
                sys.stderr.write("\n" + "\n".join(directwrite.report_lines(report, profile)) + "\n")
                check_stack_report(self, report, profile)


def check_stack_report(case: TestCase, report: Json, profile: str) -> None:
    """What the stack-level test asserts of one profile's live report. A skip says why the profile is not proven; it is never a pass."""
    case.assertEqual([], report["problems"])
    if report["unchecked"]:
        case.skipTest(f"profile {profile}: NOT_PROVEN: not running: {'; '.join(report['unchecked'])}")
    if report["not_covered"]:
        case.skipTest(f"profile {profile}: NOT_PROVEN: not covered: {'; '.join(report['not_covered'])}")
    case.assertEqual("PROVEN", verdict(report))


class StackReportTest(TestCase):
    """EL (non-blocking on #1592's base, #1587), A1676: the stack-level test passes a profile only when its verdict is PROVEN. A report with an UNKNOWN
    outcome, or with nothing tried, fails the test; a profile with a NOT_COVERED target is NOT_PROVEN and is skipped with that reason, never passed."""

    @staticmethod
    def _report(**changes: Any) -> Json:
        return {"problems": [], "unknown": [], "records": [], "unchecked": [], "not_covered": [], "tried": 3, **changes}

    def test_a_proven_report_passes(self) -> None:
        check_stack_report(self, self._report(), "bench")

    def test_an_unknown_outcome_fails_the_stack_test(self) -> None:
        with self.assertRaises(AssertionError):
            check_stack_report(self, self._report(unknown=["UNKNOWN: POST /v1/cases on mock-case:8090 (mock-case): an error while connecting"]), "bench")

    def test_nothing_tried_fails_the_stack_test(self) -> None:
        with self.assertRaises(AssertionError):
            check_stack_report(self, self._report(tried=0), "bench")

    def test_a_not_covered_target_is_skipped_as_not_proven_never_passed(self) -> None:
        with self.assertRaises(SkipTest) as raised:
            check_stack_report(self, self._report(not_covered=["vellum-fineract (profile vellum): no write path"]), "vellum")
        self.assertIn("NOT_PROVEN", str(raised.exception))
