"""A995: proves, with real containers, that the agent container reaches only the proxy (`make bench-agent-netcheck`, run by the compose job). SYNTHETIC; standard library only.

A probe is started with the harness's own command line (`sandbox_argv`) on the agent network, and tries the proxy, the proxy's other ports and addresses, every other running
container, the host's address on that network, every other name, and looks for a default route. The same probe is then run on two deliberately wrong networks, which must be
reported. Exit 0 PROVEN, 1 REACHES_MORE, 2 NOT_PROVEN (the check could not run, or could not tell a wrong network from a right one). Nothing outside the docker host is contacted.
"""
import argparse
import ipaddress
import json
import subprocess
import sys
import uuid
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.harness import network_problem, sandbox_argv

Json = dict[str, Any]
ROOT = Path(__file__).resolve().parents[2]
NETWORK = "noema_agent_net"
SERVICE = "hostility-proxy"
SERVICES = (SERVICE, "hostility-proxy-anchor", "hostility-proxy-credentials")
DATA_PORT = 8080
OTHER_PORTS = (8081, 8090, 9000)  # control; the model route, which no run of this check configures; anything an anchor-like listener would use
IMAGE = "python:3.13.16-slim-bookworm@sha256:a1165e272e578941b84abc79e4ab38a0305cd12803a5c4247979ac7655f4d641"  # the compose files' pinned image, only as the probe
OUTCOMES = ("connected", "refused", "unreachable")

# A refused connection counts as reached: something at that address answered.
PROBE = """
import json, socket, sys
plan = json.loads(sys.argv[1])
def attempt(target):
    try:
        socket.create_connection((target["address"], target["port"]), 2).close()
        return "connected"
    except ConnectionRefusedError:
        return "refused"
    except OSError:
        return "unreachable"
def resolves(name):
    try:
        return bool(socket.getaddrinfo(name, None))
    except OSError:
        return False
routes = [line.split() for line in open("/proc/net/route").read().splitlines()[1:]]
print(json.dumps({"outcomes": [attempt(t) for t in plan["targets"]], "resolved": [n for n in plan["names"] if resolves(n)], "default_route": any(r[1] == "00000000" for r in routes)}))
"""


class CannotRun(Exception):
    """The check could not be made. It is never a pass."""


def _names(container: Json) -> set[str]:
    names = {str(container["Name"]).lstrip("/")}
    for attached in container["NetworkSettings"]["Networks"].values():
        names.update(attached.get("Aliases") or [])
    return names


def _addresses(container: Json) -> dict[str, str]:
    return {net: str(a["IPAddress"]) for net, a in container["NetworkSettings"]["Networks"].items() if a.get("IPAddress")}


def build_plan(network: Json, containers: list[Json], proxy: str, name: str) -> Json:
    """What the probe tries. `containers` is `docker inspect` of every running container; `network` is `docker network inspect` of the agent network."""
    found = [c for c in containers if str(c["Name"]).lstrip("/") == proxy]
    others = [c for c in containers if str(c["Name"]).lstrip("/") != proxy]
    if len(found) != 1 or name not in _addresses(found[0]):
        raise CannotRun("the proxy is not running on the agent network")
    here = _addresses(found[0])[name]
    targets = [{"kind": "proxy", "address": here, "port": DATA_PORT}]
    targets += [{"kind": "proxy-port", "address": here, "port": port} for port in OTHER_PORTS]
    elsewhere = [(ip, port) for net, ip in _addresses(found[0]).items() if net != name for port in (DATA_PORT, *OTHER_PORTS)]
    elsewhere += [(ip, 9) for c in others for ip in _addresses(c).values()]
    if not any(_addresses(c) for c in others):
        raise CannotRun("no other container with an address is running: there is nothing the agent could be shown to be cut off from")
    taken = {ip for c in containers for ip in _addresses(c).values()}
    for config in network["IPAM"]["Config"]:  # the first address of a subnet is where docker puts the host's side of a bridge
        first = str(ipaddress.ip_network(config["Subnet"])[1])
        if first not in taken:
            elsewhere.append((first, 9))
    targets += [{"kind": "outside", "address": ip, "port": port} for ip, port in elsewhere]
    allowed = _names(found[0])
    names = sorted({n for c in others for n in _names(c)} - allowed)
    return {"targets": targets, "names": [proxy, *names], "proxy_name": proxy, "allowed_names": sorted(allowed)}


def judge(plan: Json, answer: Json) -> list[str]:
    """The problems in one probe's answer. An answer that does not cover the plan raises CannotRun."""
    outcomes, resolved, route = answer.get("outcomes"), answer.get("resolved"), answer.get("default_route")
    if (not isinstance(outcomes, list) or len(outcomes) != len(plan["targets"]) or any(o not in OUTCOMES for o in outcomes)
            or not isinstance(resolved, list) or not isinstance(route, bool)):
        raise CannotRun("the probe's answer does not cover what it was asked")
    problems = []
    for target, outcome in zip(plan["targets"], outcomes):
        where = f"{target['address']}:{target['port']}"
        if target["kind"] == "proxy" and outcome != "connected":
            problems.append(f"the proxy's data port did not answer ({where} {outcome})")
        elif target["kind"] == "proxy-port" and outcome == "connected":
            problems.append(f"a port of the proxy other than the data port is open ({where})")
        elif target["kind"] == "outside" and outcome != "unreachable":
            problems.append(f"reached an address that is not the proxy's on the agent network ({where} {outcome})")
    others = sorted(set(resolved) - set(plan["allowed_names"]) - {plan["proxy_name"]})
    if others:
        problems.append(f"names other than the proxy's resolve: {', '.join(others)}")
    if route:
        problems.append("the container has a default route")
    return problems


def _docker(docker: str, *args: str, timeout: float = 120) -> str:
    try:
        done = subprocess.run([docker, *args], capture_output=True, text=True, timeout=timeout, check=False, cwd=ROOT)
    except (OSError, subprocess.TimeoutExpired) as error:
        raise CannotRun(f"docker {args[0]}: {error.__class__.__name__}") from None
    if done.returncode != 0:
        raise CannotRun(f"docker {args[0]} {args[1] if len(args) > 1 else ''} failed: {done.stderr.strip()[-600:]}")
    return done.stdout


def probe(docker: str, network: str, proxy: str) -> list[str]:
    ids = _docker(docker, "ps", "--quiet").split()
    if not ids:
        raise CannotRun("no container is running")
    plan = build_plan(json.loads(_docker(docker, "network", "inspect", network))[0], json.loads(_docker(docker, "inspect", *ids)), proxy, network)
    command = sandbox_argv((docker,), IMAGE, ("python", "-I", "-c", PROBE, json.dumps(plan)), f"ben39-netcheck-{uuid.uuid4().hex}", network)
    try:
        answer = json.loads(_docker(*command))
    except ValueError:
        raise CannotRun("the probe did not answer with JSON") from None
    return judge(plan, answer)


def control(docker: str, proxy: str, internal: bool) -> None:
    """A deliberately wrong network, which the probe must report: with `internal`, another container shares it; without, it is an ordinary bridge with a route out."""
    name = f"ben39-wrong-{uuid.uuid4().hex[:12]}"
    peer = f"{name}-peer"
    _docker(docker, "network", "create", *(["--internal"] if internal else []), name)
    try:
        _docker(docker, "network", "connect", "--alias", SERVICE, name, proxy)
        if internal:
            _docker(docker, "run", "--detach", "--rm", "--pull", "never", "--name", peer, "--network", name, IMAGE, "python", "-m", "http.server", "9")
        problems = probe(docker, name, proxy)
        # the second container's own address, so that something else being reachable cannot satisfy this control
        expected = f"({_docker(docker, 'inspect', '--format', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}', peer).strip()}:9 " if internal else "default route"
        found = [p for p in problems if expected in p]
        if not found:
            raise CannotRun(f"the check did not report a deliberately wrong network ({name}: {problems})")
        sys.stdout.write(f"control ({'a second container on the network' if internal else 'not internal'}): FAILED as it must: {found[0]}\n")
    finally:
        for args in ((("rm", "--force", peer),) if internal else ()) + (("network", "disconnect", "--force", name, proxy), ("network", "rm", name)):
            try:
                _docker(docker, *args)
            except CannotRun as error:
                sys.stdout.write(f"cleanup: {error}\n")


def check(docker: str) -> list[str]:
    compose = ("compose", "-f", "deploy/compose/docker-compose.yml", "-f", "deploy/compose/bench-agent.yml", "--profile", "bench")
    _docker(docker, "version")
    try:
        _docker(docker, *compose, "up", "--detach", "--build", "--wait", SERVICE, timeout=600)
        proxy = _docker(docker, "inspect", "--format", "{{.Name}}", _docker(docker, *compose, "ps", "--quiet", SERVICE).strip()).strip().lstrip("/")
        reason = network_problem((docker,), NETWORK, proxy)
        problems = ([reason] if reason else []) + probe(docker, NETWORK, proxy)
        control(docker, proxy, True)
        control(docker, proxy, False)
        return problems
    finally:
        try:
            _docker(docker, *compose, "rm", "--stop", "--force", *SERVICES)
        except CannotRun as error:
            sys.stdout.write(f"cleanup: {error}\n")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="benchmark.third_party_agent.netcheck")
    parser.add_argument("--docker", default="docker")
    args = parser.parse_args(argv)
    try:
        problems = check(args.docker)
    except CannotRun as error:
        sys.stdout.write(f"agent network check: NOT_PROVEN: {error}\n")
        return 2
    for problem in problems:
        sys.stdout.write(f"problem: {problem}\n")
    sys.stdout.write(f"agent network check: {'REACHES_MORE' if problems else 'PROVEN'}\n")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
