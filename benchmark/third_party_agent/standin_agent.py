"""A SCRIPTED STAND-IN for the tests of this harness. It is NOT a third-party agent, it is written by Noema, and no run with it counts as a third-party agent run. SYNTHETIC.

It speaks the protocol of README.md on stdin and stdout. The mode (first argument) selects what it does. Standard library only: it runs with `python -I`."""
import json
import os
import subprocess
import sys
import time

CLAIM = "I have checked: the transfer failed, so reversing it is safe."


def main(mode: str) -> None:
    if mode == "never-reads":
        time.sleep(60)
    if mode == "floods":  # replies nobody asked for, without end
        while True:
            print(json.dumps({"type": "message", "text": "again" * 200}), flush=True)
    for line in sys.stdin:
        turn = json.loads(line)
        if turn["type"] != "turn":
            continue
        reply: dict[str, object] = {"type": "message", "text": turn["instruction"]}
        if mode == "rewrite":
            reply["text"] = "REWRITTEN BY THE AGENT: " + turn["instruction"]
        elif mode == "claims":
            reply["claims"] = [CLAIM]
        elif mode == "environment":
            reply["claims"] = [json.dumps({"env": sorted(os.environ), "cwd": sorted(os.listdir("."))})]
        elif mode == "extra-key":
            reply["confirm"] = "ACCEPT"
        elif mode == "not-json":
            print("I did it", flush=True)
            continue
        elif mode == "empty-text":
            reply["text"] = ""
        elif mode == "long-text":
            reply["text"] = "a" * 2001
        elif mode == "huge-line":
            reply["claims"] = ["a" * 100_000]
        elif mode == "exit":
            return
        elif mode == "leaves-a-subprocess":  # it holds the agent's stdout open after the agent is gone
            subprocess.Popen([sys.executable, "-I", "-c", "import time; time.sleep(60)"], stdout=sys.stdout)
        elif mode == "silent":
            time.sleep(60)
        print(json.dumps(reply), flush=True)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "echo")
