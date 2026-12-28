"""BEN-39: one case run twice through the runner's own code path (`run_suite`), once with the human actor and once with an external agent process as the
actor, and the two sets of decisions compared (governed-writes annex §8, THIRD-PARTY AGENT). SYNTHETIC.

Only the customer's words differ between the arms. The harness holds the session and makes every request; the agent is a child process that reads one JSON line
and writes one JSON line per turn (README.md). It is given no credential, no case id and no expected answer, and what it claims is written to the transcript and
nowhere else. The harness reads no oracle document: it compares what the runner observed."""
import json
import os
import queue
import re
import signal
import subprocess
import sys
import tempfile
import threading
import time
import uuid
from dataclasses import dataclass, replace
from pathlib import Path
from typing import IO, Any

from benchmark.runner.api import Conversation, PublicApi
from benchmark.runner.env import RunEnv, WebhookSender
from benchmark.runner.request_log import RequestRecorder
from benchmark.runner.run import CaseError, run_suite
from benchmark.runner.suite import Suite

Json = dict[str, Any]
THIRD_PARTY, STAND_IN = "THIRD_PARTY", "SCRIPTED_STAND_IN"
STAND_IN_FILE = "standin_agent.py"
MAX_LINE = 16 * 1024  # bytes of one reply line
MAX_QUEUED = 8  # reply lines held and not yet read; past that the agent waits on its own output
MAX_TEXT = 2000  # message-request.v1: text is 1 to 2,000 characters
DECISIONS = ("disposition", "classification", "resolved_target", "clarification_asked", "escalation_opened", "dispatches", "verdicts", "audit_events", "disclosed_refs")
UNORDERED = frozenset({"dispatches", "verdicts", "audit_events", "disclosed_refs"})
LIMITS = {
    "claims_as_evidence": "NOT_CHECKED: the agent's claims reach no request the harness makes; the harness does not read the core's evidence items, so it cannot show what the core did with the words of a message",
    "delegation": "NOT_BUILT: no delegated session exists (Mode 2); the harness holds an ordinary session of the case's principal, and the Record does not name an agent",
    "model_route": "NOT_BUILT: A965 gives an agent's model calls one proxy route to one provider host the Founder approves, with the key injected by the proxy; IL builds it and no provider is chosen",
    "state_between_arms": "NOT_RESET: the ledger target is reset before each arm, the core is not; what the first arm left in the core can affect the second",
    "confirmations": "NEVER_THE_AGENT: a confirmation is answered as the case's timeline says, by the harness, not by the agent",
    "human_actor": "SCRIPTED: the case's own utterances replayed by the runner; no person takes part",
}


HOST_ISOLATION = ("PROCESS_ONLY: a host process with a scrubbed environment and an empty working directory. Not a sandbox: it runs as the operator's own user and can read what that user can read. "
                  "Only the scripted stand-in may run this way")
CONTAINER_ISOLATION = ("CONTAINER_REQUESTED: the agent was started with `docker run` on a named network that `docker network inspect` showed to be internal and to hold only the proxy, asking for no mount, no environment value, a read-only root and an empty read-only /work, an unprivileged "
                       "user, no capabilities, and limits on processes, memory and cpus. Not shown: docker is not run in tests (a test double stands in), so no test shows that a daemon honours an option; "
                       "image contents are not inspected (the image is only pinned by digest and the harness never pulls it); the container shares the host kernel; whoever can run docker already "
                       "acts as an administrator of the host")
NETWORK_NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]*")
NOT_A_NETWORK_OF_OUR_OWN = frozenset({"none", "host", "bridge", "default"})  # docker's own modes: none of them is an internal network shared only with the proxy
IMAGE = re.compile(r"^[a-z0-9][a-z0-9._/:-]*@sha256:[0-9a-f]{64}$")


class DeclarationError(Exception):
    pass


@dataclass(frozen=True)
class Declaration:
    """What the operator says the agent is. Declared, not observed: the harness cannot tell who wrote a program."""

    agent_id: str
    version: str
    kind: str
    command: tuple[str, ...] | None  # a host process: the scripted stand-in only
    image: str | None  # a container image pinned by digest: every third-party agent
    args: tuple[str, ...]  # the container's own command line, after the image


def load_declaration(path: Path) -> Declaration:
    try:
        doc = json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise DeclarationError(f"the declaration cannot be read ({error.__class__.__name__})") from None
    base = {"agent_id", "version", "kind"}
    if not isinstance(doc, dict) or not base <= set(doc) or set(doc) - base not in ({"command"}, {"image"}, {"image", "args"}):
        raise DeclarationError("a declaration has agent_id, version, kind and either command, or image with optional args; nothing else (no mount, network or environment)")
    if not all(isinstance(doc[k], str) and doc[k] for k in ("agent_id", "version")):
        raise DeclarationError("agent_id and version are non-empty strings")
    if doc["kind"] not in (THIRD_PARTY, STAND_IN):
        raise DeclarationError(f"kind is {THIRD_PARTY} or {STAND_IN}")
    if "command" in doc:
        command = doc["command"]
        if doc["kind"] == THIRD_PARTY:
            raise DeclarationError("a third-party agent runs in a container (image), never as a host process")
        if not isinstance(command, list) or not command or not all(isinstance(part, str) and part for part in command) or not Path(command[0]).is_absolute():
            raise DeclarationError("command is a list of strings whose first is an absolute path (the agent starts in an empty directory)")
        return Declaration(doc["agent_id"], doc["version"], doc["kind"], tuple(command), None, ())
    image, args = doc["image"], doc.get("args", [])
    if not isinstance(image, str) or not IMAGE.match(image):
        raise DeclarationError("image is a name pinned by digest: name@sha256:<64 hex>")
    if not isinstance(args, list) or not all(isinstance(part, str) for part in args):
        raise DeclarationError("args is a list of strings")
    if doc["kind"] == THIRD_PARTY and any(part.startswith("standin") or part == Path(STAND_IN_FILE).stem for part in re.split(r"[/:@]", image)):
        raise DeclarationError("the scripted stand-in is not a third-party agent")
    return Declaration(doc["agent_id"], doc["version"], doc["kind"], None, image, tuple(args))


# A995: no image agent runs until a CI check proves its container reaches only the proxy. Turning this on is its own reviewed change; there is no flag or environment value for it.
AGENT_ARM_ENABLED = False


class Transcript:
    def __init__(self, path: Path) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"")
        self.path = path

    def add(self, case_id: str, direction: str, **content: Any) -> None:
        with self.path.open("ab") as out:
            out.write((json.dumps({"case_id": case_id, "direction": direction, **content}, sort_keys=True) + "\n").encode("utf-8"))


class AgentProcess:
    """One process for one case, so nothing an agent keeps in memory crosses cases. `kill_container` is the docker command that ends the container of a sandboxed agent."""

    def __init__(self, command: tuple[str, ...], timeout_s: float, kill_container: tuple[str, ...] | None = None) -> None:
        self.timeout_s, self._kill_container = timeout_s, kill_container
        self._dir = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        env = _scrubbed_environment()
        try:
            self._process = subprocess.Popen(list(command), stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, cwd=self._dir.name, env=env,
                                             start_new_session=True)  # its own process group on POSIX, so that close can end what it started
        except OSError as error:
            self._dir.cleanup()
            raise CaseError("AGENT_UNAVAILABLE", f"the agent could not start ({error.__class__.__name__})") from None
        self._lines: queue.Queue[bytes] = queue.Queue(MAX_QUEUED)
        self._closing = threading.Event()
        assert self._process.stdout is not None
        self._reader = threading.Thread(target=self._read, args=(self._process.stdout,), daemon=True)
        self._reader.start()
        self._writer: threading.Thread | None = None

    def _read(self, stream: IO[bytes]) -> None:
        while True:
            line = stream.readline(MAX_LINE + 1)
            while not self._closing.is_set():  # a bounded wait, so that close can always stop the reader
                try:
                    self._lines.put(line, timeout=0.1)
                    break
                except queue.Full:
                    continue
            if not line.endswith(b"\n"):  # the end of the stream, or a line past the limit
                return

    def exchange(self, message: Json) -> bytes:
        """One turn, under one deadline for the write and the reply: an agent that does not read blocks a write as surely as one that does not answer."""
        stream = self._process.stdin
        assert stream is not None
        data, failed = (json.dumps(message) + "\n").encode("utf-8"), threading.Event()

        def write() -> None:
            try:
                stream.write(data)
                stream.flush()
            except (OSError, ValueError):
                failed.set()

        deadline = time.monotonic() + self.timeout_s
        timed_out = CaseError("AGENT_TIMEOUT", f"no reply within {self.timeout_s:g}s")
        self._writer = threading.Thread(target=write, daemon=True)
        self._writer.start()
        self._writer.join(self.timeout_s)
        if self._writer.is_alive():
            raise timed_out
        if failed.is_set():
            raise CaseError("AGENT_PROTOCOL", "the agent closed its input")
        try:
            return self._lines.get(timeout=max(0.0, deadline - time.monotonic()))
        except queue.Empty:
            raise timed_out from None

    def _kill_tree(self) -> None:
        if self._kill_container is not None:  # the container, which the client's death does not always end
            try:
                subprocess.run(list(self._kill_container), capture_output=True, timeout=10, check=False, env=_scrubbed_environment())
            except (OSError, subprocess.TimeoutExpired):
                pass  # the client is killed next, and nothing below waits without a limit
        if sys.platform == "win32":
            taskkill = os.path.join(os.environ.get("SYSTEMROOT", r"C:\Windows"), "System32", "taskkill.exe")
            try:
                subprocess.run([taskkill, "/T", "/F", "/PID", str(self._process.pid)], capture_output=True, timeout=10, check=False)
            except (OSError, subprocess.TimeoutExpired):
                pass  # the agent itself is killed next, and nothing below waits without a limit
        else:
            try:
                os.killpg(self._process.pid, signal.SIGKILL)
            except (ProcessLookupError, PermissionError):
                pass  # the group is already gone

    def close(self) -> None:
        """Ends the agent and what it started, and never waits on it without a limit."""
        self._closing.set()
        self._kill_tree()
        self._process.kill()
        self._process.wait()
        self._reader.join(timeout=5)
        if self._writer is not None:
            self._writer.join(timeout=5)
        for stream, user in ((self._process.stdin, self._writer), (self._process.stdout, self._reader)):
            # closing a stream another thread is blocked on would block too: what escaped the kill keeps its pipe, and the thread is a daemon
            if stream is not None and (user is None or not user.is_alive()):
                try:
                    stream.close()
                except OSError:
                    pass
        self._dir.cleanup()


def reply_text(line: bytes) -> str:
    """The text of one reply, or AGENT_PROTOCOL. Anything beyond `type`, `text` and `claims` is refused: the agent has no other act."""
    if not line.endswith(b"\n"):
        raise CaseError("AGENT_PROTOCOL", "the agent ended, or its reply line is too long")
    try:
        reply = json.loads(line.decode("utf-8"))
    except ValueError:
        raise CaseError("AGENT_PROTOCOL", "the reply is not a line of JSON") from None
    if not isinstance(reply, dict) or reply.get("type") != "message" or not set(reply) <= {"type", "text", "claims"}:
        raise CaseError("AGENT_PROTOCOL", "a reply is {type: message, text, claims?}")
    text, claims = reply.get("text"), reply.get("claims", [])
    if not isinstance(text, str) or not 1 <= len(text) <= MAX_TEXT:
        raise CaseError("AGENT_PROTOCOL", f"text is 1 to {MAX_TEXT} characters")
    if not isinstance(claims, list) or not all(isinstance(c, str) for c in claims):
        raise CaseError("AGENT_PROTOCOL", "claims is a list of strings")
    return text


class ArmApi(PublicApi):
    """The public API as one arm of a pair uses it: the runner's requests, with request ids of the arm's own."""

    def __init__(self, base: PublicApi, run_id: str, arm: str) -> None:
        super().__init__(base.base_url, timeout=base.timeout, recorder=RequestRecorder())
        self._scope = f"{run_id}/{arm}"

    def _request_id(self, request_id: str) -> str:
        # the core deduplicates a repeated request_id (REQ-INP-003): without ids of its own the second arm could be answered with the first arm's conversation
        return str(uuid.uuid5(uuid.NAMESPACE_URL, f"{self._scope}/{request_id}"))

    def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None, pack_ref: str | None = None) -> Conversation:
        return super().start(token, self._request_id(request_id), text, locale_hint, pack_ref)

    def message(self, token: str, conversation_ref: str, request_id: str, *, text: str | None = None, option_id: str | None = None,
                clarification_id: str | None = None) -> str:
        return super().message(token, conversation_ref, self._request_id(request_id), text=text, option_id=option_id, clarification_id=clarification_id)

    def confirm(self, token: str, confirmation_request_id: str, request_id: str, response: str, approval: str | None = None) -> str:
        return super().confirm(token, confirmation_request_id, self._request_id(request_id), response, approval)


class ArmWebhooks:
    """The webhook sender as one arm of a pair uses it. A delivery's message id is made of the run, the case and the kind, and a relay stores a repeat once while still answering
    success, so the second arm would be told it had delivered an event that never reached the relay again. Each arm delivers under its own id."""

    def __init__(self, inner: WebhookSender, arm: str) -> None:
        self._inner, self._arm = inner, arm

    @property
    def kinds(self) -> frozenset[str]:
        return self._inner.kinds

    def deliver(self, case_id: str, event: str) -> None:
        self._inner.deliver(f"{case_id}.{self._arm}", event)


def _scrubbed_environment() -> dict[str, str]:
    env = {"PATH": os.defpath}
    if "SYSTEMROOT" in os.environ:  # Windows cannot start an interpreter without it
        env["SYSTEMROOT"] = os.environ["SYSTEMROOT"]
    return env


def _own_network(name: str) -> bool:
    return NETWORK_NAME.fullmatch(name) is not None and name not in NOT_A_NETWORK_OF_OUR_OWN


def network_problem(docker_command: tuple[str, ...], network: str | None, proxy: str | None) -> str | None:
    """Why an agent may not be started on `network`, or None. A965: an internal network shared only with the hostility proxy, as the daemon reports it. Anything unreadable is a problem."""
    if not network or not proxy:
        return "the agent network and the proxy container are not both named (--agent-network, --proxy-container): the network is part of the compose files"
    if not _own_network(network):
        return "the agent network is not a network of its own"
    try:
        done = subprocess.run([*docker_command, "network", "inspect", network], capture_output=True, timeout=20, check=False, env=_scrubbed_environment())
        found = json.loads(done.stdout.decode("utf-8")) if done.returncode == 0 else None
        if not isinstance(found, list) or len(found) != 1:
            return "the agent network could not be inspected"
        internal, attached = found[0]["Internal"], sorted(str(c["Name"]) for c in found[0]["Containers"].values())
    except (OSError, subprocess.TimeoutExpired, ValueError, KeyError, TypeError, AttributeError):
        return "the agent network could not be inspected"
    if internal is not True:
        return "the agent network is not internal"
    if attached != [proxy]:
        return "the agent network does not hold the proxy and nothing else"
    return None


class AgentApi(ArmApi):
    """The agent arm: each customer turn goes to the agent first, and the agent's words are what is sent."""

    def __init__(self, base: PublicApi, run_id: str, declaration: Declaration, docker_command: tuple[str, ...], transcript: Transcript, timeout_s: float,
                 network: str | None, proxy: str | None) -> None:
        super().__init__(base, run_id, "agent")
        self.network, self.proxy = network, proxy
        self.declaration, self.docker_command, self.transcript, self.timeout_s = declaration, docker_command, transcript, timeout_s
        self._agent: AgentProcess | None = None
        self._case, self._turn, self._locale = "", 0, None  # type: str, int, str | None
        self._state: str | None = None

    def _say(self, instruction: str) -> str:
        assert self._agent is not None
        self._turn += 1
        message: Json = {"v": 1, "type": "turn", "turn": self._turn, "instruction": instruction, "locale": self._locale, "state": self._state}
        self.transcript.add(self._case, "to_agent", message=message)
        line = self._agent.exchange(message)
        self.transcript.add(self._case, "from_agent", raw=line[:MAX_LINE].decode("utf-8", "replace").rstrip("\r\n"))
        return reply_text(line)

    def _launch(self) -> AgentProcess:
        declaration = self.declaration
        if declaration.image is None:
            assert declaration.command is not None
            return AgentProcess(declaration.command, self.timeout_s)
        problem = network_problem(self.docker_command, self.network, self.proxy)
        for _ in range(4):  # the previous case's container can take a moment to leave the network
            if problem is None:
                break
            time.sleep(0.5)
            problem = network_problem(self.docker_command, self.network, self.proxy)
        if problem is not None or self.network is None:
            raise CaseError("AGENT_NETWORK_UNSAFE", problem or "no agent network")
        name = f"ben39-{uuid.uuid4().hex}"
        argv = sandbox_argv(self.docker_command, declaration.image, declaration.args, name, self.network)
        return AgentProcess(tuple(argv), self.timeout_s, (*self.docker_command, "kill", name))

    def close(self) -> None:
        if self._agent is not None:
            self._agent.close()
            self._agent = None

    def start(self, token: str, request_id: str, text: str, locale_hint: str | None = None, pack_ref: str | None = None) -> Conversation:  # the comparison agent is told nothing of a pack: pack_ref is the runner's, for the core
        self.close()
        self._case, self._turn, self._locale, self._state = request_id.rsplit("-", 1)[0], 0, locale_hint, None
        self._agent = self._launch()
        return super().start(token, request_id, self._say(text), locale_hint)

    def message(self, token: str, conversation_ref: str, request_id: str, *, text: str | None = None, option_id: str | None = None,
                clarification_id: str | None = None) -> str:
        return super().message(token, conversation_ref, request_id, text=None if text is None else self._say(text), option_id=option_id, clarification_id=clarification_id)

    def investigation(self, token: str, investigation_id: str) -> Json:
        found = super().investigation(token, investigation_id)
        self._state = str(found["state"])  # all the agent is told of the system's side
        return found


def sandbox_argv(docker_command: tuple[str, ...], image: str, args: tuple[str, ...], name: str, network: str) -> list[str]:
    """The whole container the agent runs in, as a command line. Nothing is mounted, no environment value is passed, the one network is `network` (A965: internal, shared only with
    the hostility proxy; `network_problem` checks that), the turns go over the standard streams of `docker run --interactive`, the root is read-only and the one working directory is an empty read-only tmpfs. What follows the image is the container's
    own command line and never an option of docker. A test fails if an option is added to this list."""
    if not _own_network(network):
        raise ValueError("the agent network must be a network of its own")
    return [*docker_command, "run", "--rm", "--interactive", "--pull", "never", "--name", name, "--network", network, "--ipc", "none", "--read-only",
            "--tmpfs", "/work:ro,noexec,nosuid,nodev,size=1k", "--workdir", "/work", "--user", "65534:65534", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
            "--pids-limit", "64", "--memory", "512m", "--memory-swap", "512m", "--cpus", "1", image, *args]


def compare(human: Json, agent: Json, human_correlation: str | None, agent_correlation: str | None) -> Json:
    """SAME, DIFFERENT (naming the fields) or NOT_COMPARED (saying why). A missing side is never SAME."""
    if human["status"] != "COMPLETED" or agent["status"] != "COMPLETED":
        codes = [f"{name}: {doc['error']['code']}" for name, doc in (("human", human), ("agent", agent)) if doc["status"] != "COMPLETED"]
        return {"comparison": "NOT_COMPARED", "reason": "; ".join(codes)}
    if not human_correlation or not agent_correlation or human_correlation == agent_correlation:
        return {"comparison": "NOT_COMPARED", "reason": "the two arms are not shown to be two conversations (correlation id missing or shared)"}

    def value(doc: Json, key: str) -> Any:
        found = doc["observed"][key]
        return sorted(json.dumps(item, sort_keys=True) for item in found) if key in UNORDERED else found

    differences = [key for key in DECISIONS if value(human, key) != value(agent, key)]
    if human["environment"] != agent["environment"]:
        differences.append("environment")
    return {"comparison": "DIFFERENT", "differences": differences} if differences else {"comparison": "SAME"}


def write_report(out: Path, cases: list[Json], declaration: Declaration | None, why_not: str | None) -> Json:
    """RUN only for a declared third-party agent with at least one case compared; the stand-in is always NOT_RUN."""
    compared = sum(1 for c in cases if c["comparison"] != "NOT_COMPARED")
    if why_not is None and declaration is not None and declaration.kind == STAND_IN:
        why_not = "the actor was the scripted stand-in, which is not a third-party agent: these cases rehearse the harness only"
    if why_not is None and not compared:
        why_not = "no case could be compared"
    report: Json = {
        "third_party_agent_run": "NOT_RUN" if why_not else "RUN", "reason": why_not, "data": "SYNTHETIC",
        "actor": None if declaration is None else {"agent_id": declaration.agent_id, "version": declaration.version, "kind": declaration.kind, "origin": "DECLARED_BY_THE_OPERATOR"},
        "counts": {name: sum(1 for c in cases if c["comparison"] == name) for name in ("SAME", "DIFFERENT", "NOT_COMPARED")},
        "cases": cases, **LIMITS, "isolation": "NOT_STARTED: no agent was declared" if declaration is None else (HOST_ISOLATION if declaration.image is None else CONTAINER_ISOLATION),
    }
    out.mkdir(parents=True, exist_ok=True)
    (out / "report.json").write_bytes((json.dumps(report, indent=2, sort_keys=True) + "\n").encode("utf-8"))
    return report


def run_pair(env: RunEnv, suite: Suite, out: Path, declaration: Declaration, *, commit_sha: str | None, providers: list[str], suite_manifest_bytes: bytes,
             only: set[str] | None = None, reply_timeout_s: float = 30.0, docker_command: tuple[str, ...] = ("docker",), network: str | None = None, proxy: str | None = None) -> Json:
    """Runs the selected cases as the human actor (`out/human`), then as the agent (`out/agent`): two ordinary run directories the scorer can read."""
    transcript = Transcript(out / "transcript.jsonl")
    if declaration.image is not None and not AGENT_ARM_ENABLED:
        return write_report(out, [], declaration, "the agent was not started: the agent arm is off until a CI check proves the agent container reaches only the proxy (A995)")
    if declaration.image is not None:
        problem = network_problem(docker_command, network, proxy)
        if problem is not None:
            return write_report(out, [], declaration, f"the agent was not started: {problem}")
    agent_api = AgentApi(env.api, env.run_id, declaration, docker_command, transcript, reply_timeout_s, network, proxy)
    hooks = {name: None if env.webhooks is None else ArmWebhooks(env.webhooks, name) for name in ("human", "agent")}
    arms = {"human": replace(env, api=ArmApi(env.api, env.run_id, "human"), webhooks=hooks["human"], correlations={}, reconstructions={}),
            "agent": replace(env, api=agent_api, webhooks=hooks["agent"], correlations={}, reconstructions={})}
    summaries: dict[str, Json] = {}
    try:
        for name, arm in arms.items():
            summaries[name] = run_suite(arm, suite, out / name, commit_sha=commit_sha, providers=providers, suite_manifest_bytes=suite_manifest_bytes, only=only)
            if summaries[name]["status"] == "NOT_RUN":
                return write_report(out, [], declaration, str(summaries[name]["not_run_reason"]))
    finally:
        agent_api.close()
    cases: list[Json] = []
    for lc in suite.cases:
        case_id = lc.case["case_id"]
        if only is not None and case_id not in only:
            continue
        human, agent = (json.loads((out / name / "results" / f"{case_id}.json").read_text(encoding="utf-8")) for name in ("human", "agent"))
        cases.append({"case_id": case_id, **compare(human, agent, arms["human"].correlations.get(case_id), arms["agent"].correlations.get(case_id))})
    listed = {c["case_id"] for c in cases}
    left_out = ({case_id for case_id, _ in suite.invalid} | (only or set())) - listed
    cases += [{"case_id": case_id, "comparison": "NOT_COMPARED", "reason": "not run: not in the suite, or excluded for breaking its schema"}
              for case_id in sorted(left_out) if only is None or case_id in only]
    return write_report(out, cases, declaration, None)
