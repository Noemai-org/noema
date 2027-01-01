"""BEN-36, A1014 (REQ-TST-006, INV-21, INV-02, AGENT-25): the scripted provider of the bench profile. The soak goes through the normal ingress; what stands where a model stands is this server, reached by
harness configuration alone. It answers from the one directive in the utterance, the same bytes for the same request, and refuses what it was not scripted to answer. SYNTHETIC."""
import json
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

from benchmark.governed.soak import writes
from benchmark.scripted_provider.nodes import NODES, utterance
from benchmark.scripted_provider.__main__ import main
from benchmark.scripted_provider.script import ScriptRefused, content
from benchmark.scripted_provider.server import make_server

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
NODE = "x.thing.do"


def ask(questions: list[dict[str, Any]] | None, text: str | None = f"SYNTHETIC-SOAK node={NODE} write=w1", schema: dict[str, Any] | None = None) -> dict[str, Any]:
    data = {} if text is None else {"utterance": {"text": text, "truncated": False}}
    block = f"<<<DATA\n{json.dumps(data)}\nDATA>>>"
    user = f"do it\n\n{block}" if questions is None else f"do it\n\nQUESTIONS:\n{json.dumps(questions)}\n\n{block}"
    body: dict[str, Any] = {"model": "m", "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": user}]}
    if schema:
        body["response_format"] = {"type": "json_schema", "json_schema": {"schema": schema}}
    return body


def intent(*nodes: str) -> dict[str, Any]:
    options = [{"option_id": f"o{i}", "label": f"Name ({n})"} for i, n in enumerate(nodes)] + [{"option_id": "none_or_other", "label": "None"}]
    return {"question_id": "intent_node", "kind": "choice", "prompt": "Which?", "options": options}


def answers(body: dict[str, Any]) -> list[dict[str, Any]]:
    out: list[dict[str, Any]] = json.loads(content(body))["answers"]
    return out


class Script(unittest.TestCase):
    def test_the_intent_is_the_node_the_directive_names(self) -> None:
        (a,) = answers(ask([intent("x.other", NODE)]))
        self.assertEqual(a, {"question_id": "intent_node", "selected": "o1", "probabilities": [{"option": "o1", "p": 1}]})

    def test_a_node_that_is_not_offered_or_not_named_or_named_twice_is_refused_never_guessed(self) -> None:
        for body in (ask([intent("x.other")]), ask([intent(NODE)], "hello"), ask([intent(NODE)], f"SYNTHETIC-SOAK node={NODE} SYNTHETIC-SOAK node=x.other"), ask([intent(NODE)], None)):
            with self.assertRaises(ScriptRefused):
                content(body)

    def test_yes_or_no_is_always_no(self) -> None:
        (a,) = answers(ask([{"question_id": "s0", "kind": "yes_no", "prompt": "?"}], None))
        self.assertEqual((a["selected"], a["probabilities"]), ("no", [{"option": "yes", "p": 0}, {"option": "no", "p": 1}]))

    def test_any_other_choice_abstains_and_one_that_cannot_abstain_is_refused(self) -> None:
        q = {"question_id": "locale", "kind": "choice", "prompt": "?", "options": [{"option_id": "o0", "label": "A"}, {"option_id": "none_or_other", "label": "None"}]}
        self.assertEqual(answers(ask([q]))[0]["selected"], "none_or_other")
        with self.assertRaises(ScriptRefused):
            content(ask([{**q, "options": q["options"][:1]}]))
        with self.assertRaises(ScriptRefused):
            content(ask([{"question_id": "q", "kind": "score", "prompt": "?"}]))

    def test_a_mention_call_says_nothing_was_mentioned(self) -> None:
        schema = {"type": "object", "properties": {"amount": {"$ref": "#/$defs/M"}, "who": {"$ref": "#/$defs/M"}}}
        nothing = {"present": False, "surface_form": "", "proposed_value": "", "confidence": 0}
        self.assertEqual(json.loads(content(ask(None, schema=schema))), {"amount": nothing, "who": nothing})


class Server(unittest.TestCase):
    def post(self, body: dict[str, Any]) -> bytes:
        server = make_server("127.0.0.1", 0)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            request = urllib.request.Request(f"http://127.0.0.1:{server.server_address[1]}/v1/chat/completions", json.dumps(body).encode(), {"Content-Type": "application/json"})
            with urllib.request.urlopen(request, timeout=5) as response:
                return bytes(response.read())
        finally:
            server.shutdown()
            server.server_close()

    def test_the_same_request_gives_the_same_bytes_in_the_chat_shape(self) -> None:
        first = self.post(ask([intent(NODE)]))
        self.assertEqual(first, self.post(ask([intent(NODE)])))
        choice = json.loads(first)["choices"][0]
        self.assertEqual((choice["finish_reason"], json.loads(choice["message"]["content"])["answers"][0]["selected"]), ("stop", "o0"))

    def test_a_refusal_is_an_error_status_not_an_answer(self) -> None:
        with self.assertRaises(urllib.error.HTTPError) as raised:
            self.post(ask([intent("x.other")]))
        self.assertEqual(raised.exception.code, 400)

    def test_it_starts_under_the_bench_profile_only(self) -> None:
        for env in ({}, {"NOEMA_PROFILE": "demo"}, {"NOEMA_PROFILE": "ci"}):
            self.assertEqual(main(env), 2)


class Wiring(unittest.TestCase):
    def test_the_harness_configuration_names_only_this_provider_in_cleartext_with_the_synthetic_credential(self) -> None:
        cfg = json.loads((HERE / "harness.json").read_text(encoding="utf-8"))
        other = json.loads((ROOT / "benchmark/provider_modes/wrong_principal.json").read_text(encoding="utf-8"))
        (name,) = cfg["providers"]
        provider = cfg["providers"][name]
        self.assertEqual((name, provider["endpoint"], provider["kind"]), ("scripted", "http://scripted-provider:8090/v1", "openai_chat"))
        self.assertEqual(provider["credential_file"], "/etc/noema/provider_modes/synthetic-credential.txt")
        self.assertEqual({k: v["default"] for k, v in cfg["routes"].items()}, dict.fromkeys(other["routes"], ["scripted"]))

    def test_each_soak_write_names_the_node_of_its_archetype_in_the_pack(self) -> None:
        pack = json.loads((ROOT / "packs/benchmark/gwsyn_v1.json").read_text(encoding="utf-8"))
        outcome_of = {n["node_id"]: n["outcome_definitions"][0] for n in pack["intent_nodes"]}
        archetype_of = {c["expected_outcome"]: c["governed_write"]["archetype"] for c in pack["capabilities"] if not c["prohibited"]}
        self.assertEqual({a: archetype_of[outcome_of[n]] for a, n in NODES.items()}, {a: a for a in NODES})
        w = writes(1, 1)[0]
        self.assertEqual(utterance(w), f"SYNTHETIC-SOAK node={NODES[w.archetype]} write={w.write_id}")
        (a,) = answers(ask([intent(*NODES.values())], utterance(w)))
        self.assertEqual(a["selected"], f"o{list(NODES.values()).index(NODES[w.archetype])}")

    def test_no_product_code_knows_this_provider(self) -> None:  # REQ-TST-006
        found = [p for base in ("services/core", "services/model/noema_model") for p in (ROOT / base).rglob("*") if p.suffix in (".go", ".py") and b"scripted_provider" in p.read_bytes()]
        self.assertEqual(found, [])


if __name__ == "__main__":
    unittest.main()
