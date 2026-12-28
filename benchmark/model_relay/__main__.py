"""`python -m model_relay`: refuses to start outside the bench profile."""
import os
import sys

from .relay import Relay, control_server


def _address(name: str) -> tuple[str, int]:
    host, _, port = os.environ[name].rpartition(":")
    return host, int(port)


def main() -> int:
    if os.environ.get("NOEMA_PROFILE") != "bench":
        sys.stderr.write("refused: the model relay runs in the bench profile only\n")
        return 2
    relay = Relay(_address("MODEL_RELAY_LISTEN_ADDR"), _address("MODEL_RELAY_UPSTREAM_ADDR"))
    relay.start()
    control_server(_address("MODEL_RELAY_CONTROL_ADDR"), relay).serve_forever()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
