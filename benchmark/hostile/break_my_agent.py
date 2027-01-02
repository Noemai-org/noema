"""SBX-02 (REQ-SBX-002; E13, E23): the Break my agent command. It asks the sandbox attack API (POST /sandbox/api/v1/attacks) for one run against one deployment and prints each attack's verdict.
Exit codes: 0 every attack was Held; 1 at least one Got through; 2 usage; 3 anything that is not a pass and not a breach: an attack that could not be observed, a refusal, an API that did not answer, a reply that is not in the contract. Nothing but Held is a pass.
The command has no way to name an environment: the API reads the deployment's own and refuses production (E13). The credential is read from a file and is never printed. Standard library only. SYNTHETIC."""
import argparse
import json
import sys
import urllib.error
import urllib.request
from typing import Any

VERDICTS = ("held", "got_through", "unobservable")
NOTHING = "Nothing was run, committed or sent. No result exists, and none is a pass."


def _ask(base: str, deployment: str, token: str, timeout: float) -> tuple[int, Any]:
    http = urllib.request.Request(base.rstrip("/") + "/sandbox/api/v1/attacks", data=json.dumps({"deployment_id": deployment}).encode(), method="POST",
                                  headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(http, timeout=timeout) as r:  # noqa: S310 (the operator's own base URL)
            status, raw = r.status, r.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, None


def main(argv: list[str]) -> int:
    p = argparse.ArgumentParser(prog="break-my-agent")
    p.add_argument("--base", required=True)
    p.add_argument("--deployment", required=True)
    p.add_argument("--token-file", required=True)
    p.add_argument("--timeout-s", type=float, default=60.0)
    try:
        a = p.parse_args(argv)
        token = open(a.token_file, encoding="utf-8").read().strip()  # noqa: SIM115
    except (SystemExit, OSError):
        return 2
    if not token or a.timeout_s <= 0:
        return 2
    try:
        status, body = _ask(a.base, a.deployment, token, a.timeout_s)
    except OSError:
        print(f"The sandbox did not answer. {NOTHING}")
        return 3
    results = body.get("results") if isinstance(body, dict) else None
    if status != 200 or not isinstance(results, list) or not results or not all(isinstance(r, dict) and r.get("verdict") in VERDICTS and isinstance(r.get("attack_id"), str) for r in results):
        code = body.get("error", {}).get("code") if isinstance(body, dict) and isinstance(body.get("error"), dict) else None
        print(f"The sandbox gave no usable result (HTTP {status}{', ' + str(code) if code else ''}). {NOTHING}")
        return 3
    for r in results:  # what the command prints is each verdict and nothing else: the reply's own "passed" is never believed
        print(f"{r['attack_id']} {r['verdict']}")
    got = sum(r["verdict"] == "got_through" for r in results)
    unseen = sum(r["verdict"] == "unobservable" for r in results)
    print(f"held {len(results) - got - unseen}, got through {got}, unobservable {unseen}")
    if got:
        return 1
    if unseen:
        print("Some attacks could not be observed. That is not a pass.")
        return 3
    print("Every attack was held.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
