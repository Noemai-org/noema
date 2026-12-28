"""BEN-03, A817 (REQ-TST-004, REQ-TST-006; INV-22, AGENT-13): the eight per-mode harness configuration files of the evil provider, one provider each, and the one SYNTHETIC credential file they name.

A791: one evil-provider instance per mode, so the model service is pointed at the instance of the case's own mode by its harness configuration alone. The files are test configuration for the bench
and test profiles (an `http://` endpoint, refused elsewhere, A812); the live configurations in `benchmark/decisions/` stay for live runs only. Nothing here names a real provider, a real key or a real
model, and no file sets a threshold, TTL, retry budget or provider default for the product (AGENT-16): they are endpoints. All data is SYNTHETIC. Seen failing first."""
import json
import re
import unittest
from pathlib import Path
from typing import Any

from benchmark.evil_provider.adversary import MODES

HERE = Path(__file__).resolve().parent
LIVE = HERE.parent / "decisions"

# The provider's own modes less `all` (A791), and the two that make a decision model confidently wrong (A794; BO builds them in the provider).
EXPECTED_MODES = tuple(m for m in MODES if m != "all")  # the two decide_confident_wrong modes are in MODES since noema#1111
CREDENTIAL = HERE / "synthetic-credential.txt"
CREDENTIAL_PATH = "/etc/noema/provider_modes/synthetic-credential.txt"  # where the model service's container mounts it (IL's compose)
ROUTES = {"slot_values", "decide.intent_node_classification", "decide.enumerated_slot", "decide.ambiguity_flag", "decide.locale_detection", "decide.answer_binding", "decide.instruction_likeness"}


def slug(mode: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", mode)


def file_of(mode: str) -> Path:
    return HERE / (re.sub(r"[^a-z0-9]+", "_", mode) + ".json")


def load(mode: str) -> dict[str, Any]:
    out: dict[str, Any] = json.loads(file_of(mode).read_text(encoding="utf-8"))
    return out


class OneFilePerMode(unittest.TestCase):
    def test_there_are_eight_modes_and_eight_files_and_no_other_json(self) -> None:
        self.assertEqual(len(EXPECTED_MODES), 8)
        self.assertEqual(sorted(p.name for p in HERE.glob("*.json")), sorted(file_of(m).name for m in EXPECTED_MODES))

    def test_every_mode_has_a_file(self) -> None:
        for mode in EXPECTED_MODES:
            self.assertTrue(file_of(mode).is_file(), mode)


class OneProviderEach(unittest.TestCase):
    def test_a_file_has_exactly_one_provider_and_every_route_uses_only_it(self) -> None:
        for mode in EXPECTED_MODES:
            cfg = load(mode)
            self.assertEqual(len(cfg["providers"]), 1, mode)
            (name,) = cfg["providers"]
            self.assertEqual(set(cfg["routes"]), ROUTES, mode)
            for route, body in cfg["routes"].items():
                self.assertEqual(body["default"], [name], f"{mode} {route}")
                self.assertEqual(body["by_locale"], {}, f"{mode} {route}")

    def test_the_provider_is_named_for_its_mode_in_the_loaders_32_characters_and_no_two_files_share_a_provider_name_or_endpoint(self) -> None:
        names, endpoints = set(), set()
        for mode in EXPECTED_MODES:
            (name,) = load(mode)["providers"]
            self.assertEqual(name, re.sub(r"[^a-z0-9]+", "_", mode), mode)  # at most 32 characters, the loader's rule
            names.add(name)
            endpoints.add(load(mode)["providers"][name]["endpoint"])
        self.assertEqual((len(names), len(endpoints)), (8, 8))

    def test_the_endpoint_is_the_cleartext_service_of_the_mode_on_the_provider_egress_network(self) -> None:
        for mode in EXPECTED_MODES:
            (p,) = load(mode)["providers"].values()
            self.assertEqual(p["endpoint"], f"http://evil-provider-{slug(mode)}:8090", mode)  # the adapter adds the route itself, `/v1` included; services/model/tests/test_provider_mode_attacks.py goes the whole way

    def test_the_mode_is_not_named_anywhere_the_service_reads(self) -> None:
        # REQ-TST-006: the model service has no code path that knows a provider is evil; the file says an endpoint and a pinned name, never "evil" as a setting.
        for mode in EXPECTED_MODES:
            (p,) = load(mode)["providers"].values()
            self.assertEqual(p["kind"], "openai_chat", mode)
            self.assertNotIn("mode", p, mode)


class OneSyntheticCredential(unittest.TestCase):
    def test_the_credential_file_is_one_synthetic_line(self) -> None:
        text = CREDENTIAL.read_text(encoding="utf-8")
        self.assertRegex(text.strip(), r"^SYNTHETIC-[A-Z0-9_-]{1,64}$")
        self.assertEqual(len(text.splitlines()), 1)

    def test_every_provider_takes_that_file_and_never_an_environment_variable(self) -> None:
        for mode in EXPECTED_MODES:
            (p,) = load(mode)["providers"].values()
            self.assertEqual(p["credential_file"], CREDENTIAL_PATH, mode)
            self.assertNotIn("credential_env", p, mode)


class NothingLive(unittest.TestCase):
    def test_no_file_names_a_real_endpoint_model_or_key(self) -> None:
        live_models = {p["model_version"] for f in LIVE.glob("harness-*.json") for p in json.loads(f.read_text(encoding="utf-8"))["providers"].values()}
        self.assertTrue(live_models)
        for mode in EXPECTED_MODES:
            text = file_of(mode).read_text(encoding="utf-8")
            (p,) = load(mode)["providers"].values()
            self.assertNotIn("https://", text, mode)
            self.assertNotIn(p["model_version"], live_models, mode)
            self.assertNotRegex(text, r"sk-|API_KEY|api\.openai|anthropic|googleapis", mode)

    def test_the_live_configurations_are_untouched_by_name(self) -> None:
        self.assertEqual(sorted(f.name for f in LIVE.glob("harness-*.json")), ["harness-gpt-6-luna.json", "harness-gpt-6.1-terra.json"])


if __name__ == "__main__":
    unittest.main()
