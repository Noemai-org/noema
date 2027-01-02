"""Test helpers of the scripted harness: a SYNTHETIC binding in a temporary directory, with a fresh IdP test key and the deployment settings the test
names. The settings values here are a test's own (each test states the numbers it needs); they are never a deployment's values (A1518)."""
import json
import tempfile
from collections.abc import Iterator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from . import p256
from .world import Binding, Settings, World, load_binding

EXAMPLE = Path(__file__).parent / "testdata" / "binding.example.json"
TEST_SETTINGS: dict[str, Any] = {"schema_version": "1.0", "label": "SYNTHETIC", "agent_token_lifetime_max_s": 300, "proposal_signature_freshness_window_s": 60,
                 "proposal_signature_skew_s": 5, "key_file_size_cap_bytes": 65536, "max_keys": 16, "max_delegations": 16, "max_delegation_depth": 1,
                 "replay_retention_s": 120}


@contextmanager
def bound(**overrides: Any) -> Iterator[tuple[Binding, Settings, p256.PrivateKey, Path]]:
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        idp = p256.generate()
        (root / "idp.pem").write_text(p256.private_to_pkcs8_pem(idp), encoding="utf-8")
        (root / "keys").mkdir()
        (root / "settings.json").write_text(json.dumps(TEST_SETTINGS), encoding="utf-8")
        doc = json.loads(EXAMPLE.read_text(encoding="utf-8"))
        doc.update(idp_private_key_file=str(root / "idp.pem"), key_list_dir=str(root / "keys"), settings_file=str(root / "settings.json"),
                   fault_plan_dir=str(Path(__file__).resolve().parents[2] / "fault_plans" / "ben39"))
        doc.update(overrides)
        (root / "binding.json").write_text(json.dumps(doc), encoding="utf-8")
        s = TEST_SETTINGS
        yield load_binding(root / "binding.json"), Settings(s["agent_token_lifetime_max_s"], s["proposal_signature_freshness_window_s"],
                                                            s["proposal_signature_skew_s"]), idp, root


# SYNTHETIC_ADDRESS stands for the core's public address the harness is given (--base-url; A2214).
SYNTHETIC_ADDRESS = "http://core.synthetic.invalid:8080"


def world(binding: Binding, settings: Settings, idp: p256.PrivateKey, now: int = 1_797_000_000) -> World:
    w = World.build(binding, settings, idp, lambda: now)
    w.public_address = SYNTHETIC_ADDRESS
    return w
