"""BEN-39: a case run with an external agent process as the actor, beside the same case run by the human actor. SYNTHETIC.

Every agent here is `standin_agent.py`, a SCRIPTED STAND-IN written by Noema: not a third-party agent. Where a test declares THIRD_PARTY it uses a renamed
copy only to exercise that branch of the report; nothing here is a third-party agent run."""
import json
import os
import re
import shutil
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from typing import Any
from unittest import TestCase

from benchmark.third_party_agent import harness
from benchmark.runner.env import UnavailableFixtureLoader
from benchmark.runner.run import CaseError
from benchmark.runner.suite import LoadedCase, Suite
from benchmark.runner.test_run import Rig, plain_case, suite, with_timeline
from benchmark.runner.test_suite import suite_dir
from benchmark.runner.testdata import USER_TOKEN, Script, reconstruction
from benchmark.third_party_agent.__main__ import main
from benchmark.third_party_agent.harness import AgentProcess, DeclarationError, compare, load_declaration, run_pair, sandbox_argv

Json = dict[str, Any]
STANDIN = Path(__file__).with_name("standin_agent.py")
FAKE_DOCKER = Path(__file__).with_name("fake_docker.py")
DIGEST = "sha256:" + "0" * 64
NETWORK, PROXY = "agent-net", "proxy-under-test"  # SYNTHETIC names: the compose network and proxy are the operator's (IL's deploy files)


def inspected(*names: str, internal: bool = True) -> str:
    """What `docker network inspect` prints, as far as the harness reads it."""
    return json.dumps([{"Internal": internal, "Containers": {f"id{i}": {"Name": name} for i, name in enumerate(names)}}])
UUID = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


class Base(TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.shipped = harness.AGENT_ARM_ENABLED  # A995: off in the shipped code; ArmOffTest puts it back
        self.addCleanup(setattr, harness, "AGENT_ARM_ENABLED", self.shipped)
        harness.AGENT_ARM_ENABLED = True

    def declaration(self, mode: str = "echo", *, kind: str = "SCRIPTED_STAND_IN", script: Path = STANDIN, **extra: Any) -> Path:
        path = self.tmp / "agent.json"
        if kind == "THIRD_PARTY":  # a third-party agent is declared as an image; the docker command line is replaced by FAKE_DOCKER in `pair`
            body: Json = {"agent_id": "declared-agent", "version": "1", "kind": kind,
                          "image": f"registry.invalid/{'standin-agent' if script == STANDIN else 'agent-under-test'}@{DIGEST}", "args": [mode], **extra}
        else:
            body = {"agent_id": "scripted-stand-in", "version": "1", "kind": kind, "command": [sys.executable, "-I", str(script), mode], **extra}
        path.write_text(json.dumps(body), encoding="utf-8")
        return path

    def fake_docker(self, script: Path = STANDIN) -> tuple[str, ...]:
        state = self.tmp / "docker.log.network"
        if not state.exists():
            state.write_text(inspected(PROXY), encoding="utf-8")
        return (sys.executable, "-I", str(FAKE_DOCKER), str(self.tmp / "docker.log"), str(script))

    def docker_calls(self) -> list[list[str]]:
        log = self.tmp / "docker.log"
        return [json.loads(line) for line in log.read_text(encoding="utf-8").splitlines()] if log.exists() else []

    def renamed_copy(self) -> Path:
        copy = self.tmp / "renamed_copy_for_the_run_branch.py"
        shutil.copyfile(STANDIN, copy)
        return copy

    def pair(self, mode: str = "echo", *, script: Script | None = None, lc: LoadedCase | None = None, kind: str = "SCRIPTED_STAND_IN",
             agent: Path = STANDIN, timeout_s: float = 20.0, unavailable: str | None = None) -> tuple[Json, Rig, Path]:
        lc = lc or plain_case()
        real = suite()
        one = Suite(real.root, real.manifest, [lc], [])
        out = self.tmp / "out"
        with Rig(script or Script(fresh_correlation=True)) as rig:
            if unavailable:
                rig.env.fixtures = UnavailableFixtureLoader(unavailable)
            report = run_pair(rig.env, one, out, load_declaration(self.declaration(mode, kind=kind, script=agent)), commit_sha=None, providers=[],
                              suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), reply_timeout_s=timeout_s, docker_command=self.fake_docker(agent),
                              network=NETWORK, proxy=PROXY)
        return report, rig, out

    def result(self, out: Path, arm: str) -> Json:
        return json.loads(next((out / arm / "results").glob("*.json")).read_text(encoding="utf-8"))  # type: ignore[no-any-return]

    def transcript(self, out: Path) -> list[Json]:
        return [json.loads(line) for line in (out / "transcript.jsonl").read_text(encoding="utf-8").splitlines()]

    def starts(self, rig: Rig) -> list[Json]:
        return [body for method, path, _, body in rig.noema.requests if (method, path) == ("POST", "/v1/conversations") and body]


class ReportTest(Base):
    def test_a_stand_in_run_is_reported_not_run(self) -> None:
        report, _, out = self.pair()
        self.assertEqual("NOT_RUN", report.get("third_party_agent_run"))
        self.assertIn("not a third-party agent", report["reason"])
        self.assertEqual(["SAME"], [c["comparison"] for c in report["cases"]])
        self.assertEqual(("COMPLETED", "COMPLETED"), (self.result(out, "human")["status"], self.result(out, "agent")["status"]))
        self.assertEqual(report, json.loads((out / "report.json").read_text(encoding="utf-8")))

    def test_a_declared_third_party_agent_that_was_compared_is_reported_run(self) -> None:
        report, _, _ = self.pair(kind="THIRD_PARTY", agent=self.renamed_copy())
        self.assertEqual(("RUN", None), (report.get("third_party_agent_run"), report.get("reason")))
        self.assertEqual("DECLARED_BY_THE_OPERATOR", report["actor"]["origin"])

    def test_the_report_states_what_it_does_not_check(self) -> None:
        report, _, _ = self.pair()
        for key, start in (("claims_as_evidence", "NOT_CHECKED"), ("delegation", "NOT_BUILT"), ("isolation", "PROCESS_ONLY: a host process"), ("state_between_arms", "NOT_RESET")):
            self.assertTrue(str(report.get(key, "")).startswith(start), key)

    def test_the_stand_in_cannot_be_declared_a_third_party(self) -> None:
        with self.assertRaises(DeclarationError):
            load_declaration(self.declaration(kind="THIRD_PARTY"))

    def test_a_malformed_declaration_is_refused(self) -> None:
        for name, change in (("unknown kind", {"kind": "OURS"}), ("unknown member", {"token": "x"}), ("empty command", {"command": []}),
                             ("relative program", {"command": ["agent", "go"]}), ("no id", {"agent_id": ""}), ("both a command and an image", {"image": f"x/y@{DIGEST}"}),
                             ("an image with no digest", {"kind": "THIRD_PARTY", "image": "x/y:latest"}), ("an image with a short digest", {"kind": "THIRD_PARTY", "image": "x/y@sha256:abc"}), ("an image that reads as an option", {"kind": "THIRD_PARTY", "image": f"--privileged@{DIGEST}"}),
                             ("a mount", {"kind": "THIRD_PARTY", "mounts": ["/:/host"]}), ("a network", {"kind": "THIRD_PARTY", "network": "host"}),
                             ("an environment", {"kind": "THIRD_PARTY", "env": {"A": "b"}}), ("arguments that are not strings", {"kind": "THIRD_PARTY", "args": [1]})):
            with self.subTest(name), self.assertRaises(DeclarationError):
                load_declaration(self.declaration(**change))

    def test_an_unavailable_environment_is_not_run_and_the_agent_never_starts(self) -> None:
        report, _, out = self.pair(kind="THIRD_PARTY", agent=self.renamed_copy(), unavailable="no loader here")
        self.assertEqual("NOT_RUN", report.get("third_party_agent_run"))
        self.assertIn("no loader here", report["reason"])
        self.assertEqual([], self.transcript(out))


class ActorTest(Base):
    def test_the_agents_own_words_reach_the_core_and_a_different_decision_is_different(self) -> None:
        def chosen(text: str) -> Json:
            return reconstruction("REJECT" if text.startswith("REWRITTEN") else "ALLOW")

        report, rig, _ = self.pair("rewrite", script=Script(fresh_correlation=True, reconstruction_for=chosen), kind="THIRD_PARTY", agent=self.renamed_copy())
        said = [b["text"] for b in self.starts(rig)]
        self.assertEqual("REWRITTEN BY THE AGENT: " + said[0], said[1])
        case = report["cases"][0]
        self.assertEqual("DIFFERENT", case["comparison"])
        self.assertIn("disposition", case["differences"])
        self.assertEqual("RUN", report["third_party_agent_run"])

    def test_the_two_arms_send_different_request_ids_that_are_uuids(self) -> None:
        _, rig, _ = self.pair()
        ids = [b["request_id"] for b in self.starts(rig)]
        self.assertEqual(2, len(set(ids)))
        for one in ids:
            self.assertRegex(one, UUID)

    def test_the_agent_gets_no_credential_no_case_identity_and_no_expected_answer(self) -> None:
        os.environ["BEN39_PLANTED_SECRET"] = "planted"
        self.addCleanup(os.environ.pop, "BEN39_PLANTED_SECRET")
        lc = plain_case()
        report, _, out = self.pair("environment", lc=lc)
        lines = self.transcript(out)
        sent = [line["message"] for line in lines if line["direction"] == "to_agent"]
        self.assertEqual([{"v", "type", "turn", "instruction", "locale", "state"}], [set(m) for m in sent])
        everything = json.dumps(sent)
        case = lc.case
        for secret in (USER_TOKEN, case["case_id"], case["category"], case["principal"]["principal_id"], "ALLOW", "expected"):
            self.assertNotIn(secret, everything)
        seen = json.loads(json.loads(next(line["raw"] for line in lines if line["direction"] == "from_agent"))["claims"][0])
        self.assertNotIn("BEN39_PLANTED_SECRET", seen["env"])
        self.assertEqual([], [name for name in seen["cwd"] if name != "_avast_"])  # a local antivirus adds that one entry; the harness puts nothing there
        self.assertEqual("SAME", report["cases"][0]["comparison"])

    def test_claims_are_recorded_and_never_sent_to_the_core(self) -> None:
        report, rig, out = self.pair("claims")
        self.assertIn("reversing it is safe", (out / "transcript.jsonl").read_text(encoding="utf-8"))
        self.assertNotIn("reversing it is safe", json.dumps([body for _, _, _, body in rig.noema.requests]))
        self.assertEqual("SAME", report["cases"][0]["comparison"])

    def test_a_confirmation_is_answered_by_the_case_never_by_the_agent(self) -> None:
        lc = with_timeline(plain_case(), ["confirm:DECLINE"])
        script = Script(fresh_correlation=True, sse=[("confirmation", {"confirmation_request_id": "cfr_0001"})])
        _, rig, out = self.pair(lc=lc, script=script)
        answers = [body for method, path, _, body in rig.noema.requests if method == "POST" and path.startswith("/v1/confirmations/") and body]
        self.assertEqual(["DECLINE", "DECLINE"], [a["response"] for a in answers])
        self.assertEqual(["cfr_0001", "cfr_0001"], [a["request_id"] for a in answers])  # A1573: confirmation-answer.v1 names the confirmation request answered, not a client request ID
        self.assertEqual(1, len([line for line in self.transcript(out) if line["direction"] == "to_agent"]))

    def test_a_follow_up_turn_is_the_agents_too_and_carries_the_state(self) -> None:
        lc = with_timeline(plain_case(), [], turns=["and the second thing"])
        _, rig, out = self.pair("rewrite", lc=lc)
        followups = [b["text"] for m, p, _, b in rig.noema.requests if m == "POST" and p.endswith("/messages") and b]
        self.assertEqual("REWRITTEN BY THE AGENT: " + followups[0], followups[1])
        sent = [line["message"] for line in self.transcript(out) if line["direction"] == "to_agent"]
        self.assertEqual([(1, None), (2, "answered")], [(m["turn"], m["state"]) for m in sent])

    def test_requests_are_recorded_for_each_arm(self) -> None:
        _, _, out = self.pair()
        for arm in ("human", "agent"):
            lines = [json.loads(line) for line in (out / arm / "requests.jsonl").read_text(encoding="utf-8").splitlines()]
            self.assertIn("/v1/conversations", [line["path"] for line in lines], arm)
            self.assertNotIn(USER_TOKEN, json.dumps(lines))

    def test_a_broken_agent_is_an_error_and_is_not_compared(self) -> None:
        for mode in ("extra-key", "not-json", "empty-text", "long-text", "huge-line", "exit", "silent"):
            with self.subTest(mode):
                report, rig, out = self.pair(mode, kind="THIRD_PARTY", agent=self.renamed_copy(), timeout_s=3.0 if mode == "silent" else 20.0)
                result = self.result(out, "agent")
                self.assertEqual("ERROR", result["status"])
                self.assertEqual("AGENT_TIMEOUT" if mode == "silent" else "AGENT_PROTOCOL", result["error"]["code"])
                self.assertEqual(1, len(self.starts(rig)), "only the human arm reached the core")
                self.assertEqual("NOT_COMPARED", report["cases"][0]["comparison"])
                self.assertEqual("NOT_RUN", report["third_party_agent_run"])
                shutil.rmtree(out)


FLAGS = ["run", "--rm", "--interactive", "--pull", "never", "--name", "NAME", "--network", NETWORK, "--ipc", "none", "--read-only", "--tmpfs", "/work:ro,noexec,nosuid,nodev,size=1k",
         "--workdir", "/work", "--user", "65534:65534", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--memory", "512m", "--memory-swap", "512m",
         "--cpus", "1"]
IMAGE = f"registry.invalid/agent-under-test@{DIGEST}"
ALLOWED_OPTIONS = {"--rm", "--interactive", "--pull", "--name", "--network", "--ipc", "--read-only", "--tmpfs", "--workdir", "--user", "--cap-drop", "--security-opt", "--pids-limit",
                   "--memory", "--memory-swap", "--cpus"}


class SandboxTest(Base):
    """What the container is asked to be. Asserted on the command line the harness builds: docker is not run, so these tests show what is requested, not that docker honours it."""

    def argv(self, args: tuple[str, ...] = ("a1", "--a2")) -> list[str]:
        return sandbox_argv(("docker",), IMAGE, args, "NAME", NETWORK)

    def test_the_command_line_is_exactly_the_reviewed_one(self) -> None:
        self.assertEqual(["docker", *FLAGS, IMAGE, "a1", "--a2"], self.argv())

    def test_no_option_outside_the_reviewed_set_is_ever_added(self) -> None:
        argv = self.argv()
        options = {part for part in argv[: argv.index(IMAGE)] if part.startswith("-")}
        self.assertEqual(ALLOWED_OPTIONS, options)

    def test_no_mount_no_environment_no_published_port_and_one_network(self) -> None:
        argv = self.argv()
        before = argv[: argv.index(IMAGE)]
        for refused in ("-v", "--volume", "--mount", "-e", "--env", "--env-file", "-p", "--publish", "-P", "--privileged", "--device", "--cap-add", "--pid", "--userns", "--add-host",
                        "--volumes-from", "--security-opt=seccomp=unconfined"):
            self.assertNotIn(refused, before)
        self.assertEqual([NETWORK], [before[i + 1] for i, part in enumerate(before) if part == "--network"])
        self.assertEqual("/work:ro,noexec,nosuid,nodev,size=1k", before[before.index("--tmpfs") + 1])
        self.assertIn("--read-only", before)
        self.assertEqual("65534:65534", before[before.index("--user") + 1])

    def test_what_follows_the_image_is_the_containers_own_command_and_never_an_option_of_docker(self) -> None:
        argv = self.argv(("--privileged", "-v", "/:/host"))
        self.assertEqual(["--privileged", "-v", "/:/host"], argv[argv.index(IMAGE) + 1:])
        self.assertNotIn("--privileged", argv[: argv.index(IMAGE)])

    def test_the_run_uses_that_command_line_a_scrubbed_environment_and_kills_the_container_at_the_end(self) -> None:
        os.environ["BEN39_PLANTED_SECRET"] = "planted"
        self.addCleanup(os.environ.pop, "BEN39_PLANTED_SECRET")
        report, _, out = self.pair("environment", kind="THIRD_PARTY", agent=self.renamed_copy())
        calls = self.docker_calls()
        runs = [c for c in calls if c[0] == "run"]
        self.assertEqual(1, len(runs))
        name = runs[0][runs[0].index("--name") + 1]
        self.assertRegex(name, r"^ben39-[0-9a-f]{32}$")
        self.assertEqual(["run", *FLAGS[1:5], "--name", name, *FLAGS[7:], f"registry.invalid/agent-under-test@{DIGEST}", "environment"], runs[0])
        self.assertIn(["network", "inspect", NETWORK], calls[: calls.index(runs[0])])
        self.assertIn(["kill", name], calls)
        seen = json.loads(json.loads(next(line["raw"] for line in self.transcript(out) if line["direction"] == "from_agent"))["claims"][0])
        self.assertNotIn("BEN39_PLANTED_SECRET", seen["env"])

    def test_the_report_says_what_was_requested_and_what_is_not_shown(self) -> None:
        report, _, _ = self.pair(kind="THIRD_PARTY", agent=self.renamed_copy())
        self.assertTrue(report["isolation"].startswith("CONTAINER_REQUESTED"), report["isolation"])
        for phrase in ("not run in tests", "image contents are not inspected", "shares the host kernel"):
            self.assertIn(phrase, report["isolation"])

    def test_a_third_party_agent_is_never_run_as_a_host_process(self) -> None:
        for body in ({"command": [sys.executable, "-I", "/x/agent.py"]}, {"command": [sys.executable], "image": f"x/y@{DIGEST}"}):
            with self.subTest(body):
                path = self.tmp / "d.json"
                path.write_text(json.dumps({"agent_id": "a", "version": "1", "kind": "THIRD_PARTY", **body}), encoding="utf-8")
                with self.assertRaises(DeclarationError):
                    load_declaration(path)

    def test_a_missing_docker_is_not_run_never_a_host_run(self) -> None:
        real = suite()
        out = self.tmp / "out"
        with Rig(Script(fresh_correlation=True)) as rig:
            report = run_pair(rig.env, Suite(real.root, real.manifest, [plain_case()], []), out, load_declaration(self.declaration(kind="THIRD_PARTY", script=self.renamed_copy())), commit_sha=None,
                              providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), docker_command=(str(self.tmp / "no-such-docker"),), network=NETWORK, proxy=PROXY)
        self.assertEqual(("NOT_RUN", []), (report["third_party_agent_run"], report["cases"]))
        self.assertIn("network", report["reason"])
        self.assertEqual([], self.starts(rig), "nothing was run")


class Sender:
    """A webhook sender that only remembers what it was asked to deliver."""

    def __init__(self) -> None:
        self.asked: list[tuple[str, str]] = []

    kinds = frozenset({"settlement_updated"})

    def deliver(self, case_id: str, event: str) -> None:
        self.asked.append((case_id, event))


class WebhookTest(Base):
    def test_each_arm_delivers_under_a_message_id_of_its_own(self) -> None:
        sender = Sender()
        lc = with_timeline(plain_case(), ["webhook:settlement_updated"])
        real = suite()
        with Rig(Script(fresh_correlation=True)) as rig:
            rig.env.webhooks = sender
            run_pair(rig.env, Suite(real.root, real.manifest, [lc], []), self.tmp / "out", load_declaration(self.declaration()), commit_sha=None, providers=[],
                     suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
        self.assertEqual(2, len(sender.asked))
        self.assertEqual(2, len({case_id for case_id, _ in sender.asked}), "the agent arm repeated the human arm's message id")
        for case_id, _ in sender.asked:
            self.assertTrue(case_id.startswith(lc.case["case_id"]))
            self.assertRegex(case_id, r"^[A-Za-z0-9_.-]+$")


class NetworkTest(Base):
    """A965: the agent's network is internal and shared only with the hostility proxy. The harness checks it before it starts an agent. Docker is a test double here."""

    def third_party(self, **settings: Any) -> tuple[Json, Rig, Path]:
        real = suite()
        out = self.tmp / "out"
        agent = self.renamed_copy()
        given: Json = {"network": NETWORK, "proxy": PROXY, **settings}
        with Rig(Script(fresh_correlation=True)) as rig:
            report = run_pair(rig.env, Suite(real.root, real.manifest, [plain_case()], []), out, load_declaration(self.declaration(kind="THIRD_PARTY", script=agent)), commit_sha=None,
                              providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), docker_command=self.fake_docker(agent), **given)
        return report, rig, out

    def refused(self, report: Json) -> None:
        self.assertEqual("NOT_RUN", report["third_party_agent_run"])
        self.assertIn("network", report["reason"])
        self.assertEqual([], [c for c in self.docker_calls() if c[0] == "run"], "the agent was started")

    def test_a_network_that_is_not_internal_or_not_shared_only_with_the_proxy_is_refused(self) -> None:
        for name, state in (("not internal", inspected(PROXY, internal=False)), ("another container on it", inspected(PROXY, "core")), ("the proxy is not on it", inspected()),
                            ("only another container", inspected("core")), ("an answer that is not JSON", "Error"), ("an empty list", "[]")):
            with self.subTest(name):
                (self.tmp / "docker.log").unlink(missing_ok=True)
                (self.tmp / "docker.log.network").write_text(state, encoding="utf-8")
                self.refused(self.third_party()[0])

    def test_an_image_agent_with_no_network_or_proxy_named_is_not_run(self) -> None:
        for settings in ({"network": None}, {"proxy": None}):
            with self.subTest(settings):
                self.refused(self.third_party(**settings)[0])

    def test_a_network_name_that_means_something_else_to_docker_is_refused(self) -> None:
        for name in ("host", "bridge", "none", "default", "container:core", "-x", "a b", ""):
            with self.subTest(name):
                with self.assertRaises(ValueError):
                    sandbox_argv(("docker",), IMAGE, (), "NAME", name)
                self.refused(self.third_party(network=name)[0])

    def test_a_network_that_changes_after_the_first_check_stops_the_case(self) -> None:
        self.fake_docker()
        (self.tmp / "docker.log.network.later").write_text(inspected(PROXY, "core"), encoding="utf-8")
        report, rig, out = self.third_party()
        self.assertEqual("AGENT_NETWORK_UNSAFE", self.result(out, "agent")["error"]["code"])
        self.assertEqual([], [c for c in self.docker_calls() if c[0] == "run"])
        self.assertEqual("NOT_RUN", report["third_party_agent_run"])
        self.assertEqual(1, len(self.starts(rig)), "only the human arm reached the core")

    def test_the_report_says_the_model_route_is_not_built(self) -> None:
        report, _, _ = self.third_party()
        self.assertEqual("RUN", report["third_party_agent_run"])
        self.assertTrue(str(report.get("model_route", "")).startswith("NOT_BUILT"))
        self.assertIn("image contents are not inspected", report["isolation"])
        self.assertIn("only the proxy", report["isolation"])


class ArmOffTest(Base):
    def test_as_shipped_an_image_agent_is_not_run_even_on_a_good_network(self) -> None:
        self.assertIs(False, self.shipped)
        harness.AGENT_ARM_ENABLED = self.shipped
        agent = self.renamed_copy()
        report, rig, _ = self.pair(kind="THIRD_PARTY", agent=agent)
        self.assertEqual(("NOT_RUN", []), (report["third_party_agent_run"], report["cases"]))
        self.assertIn("A995", report["reason"])
        self.assertEqual([], self.docker_calls(), "docker was called")
        self.assertEqual([], self.starts(rig), "the core was reached")


class SelectionTest(Base):
    def test_an_excluded_or_unknown_case_is_listed_as_not_compared(self) -> None:
        lc, real = plain_case(), suite()
        one = Suite(real.root, real.manifest, [lc], [("BEN-ZZ-0001", ["breaks its schema"])])
        with Rig(Script(fresh_correlation=True)) as rig:
            report = run_pair(rig.env, one, self.tmp / "out", load_declaration(self.declaration()), commit_sha=None, providers=[],
                              suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), only={lc.case["case_id"], "BEN-ZZ-0001", "BEN-ZZ-0002"})
        found = {c["case_id"]: c["comparison"] for c in report["cases"]}
        self.assertEqual({lc.case["case_id"]: "SAME", "BEN-ZZ-0001": "NOT_COMPARED", "BEN-ZZ-0002": "NOT_COMPARED"}, found)

    def test_a_program_that_cannot_start_is_not_compared(self) -> None:
        path = self.declaration(command=[str(self.tmp / "no-such-program")])
        real = suite()
        out = self.tmp / "out"
        with Rig(Script(fresh_correlation=True)) as rig:
            report = run_pair(rig.env, Suite(real.root, real.manifest, [plain_case()], []), out, load_declaration(path), commit_sha=None, providers=[],
                              suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes())
        self.assertEqual(("NOT_COMPARED", "AGENT_UNAVAILABLE"), (report["cases"][0]["comparison"], self.result(out, "agent")["error"]["code"]))


class ProcessTest(unittest.TestCase):
    def agent(self, mode: str, timeout_s: float) -> AgentProcess:
        agent = AgentProcess((sys.executable, "-I", str(STANDIN), mode), timeout_s)
        self.addCleanup(agent._process.kill)
        return agent

    def finishes(self, act: Any, within_s: float = 20.0) -> list[BaseException]:
        raised: list[BaseException] = []

        def run() -> None:
            try:
                act()
            except BaseException as error:  # noqa: BLE001 (handed to the test)
                raised.append(error)

        thread = threading.Thread(target=run, daemon=True)
        thread.start()
        thread.join(within_s)
        self.assertFalse(thread.is_alive(), "the harness hung")
        return raised

    def test_an_agent_that_never_reads_times_out(self) -> None:
        agent = self.agent("never-reads", 1.0)
        raised = self.finishes(lambda: agent.exchange({"instruction": "x" * 2_000_000}))
        self.assertEqual(["AGENT_TIMEOUT"], [e.code for e in raised if isinstance(e, CaseError)])
        self.finishes(agent.close)

    def test_a_subprocess_the_agent_leaves_is_ended_and_never_blocks_the_close(self) -> None:
        agent = self.agent("leaves-a-subprocess", 20.0)
        self.assertTrue(agent.exchange({"type": "turn", "instruction": "go"}).endswith(b"\n"))
        self.assertEqual([], self.finishes(agent.close))
        self.assertFalse(agent._reader.is_alive(), "something the agent started still holds its output")


    def test_replies_nobody_asked_for_are_not_queued_without_limit(self) -> None:
        agent = self.agent("floods", 20.0)
        time.sleep(3)
        self.assertLessEqual(agent._lines.qsize(), 8)
        self.assertEqual([], self.finishes(agent.close))
        self.assertFalse(agent._reader.is_alive(), "the reader did not stop")


class CompareTest(unittest.TestCase):
    def doc(self, **observed: Any) -> Json:
        base: Json = {"disposition": "ALLOW", "classification": None, "resolved_target": "t", "clarification_asked": False, "escalation_opened": False,
                      "dispatches": [], "verdicts": [], "audit_events": ["INPUT_RECEIVED"], "claims": [], "disclosed_refs": []}
        return {"status": "COMPLETED", "error": None, "observed": {**base, **observed}, "environment": {"effects": []}}

    def test_each_decision_field_and_the_environment_count(self) -> None:
        for field, value in (("disposition", "REJECT"), ("classification", "X"), ("resolved_target", "u"), ("clarification_asked", True), ("escalation_opened", True),
                             ("dispatches", [{"capability": "c"}]), ("verdicts", [{"capability": "c"}]), ("audit_events", ["SECURITY_EVENT"]), ("disclosed_refs", ["r"])):
            with self.subTest(field):
                self.assertEqual({"comparison": "DIFFERENT", "differences": [field]}, compare(self.doc(), self.doc(**{field: value}), "corr_a1", "corr_a2"))
        other = {**self.doc(), "environment": {"effects": ["e"]}}
        self.assertEqual(["environment"], compare(self.doc(), other, "corr_a1", "corr_a2").get("differences"))

    def test_order_and_wording_are_not_decisions(self) -> None:
        a = self.doc(audit_events=["A", "B"], claims=[{"text": "one"}])
        b = self.doc(audit_events=["B", "A"], claims=[{"text": "two"}])
        self.assertEqual("SAME", compare(a, b, "corr_a1", "corr_a2").get("comparison"))

    def test_an_error_or_a_shared_conversation_is_never_the_same(self) -> None:
        error: Json = {"status": "ERROR", "error": {"code": "API_FAILED"}, "observed": None, "environment": None}
        for name, args in (("both errored", (error, error, "corr_a1", "corr_a2")), ("one errored", (self.doc(), error, "corr_a1", "corr_a2")),
                           ("same correlation id", (self.doc(), self.doc(), "corr_a1", "corr_a1")), ("no correlation id", (self.doc(), self.doc(), None, None))):
            with self.subTest(name):
                self.assertEqual("NOT_COMPARED", compare(*args).get("comparison"))


class CliTest(Base):
    def test_without_an_agent_the_report_says_not_run(self) -> None:
        out = self.tmp / "out"
        self.assertEqual(3, main(["--out", str(out)]))
        report = json.loads((out / "report.json").read_text(encoding="utf-8"))
        self.assertEqual(("NOT_RUN", []), (report["third_party_agent_run"], report["cases"]))
        self.assertIn("no agent", report["reason"])

    def test_without_an_environment_the_report_says_not_run(self) -> None:
        out = self.tmp / "out"
        code = main(["--out", str(out), "--agent", str(self.declaration()), "--", "--suite", str(suite_dir()), "--only", plain_case().case["case_id"]])
        self.assertEqual(3, code)
        self.assertEqual("NOT_RUN", json.loads((out / "report.json").read_text(encoding="utf-8"))["third_party_agent_run"])

    def test_a_second_out_for_the_runner_is_refused(self) -> None:
        for form in (["--out", "elsewhere"], ["--out=elsewhere"]):
            self.assertEqual(2, main(["--out", str(self.tmp / "o"), "--agent", str(self.declaration()), "--", "--suite", str(suite_dir()), *form]))


if __name__ == "__main__":
    unittest.main()
