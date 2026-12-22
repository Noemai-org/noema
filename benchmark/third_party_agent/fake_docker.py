"""A TEST DOUBLE for the docker command line. It is not docker, it isolates nothing, and it is used only by the tests of this harness. SYNTHETIC.

Invoked as `fake_docker.py LOGFILE AGENT_SCRIPT <docker arguments>`. It appends the docker arguments to LOGFILE as one JSON line. For `run` it runs AGENT_SCRIPT
with the arguments that follow the image (the container's own command line) and the standard streams it was given; for anything else it only logs. Standard library only."""
import json
import os
import subprocess
import sys


def main(argv: list[str]) -> int:
    log, script, docker = argv[0], argv[1], argv[2:]
    with open(log, "a", encoding="utf-8") as out:
        out.write(json.dumps(docker) + "\n")
    if docker[:2] == ["network", "inspect"]:  # answers from LOGFILE.network; from the second time on, from LOGFILE.network.later if there is one
        with open(log, encoding="utf-8") as seen:
            asked = sum(1 for line in seen if json.loads(line)[:2] == ["network", "inspect"])
        state = f"{log}.network.later" if asked > 1 and os.path.exists(f"{log}.network.later") else f"{log}.network"
        if not os.path.exists(state):
            return 1
        with open(state, encoding="utf-8") as answer:
            sys.stdout.write(answer.read())
        return 0
    if not docker or docker[0] != "run":
        return 0
    image = next(i for i, part in enumerate(docker) if "@sha256:" in part)
    return subprocess.run([sys.executable, "-I", script, *docker[image + 1:]], check=False).returncode


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
