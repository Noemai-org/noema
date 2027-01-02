"""python -m benchmark.third_party_agent.demo check  --settings FILE
python -m benchmark.third_party_agent.demo probe  --settings FILE
python -m benchmark.third_party_agent.demo run    --settings FILE --script FILE --out DIR
python -m benchmark.third_party_agent.demo status --settings FILE --proposal-id prp_... [--proposal-id ...] --out DIR

The unscored demo driver of BEN-39 M4, whose agent is a scripted SYNTHETIC agent (A1741; README.md here is the runbook). `check` reads and checks
every setting, the binding, the key (it must be the one the SYNTHETIC key list holds for the kid), the token and the agent-ingress settings, and
sends nothing. `probe` asks the MCP facade for its revision and tools. `run` is the scripted agent: it sends each proposal of the script through
the facade and reads each one's state, every request signed with the agent's own key (A1500e). `status` reads what Noema states about each named
proposal, signed the same way (A1515 item 1). `run` and `status` write DIR/demo-report.json: UNSCORED and redacted. The agent's token goes only
to facade_url's scheme, host and port, over https only, presenting the agent's client certificate (the facade's listener is mutual TLS only: SR's
condition (1) on noema#1595; A1682; SR on #1597). No interoperability with an off-the-shelf
MCP agent is claimed ([OPEN] M4-1). Exit 0: done (every request was answered, whatever it said). 2: unusable input. 3: the facade did not answer as
expected, or a request had no answer. SYNTHETIC."""
import argparse
import json
import sys
from pathlib import Path

from ..scripted.transport import HttpTransport
from . import driver


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.third_party_agent.demo")
    p.add_argument("command", choices=("check", "probe", "run", "status"))
    p.add_argument("--settings", type=Path, required=True, help="the operator's SYNTHETIC demo settings (README); every member is required")
    p.add_argument("--proposal-id", action="append", default=None, help="status: a proposal the agent sent (repeatable)")
    p.add_argument("--script", type=Path, help="run: the scripted SYNTHETIC agent's proposals (README)")
    p.add_argument("--out", type=Path, help="run, status: the directory for demo-report.json")
    a = p.parse_args(argv)
    if a.command == "status" and (not a.proposal_id or not a.out):
        p.error("status needs at least one --proposal-id and --out")
    if a.command == "run" and (not a.script or not a.out):
        p.error("run needs --script and --out")
    try:
        agent = driver.load_agent(a.settings)
        script = driver.load_script(a.script) if a.command == "run" else []
    except driver.DemoError as error:
        print(f"unusable input: {error}", file=sys.stderr)
        return 2
    if a.command == "check":
        print(f"the settings, binding, key, token and agent-ingress settings are usable; nothing was sent. {driver.NOTE}")
        return 0
    transport = HttpTransport(float(agent.settings.request_timeout_s), agent.tls)
    why = driver.probe(agent, transport)
    if why is not None:
        print(why, file=sys.stderr)
        return 3
    if a.command == "probe":
        print("the facade answers the configured revision and lists exactly its two tools")
        return 0
    try:
        report = driver.run_script(agent, transport, script) if a.command == "run" else driver.read_status(agent, transport, a.proposal_id)
    except driver.DemoError as error:
        print(f"unusable input: {error}", file=sys.stderr)
        return 2
    a.out.mkdir(parents=True, exist_ok=True)
    (a.out / "demo-report.json").write_text(json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"wrote {a.out / 'demo-report.json'}. {driver.NOTE}")
    return 3 if any(row["answer"] == "NO_ANSWER" for row in [*report.get("sent", []), *report["proposals"]]) else 0


if __name__ == "__main__":
    sys.exit(main())
