"""python -m benchmark.third_party_agent --out DIR [--agent DECLARATION.json -- RUNNER ARGUMENTS]

The runner arguments are those of `python -m benchmark.runner` (the suite, the environment), without --out. Exit 0: a third-party agent ran and every case
was the same. 1: it ran and some case differed or could not be compared. 2: an input is unusable. 3: not run (no agent, the stand-in, no access, or nothing
compared); report.json says which."""
import argparse
import sys
from pathlib import Path
from typing import Any

from benchmark.runner.__main__ import main as runner_main
from benchmark.runner.env import RunEnv
from benchmark.runner.suite import Suite

from .harness import DeclarationError, load_declaration, run_pair, write_report

Json = dict[str, Any]


def main(argv: list[str] | None = None) -> int:
    given = list(sys.argv[1:] if argv is None else argv)
    split = given.index("--") if "--" in given else len(given)
    own, runner_args = given[:split], given[split + 1:]
    p = argparse.ArgumentParser(prog="benchmark.third_party_agent", description=__doc__, allow_abbrev=False)
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--agent", type=Path, help="the operator's declaration of the agent (README.md); without it nothing is run")
    p.add_argument("--docker", default="docker", help="the docker client program that runs a declared image")
    p.add_argument("--agent-network", help="the internal docker network shared only with the hostility proxy (A965); needed to run an image")
    p.add_argument("--proxy-container", help="the name of the hostility proxy's container, the only other member of that network")
    p.add_argument("--reply-timeout-s", type=float, default=30.0, help="how long one reply of the agent may take")
    args = p.parse_args(own)
    if any(a == "--out" or a.startswith("--out=") for a in runner_args):
        print("refused: the runner arguments take no --out; the harness chooses the run directories")
        return 2
    if args.agent is None:
        write_report(args.out, [], None, "no agent was declared: no third-party agent has been chosen or run")
        print(f"not run: no agent was declared. The report is {args.out / 'report.json'}")
        return 3
    try:
        declaration = load_declaration(args.agent)
    except DeclarationError as error:
        print(f"refused: {error}")
        return 2
    reports: list[Json] = []

    def pair(env: RunEnv, suite: Suite, out: Path, *, commit_sha: str | None, providers: list[str], suite_manifest_bytes: bytes,
             only: set[str] | None = None) -> Json:
        reports.append(run_pair(env, suite, out, declaration, commit_sha=commit_sha, providers=providers, suite_manifest_bytes=suite_manifest_bytes,
                                only=only, reply_timeout_s=args.reply_timeout_s, docker_command=(args.docker,), network=args.agent_network, proxy=args.proxy_container))
        return {"status": reports[0]["third_party_agent_run"]}

    code = runner_main([*runner_args, "--out", str(args.out)], runner=pair)
    if not reports:
        return code or 2
    report = reports[0]
    print(f"{report['third_party_agent_run']}: {report['counts']}; {report['reason'] or ''}. The report is {args.out / 'report.json'}")
    if report["third_party_agent_run"] == "NOT_RUN":
        return 3
    return 0 if report["counts"]["DIFFERENT"] == 0 and report["counts"]["NOT_COMPARED"] == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
