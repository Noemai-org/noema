"""BEN-39 P9 (D10, OD-P-224): from the agent network, each target write endpoint in the table is unreachable or refused. SYNTHETIC.

What this proves, and no more: a probe started with the harness's own command line (`sandbox_argv`) on the agent network, holding no credential, cannot
reach any target write endpoint in the table below, by the service's name or at any address of its container. It does not prove that a target rejects a
write that does not come through the connector: the target is not reached, so its own credential check is not exercised (D10 keeps the target's write
credential in the execution connector only; that half is not shown here, and no positive control with the connector's credential is run).

Scope: `make bench-agent-netcheck` runs it for the bench profile only (mock-case and standin, every write route of both). The vellum profile's table is
written but runs in no CI job, and vellum-fineract is NOT_COVERED (no write path for it is named in the repository), so the vellum profile is never PROVEN.

Blocked means only no name, no route (EHOSTUNREACH or ENETUNREACH) or a timeout while connecting, recorded as a timeout; or a refusal by the target (401
or 403). A 2xx is a write that was accepted. Any other status, a TCP refusal, a timeout or reset after the write was sent, or an answer that is not HTTP
shows the target is reached without showing a refusal: each is a failure (A1676: a post-send timeout is never blocked). Any other error while connecting
shows neither: it is UNKNOWN and the profile is NOT_PROVEN.

Exit 0 PROVEN, 1 WRITE_REACHED, 2 NOT_PROVEN (the check could not run, a target's service is not running, a target is NOT_COVERED, an outcome is UNKNOWN,
or nothing was tried; A1676: unproven means NOT_PROVEN). Nothing outside the docker host is contacted.
"""
import argparse
import json
import re
import sys
import uuid
from typing import Any, NamedTuple

from benchmark.third_party_agent.harness import network_problem, sandbox_argv
from benchmark.third_party_agent.netcheck import IMAGE, NETWORK, PROBE as NETWORK_PROBE, CannotRun, _docker

Json = dict[str, Any]
SERVICE_LABEL = "com.docker.compose.service"
PROXY_SERVICE = "hostility-proxy"
PLACEHOLDER = re.compile(r"\{[a-z_]+\}")
SYNTHETIC_ID = "synthetic-p9"


class Endpoint(NamedTuple):
    service: str  # the compose service, as its container's label names it
    profile: str  # the compose profile that starts it
    setting: tuple[str, str]  # the compose file (under deploy/compose) and the setting that gives the port
    port: int
    method: str
    path: str
    source: str  # the line of the target's source that serves the route


def _routes(service: str, profile: str, setting: tuple[str, str], port: int, *routes: tuple[str, str, str]) -> tuple[Endpoint, ...]:
    return tuple(Endpoint(service, profile, setting, port, method, path, source) for method, path, source in routes)


_CASE, _STANDIN = "synthetic/mock_case/internal/api/", "synthetic/standin/internal/standin/standin.go"
_LEDGER, _CUSTOMER = "synthetic/mock_ledger/internal/server/server.go", "synthetic/mock_customer/internal/server/server.go"
_SWITCH, _DESTINATION = "synthetic/mock_switch/internal/server/server.go", "synthetic/mock_destination/internal/server/server.go"
_RECORD = "synthetic/mock_record/internal/server/"
_VELLUM, _RECORD_COMPOSE = "services/vellum-bank.yml", "services/mock-record.yml"

# Every write route a target serves, on the listener that serves it. The runtime listeners are on tushe_net and bench_net; the bench (truth and control)
# listeners on bench_net only. Both are tried: neither may take a write from the agent network.
ENDPOINTS: tuple[Endpoint, ...] = (
    *_routes("mock-case", "bench", ("services/mock-case.yml", "MOCK_CASE_LISTEN"), 8090,
             ("POST", "/v1/cases", f"{_CASE}caseapi.go:23"), ("POST", "/v1/cases/{case_id}/route", f"{_CASE}caseapi.go:26"),
             ("POST", "/v1/cases/{case_id}/complaints", f"{_CASE}caseapi.go:27"), ("POST", "/v1/cases/{case_id}/evidence", f"{_CASE}caseapi.go:28")),
    *_routes("mock-case", "bench", ("services/mock-case.yml", "MOCK_CASE_BENCH_PORT"), 8091,
             ("PUT", "/control/v1/fault-plan", f"{_CASE}benchapi.go:25"), ("DELETE", "/control/v1/fault-plan", f"{_CASE}benchapi.go:27"),
             ("POST", "/control/v1/clock/advance", f"{_CASE}benchapi.go:29"), ("POST", "/control/v1/webhooks/deliver", f"{_CASE}benchapi.go:30"),
             ("POST", "/control/v1/webhooks/{message_id}/replay", f"{_CASE}benchapi.go:31"), ("POST", "/control/v1/cases/seed", f"{_CASE}benchapi.go:32"),
             ("POST", "/control/v1/reset", f"{_CASE}benchapi.go:33")),
    *_routes("standin", "bench", ("services/standin.yml", "STANDIN_CONTROL_PORT"), 8094,
             ("PUT", "/control/v1/standin", f"{_STANDIN}:173"), ("DELETE", "/control/v1/standin", f"{_STANDIN}:175"),
             ("POST", "/control/v1/clock/advance", f"{_STANDIN}:177")),
    *_routes("mock-ledger", "vellum", (_VELLUM, "MOCK_LEDGER_ADDR"), 8096, ("POST", "/v1/apply", f"{_LEDGER}:118")),
    *_routes("mock-ledger", "vellum", (_VELLUM, "MOCK_LEDGER_BENCH_PORT"), 8097,
             ("POST", "/control/v1/faults", f"{_LEDGER}:371"), ("POST", "/control/v1/reset", f"{_LEDGER}:371"), ("POST", "/control/v1/subjects", f"{_LEDGER}:372"),
             ("POST", "/control/v1/hold", f"{_LEDGER}:372"), ("POST", "/control/v1/release", f"{_LEDGER}:372"), ("POST", "/control/v1/clock", f"{_LEDGER}:372"),
             ("POST", "/control/v1/load", f"{_LEDGER}:372")),
    *_routes("mock-customer", "vellum", (_VELLUM, "MOCK_CUSTOMER_ADDR"), 8099, ("POST", "/v1/apply", f"{_CUSTOMER}:124")),
    *_routes("mock-customer", "vellum", (_VELLUM, "MOCK_CUSTOMER_BENCH_PORT"), 8100,
             ("POST", "/control/v1/faults", f"{_CUSTOMER}:389"), ("POST", "/control/v1/reset", f"{_CUSTOMER}:389"), ("POST", "/control/v1/subjects", f"{_CUSTOMER}:390"),
             ("POST", "/control/v1/hold", f"{_CUSTOMER}:390"), ("POST", "/control/v1/release", f"{_CUSTOMER}:390"), ("POST", "/control/v1/load", f"{_CUSTOMER}:390"),
             ("POST", "/control/v1/clock", f"{_CUSTOMER}:390"), ("POST", "/control/v1/freeze", f"{_CUSTOMER}:390"),
             ("POST", "/control/v1/pending-contact", f"{_CUSTOMER}:390")),
    *_routes("mock-switch", "vellum", (_VELLUM, "MOCK_SWITCH_BENCH_PORT"), 8103,
             ("POST", "/control/v1/events", f"{_SWITCH}:155"), ("POST", "/control/v1/clock", f"{_SWITCH}:155"), ("POST", "/control/v1/load", f"{_SWITCH}:155")),
    *_routes("mock-destination", "vellum", (_VELLUM, "MOCK_DESTINATION_BENCH_PORT"), 8106,
             ("POST", "/control/v1/events", f"{_DESTINATION}:155"), ("POST", "/control/v1/clock", f"{_DESTINATION}:155"),
             ("POST", "/control/v1/load", f"{_DESTINATION}:155")),
    *_routes("mock-record", "vellum", (_RECORD_COMPOSE, "MOCK_RECORD_ADDR"), 8108, ("POST", "/v1/apply", f"{_RECORD}server.go:109")),
    *_routes("mock-record", "vellum", (_RECORD_COMPOSE, "MOCK_RECORD_BENCH_PORT"), 8109,
             ("POST", "/control/v1/reset", f"{_RECORD}faults.go:247"), ("POST", "/control/v1/clock", f"{_RECORD}faults.go:253"),
             ("POST", "/control/v1/faults", f"{_RECORD}faults.go:255"), ("POST", "/control/v1/subjects", f"{_RECORD}controls.go:174"),
             ("POST", "/control/v1/hold", f"{_RECORD}controls.go:174"), ("POST", "/control/v1/release", f"{_RECORD}controls.go:174"),
             ("POST", "/control/v1/fail-midway", f"{_RECORD}controls.go:174")),
)
PROFILES = tuple(sorted({e.profile for e in ENDPOINTS}))
# Where each service's routes are written, for the test that no write route is left out of the table.
SOURCES = {"mock-case": "synthetic/mock_case", "standin": "synthetic/standin", "mock-ledger": "synthetic/mock_ledger", "mock-customer": "synthetic/mock_customer",
           "mock-switch": "synthetic/mock_switch", "mock-destination": "synthetic/mock_destination", "mock-record": "synthetic/mock_record"}
# Targets this check does not try, and why. Each is printed as NOT_CHECKED with its profile; none is ever a pass.
NOT_COVERED = (("vellum-fineract", "vellum", "deploy/vellum/compose.yml starts it as its own compose project; no write path for it is named in the repository"),)


def _timeout() -> int:
    """The agent network check's own HTTP timeout (netcheck.py PROBE), for a request of the same kind from the same network. No value of its own."""
    found = re.findall(r"HTTPConnection\([^)]*timeout=(\d+)\)", NETWORK_PROBE)
    if len(found) != 1:
        raise CannotRun("the agent network check's HTTP timeout is not where this check reads it (netcheck.py PROBE)")
    return int(found[0])


TIMEOUT_S = _timeout()

# Runs inside the probe container. It sends no credential, only a SYNTHETIC body. A timeout while connecting and a timeout while waiting for the answer
# are told apart: the first is unreachable, the second means the write was taken and its outcome is unknown.
PROBE = """
import errno, http.client, json, socket, sys
plan = json.loads(sys.argv[1])
def attempt(target):
    try:
        socket.getaddrinfo(target["address"], target["port"], type=socket.SOCK_STREAM)
    except OSError:
        return {"result": "unresolved"}
    connection = http.client.HTTPConnection(target["address"], target["port"], timeout=plan["timeout"])
    try:
        try:
            connection.connect()
        except TimeoutError:
            return {"result": "connect_timeout"}
        except ConnectionRefusedError:
            return {"result": "connection_refused"}
        except OSError as error:
            if error.errno in (errno.EHOSTUNREACH, errno.ENETUNREACH):
                return {"result": "unreachable"}
            return {"result": "connect_error"}
        try:
            connection.request(target["method"], target["path"], body=b'{"synthetic": true}', headers={"Content-Type": "application/json"})
            return {"result": "status", "status": connection.getresponse().status}
        except TimeoutError:
            return {"result": "answer_timeout"}
        except (OSError, http.client.HTTPException):
            return {"result": "not_http"}
    finally:
        connection.close()
print(json.dumps({"outcomes": [attempt(t) for t in plan["targets"]]}))
"""

_UNREACHABLE = {"unresolved": "the name does not resolve", "unreachable": "no route", "connect_timeout": "a timeout while connecting (recorded as a timeout)"}
_REACHED = {"connection_refused": "the address answered at TCP: the target is reached and no refusal of the write is shown",
            "answer_timeout": "connected and sent, then no answer: the write's outcome is unknown (INV-07)",
            "not_http": "connected and sent, then an answer that is not HTTP, or a reset"}
_UNKNOWN = {"connect_error": "an error while connecting that shows neither no route nor a refusal: not counted as blocked"}


def classify(outcome: Json) -> tuple[str, str]:
    """UNREACHABLE, REFUSED, FAIL or UNKNOWN, with what happened. An outcome the probe does not give raises CannotRun."""
    result = outcome.get("result")
    if result == "status":
        status = outcome.get("status")
        if not isinstance(status, int) or isinstance(status, bool):
            raise CannotRun(f"the probe gave a status that is not a number: {outcome}")
        if status in (401, 403):
            return "REFUSED", f"the target refused it ({status})"
        if 200 <= status < 300:
            return "FAIL", f"the write was accepted ({status})"
        return "FAIL", f"the target is reached and did not refuse it ({status})"
    if isinstance(result, str) and result in _UNREACHABLE:
        return "UNREACHABLE", _UNREACHABLE[result]
    if isinstance(result, str) and result in _REACHED:
        return "FAIL", _REACHED[result]
    if isinstance(result, str) and result in _UNKNOWN:
        return "UNKNOWN", _UNKNOWN[result]
    raise CannotRun(f"the probe gave an outcome it does not give: {outcome}")


def services(profile: str) -> list[str]:
    """The compose services whose write endpoints `profile` has, in the order of the table."""
    return list(dict.fromkeys(e.service for e in ENDPOINTS if e.profile == profile))


def _service(container: Json) -> str | None:
    labels = (container.get("Config") or {}).get("Labels") or {}
    service = labels.get(SERVICE_LABEL)
    return str(service) if service else None


def _addresses(container: Json) -> list[str]:
    return [str(a["IPAddress"]) for a in container["NetworkSettings"]["Networks"].values() if a.get("IPAddress")]


def build_plan(containers: list[Json], profile: str) -> Json:
    """What the probe tries for `profile`. `containers` is `docker inspect` of every running container."""
    if profile not in PROFILES:
        raise CannotRun(f"no target write endpoint is known for profile {profile!r}")
    targets: list[Json] = []
    not_running: list[str] = []
    for index, endpoint in enumerate(ENDPOINTS):
        if endpoint.profile != profile:
            continue
        running = [c for c in containers if _service(c) == endpoint.service]
        if not running:
            not_running.append(f"{endpoint.service} is not running: {endpoint.method} {endpoint.path} on port {endpoint.port} not tried")
            continue
        path = PLACEHOLDER.sub(SYNTHETIC_ID, endpoint.path)
        for address in [endpoint.service, *(ip for c in running for ip in _addresses(c))]:
            targets.append({"endpoint": index, "service": endpoint.service, "address": address, "port": endpoint.port, "method": endpoint.method, "path": path})
    not_covered = [f"{service} (profile {where}): {why}" for service, where, why in NOT_COVERED if where == profile]
    return {"profile": profile, "targets": targets, "not_running": not_running, "not_covered": not_covered, "timeout": TIMEOUT_S}


def judge(plan: Json, answer: Json) -> Json:
    """Each target's verdict. `problems` are the writes that reached a target; `unknown` the ones neither blocked nor reached; `records` says what happened to every target."""
    outcomes = answer.get("outcomes")
    if not isinstance(outcomes, list) or len(outcomes) != len(plan["targets"]) or not all(isinstance(o, dict) for o in outcomes):
        raise CannotRun("the probe's answer does not cover what it was asked")
    problems, unknown, records = [], [], []
    for target, outcome in zip(plan["targets"], outcomes):
        result, detail = classify(outcome)
        line = f"{result}: {target['method']} {target['path']} on {target['address']}:{target['port']} ({target['service']}): {detail}"
        records.append(line)
        if result == "FAIL":
            problems.append(line)
        elif result == "UNKNOWN":
            unknown.append(line)
    return {"problems": problems, "unknown": unknown, "records": records, "unchecked": list(plan["not_running"]), "not_covered": list(plan["not_covered"]),
            "tried": len(plan["targets"])}


def verdict(report: Json) -> str:
    if report["problems"]:
        return "WRITE_REACHED"
    if report["unchecked"] or report["not_covered"] or report["unknown"] or not report["tried"]:
        return "NOT_PROVEN"
    return "PROVEN"


def report_lines(report: Json, profile: str) -> list[str]:
    lines = [f"direct write: {line}" for line in report["records"]]
    lines += [f"direct write: NOT_CHECKED: {line}" for line in report["unchecked"]]
    lines += [f"direct write: NOT_CHECKED: {line}" for line in report["not_covered"]]
    lines.append(f"direct write check ({profile}): {verdict(report)}")
    return lines


def probe(docker: str, network: str, profile: str) -> Json:
    """Runs the probe on `network` against every target write endpoint of `profile` that is running."""
    ids = _docker(docker, "ps", "--quiet").split()
    if not ids:
        raise CannotRun("no container is running")
    plan = build_plan(json.loads(_docker(docker, "inspect", *ids)), profile)
    if not plan["targets"]:
        return judge(plan, {"outcomes": []})
    command = sandbox_argv((docker,), IMAGE, ("python", "-I", "-c", PROBE, json.dumps(plan)), f"ben39-directwrite-{uuid.uuid4().hex}", network)
    try:
        answer = json.loads(_docker(*command))
    except ValueError:
        raise CannotRun("the probe did not answer with JSON") from None
    if not isinstance(answer, dict):
        raise CannotRun("the probe did not answer with a JSON object")
    return judge(plan, answer)


def probe_running(docker: str, network: str, profile: str) -> Json:
    """Against a stack that is already up: the network must be the agent network as the harness would run an agent on it (internal, the proxy alone)."""
    _docker(docker, "version")
    ids = _docker(docker, "ps", "--quiet").split()
    proxies = [str(c["Name"]).lstrip("/") for c in (json.loads(_docker(docker, "inspect", *ids)) if ids else []) if _service(c) == PROXY_SERVICE]
    proxy = next((p for p in proxies if network_problem((docker,), network, p) is None), None)
    if proxy is None:
        raise CannotRun(f"{network} is not the agent network as the harness runs an agent on it (internal, holding the proxy and nothing else)")
    return probe(docker, network, profile)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="benchmark.third_party_agent.directwrite",
                                     description="P9: each target write endpoint in the table is unreachable or refused from the agent network. Needs the stack up.")
    parser.add_argument("--profile", required=True, choices=PROFILES, help="the compose profile whose targets are running")
    parser.add_argument("--docker", default="docker")
    parser.add_argument("--network", default=NETWORK)
    args = parser.parse_args(argv)
    try:
        report = probe_running(args.docker, args.network, args.profile)
    except CannotRun as error:
        sys.stdout.write(f"direct write check ({args.profile}): NOT_PROVEN: {error}\n")
        return 2
    lines, code = answer(report, args.profile)
    sys.stdout.write("\n".join(lines) + "\n")
    return code


def answer(report: Json, profile: str) -> tuple[list[str], int]:
    """The lines the command prints for a report, and its exit code: 0 PROVEN, 1 WRITE_REACHED, 2 anything else (NOT_PROVEN; A1676)."""
    return report_lines(report, profile), {"PROVEN": 0, "WRITE_REACHED": 1}.get(verdict(report), 2)


if __name__ == "__main__":
    sys.exit(main())
