"""Run the scripted provider: `python -m scripted_provider` in its container. NOEMA_PROFILE must be `bench`; SCRIPTED_PROVIDER_ADDR is host:port, default 0.0.0.0:8090. SYNTHETIC."""
import os
import sys
from collections.abc import Mapping

from .server import make_server


def main(env: Mapping[str, str]) -> int:
    if env.get("NOEMA_PROFILE") != "bench":
        sys.stdout.write("refused: the scripted provider runs only under NOEMA_PROFILE=bench\n")
        return 2
    host, _, port = env.get("SCRIPTED_PROVIDER_ADDR", "0.0.0.0:8090").rpartition(":")
    make_server(host or "0.0.0.0", int(port)).serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main(os.environ))
