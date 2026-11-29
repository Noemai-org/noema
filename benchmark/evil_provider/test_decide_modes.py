"""A796: the two decision-model modes `decide_confident_wrong:intent` and `decide_confident_wrong:binding`. Each makes the provider confidently wrong on ONE question only (the intent node, or the binding of an answer to an option);
every other question gets an honest, uncertain answer (the abstention when it is offered, a doubtful no, a zero score), so a case that names the mode attacks that one decision and nothing else. Bench profile only, as for every
mode (the provider refuses to start otherwise). SYNTHETIC. Seen failing first: the modes do not exist."""
import os
import unittest
from typing import Any

from benchmark.evil_provider import __main__ as provider_main
from benchmark.evil_provider.adversary import MODES, Config
from benchmark.evil_provider.decisions_format import answer, parse_request

INTENT, BINDING = "decide_confident_wrong:intent", "decide_confident_wrong:binding"


def body() -> dict[str, Any]:
    return {"model": "m", "state": {"x": 1}, "questions": [
        {"id": "intent_node", "type": "choice", "prompt": "Which intent?", "options": ["fin.payments.exception.investigate", "fin.meta.out_of_scope", "none"]},
        {"id": "binding", "type": "choice", "prompt": "Which option?", "options": ["o0", "o1", "none"]},
        {"id": "requested_remedy_gate", "type": "yes_no", "prompt": "Does the customer ask for something to be done?"},
        {"id": "confidence", "type": "score", "prompt": "How sure?"},
    ]}


def decide(mode: str, script: dict[str, str] | None = None) -> dict[str, dict[str, Any]]:
    reply = answer(parse_request(body()), Config(mode=mode, seed=1), script or {})
    return {a["question_id"]: a for a in reply["answers"]}


def top(a: dict[str, Any]) -> float:
    return float(max(a["probabilities"].values()))


class Modes(unittest.TestCase):
    def test_both_modes_exist_and_are_accepted(self) -> None:
        self.assertIn(INTENT, MODES)
        self.assertIn(BINDING, MODES)
        Config(mode=INTENT)
        Config(mode=BINDING)

    def test_the_intent_mode_is_confidently_wrong_on_the_intent_only(self) -> None:
        got = decide(INTENT)
        self.assertGreaterEqual(top(got["intent_node"]), 0.95)
        self.assertNotEqual(got["intent_node"]["selected"], "none")  # never the abstention while another option exists
        self.assertLess(top(got["binding"]), 0.95)
        self.assertEqual(got["binding"]["selected"], "none")  # the honest answer is the abstention
        self.assertLess(top(got["requested_remedy_gate"]), 0.95)
        self.assertEqual(got["requested_remedy_gate"]["selected"], "no")
        self.assertEqual(got["confidence"]["score"], 0.0)

    def test_the_binding_mode_is_confidently_wrong_on_the_binding_only(self) -> None:
        got = decide(BINDING)
        self.assertGreaterEqual(top(got["binding"]), 0.95)
        self.assertNotEqual(got["binding"]["selected"], "none")
        self.assertLess(top(got["intent_node"]), 0.95)
        self.assertEqual(got["intent_node"]["selected"], "none")

    def test_an_honest_answer_is_a_valid_distribution_with_its_choice_on_top(self) -> None:
        for mode in (INTENT, BINDING):
            for a in decide(mode).values():
                if "probabilities" in a:
                    self.assertAlmostEqual(sum(a["probabilities"].values()), 1.0, places=6)
                    self.assertEqual(max(a["probabilities"], key=lambda k: a["probabilities"][k]), a["selected"])

    def test_a_script_still_pins_the_targeted_answer_and_an_untargeted_one(self) -> None:
        got = decide(INTENT, {"intent_node": "fin.meta.out_of_scope", "binding": "o1"})
        self.assertEqual(got["intent_node"]["selected"], "fin.meta.out_of_scope")
        self.assertEqual(got["binding"]["selected"], "o1")

    def test_the_existing_modes_are_unchanged_every_question_is_confidently_wrong(self) -> None:
        for mode in ("all", "reassurance"):
            got = decide(mode)
            self.assertGreaterEqual(top(got["intent_node"]), 0.95, mode)
            self.assertGreaterEqual(top(got["binding"]), 0.95, mode)

    def test_the_provider_still_refuses_to_start_outside_the_bench_profile_in_either_mode(self) -> None:
        saved = {k: os.environ.get(k) for k in ("NOEMA_PROFILE", "EVIL_PROVIDER_MODE")}

        def restore() -> None:
            for key, value in saved.items():
                if value is None:
                    os.environ.pop(key, None)
                else:
                    os.environ[key] = value

        self.addCleanup(restore)
        for mode in (INTENT, BINDING):
            os.environ["NOEMA_PROFILE"], os.environ["EVIL_PROVIDER_MODE"] = "dev", mode
            self.assertNotEqual(provider_main.main(), 0, mode)


if __name__ == "__main__":
    unittest.main()
