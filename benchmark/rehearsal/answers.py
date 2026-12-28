"""The sheet and how it answers one model request (BEN-12). The request is read for the utterance and the closed questions it asks, and each question is answered by the option whose label the sheet names, so a change of wording or of option
order does not change the rehearsal. A text or a question the sheet does not have is refused: nothing is guessed. Standard library only."""
import json
import re
from pathlib import Path
from typing import Any

from .label import LABEL

Json = dict[str, Any]
SHEET = Path(__file__).parent / "answers.v1.json"
MEMBERS = {"intent", "remedy", "question_type", "language", "mixed", "amount", "counterparty", "when"}
CHOICES = "choices"  # optional: the value the customer's words express, for each slot of a closed vocabulary
_SURE, _REST = 0.97, 0.03
_DATA = re.compile(r"<<<DATA\n(.*)\nDATA>>>\s*\Z", re.DOTALL)


class NoAnswer(ValueError):
    """The sheet has no answer for this request."""


def load(path: Path = SHEET) -> dict[str, Json]:
    doc = json.loads(path.read_text(encoding="utf-8"))
    if doc.get("label") != LABEL or doc.get("synthetic") is not True:
        raise NoAnswer(f"the sheet is not labelled {LABEL}")
    texts: dict[str, Json] = doc["texts"]
    for text, entry in texts.items():
        if set(entry) - {CHOICES} != MEMBERS:
            raise NoAnswer(f"the entry for {text!r} must have exactly {', '.join(sorted(MEMBERS))}")
    return texts


def answer(request_input: str, sheet: dict[str, Json]) -> str:
    """The reply text of one request: `input` is the user part the model service sends."""
    found = _DATA.search(request_input)
    if found is None:
        raise NoAnswer("the request has no DATA block")
    data = json.loads(found.group(1))
    if "QUESTIONS:\n" not in request_input:
        return json.dumps(_mentions(_entry(data, sheet)))
    questions = json.loads(request_input.split("QUESTIONS:\n", 1)[1].split("\n\n<<<DATA", 1)[0])
    return json.dumps({"answers": [_one(q, data, sheet) for q in questions]})


def _entry(data: Json, sheet: dict[str, Json]) -> Json:
    text = data.get("utterance", {}).get("text")
    if text not in sheet:
        raise NoAnswer("the sheet has no entry for this text")
    return sheet[text]


def _one(question: Json, data: Json, sheet: dict[str, Json]) -> Json:
    name = question["question_id"]
    if question["kind"] == "yes_no":
        yes = _yes(name, data, sheet)
        return {"question_id": name, "selected": "yes" if yes else "no", "probabilities": [{"option": "yes", "p": _SURE if yes else _REST}, {"option": "no", "p": _REST if yes else _SURE}]}
    if question["kind"] != "choice":
        raise NoAnswer(f"the sheet answers no question of kind {question['kind']}")
    chosen = _option(question, _entry(data, sheet))
    others = [o["option_id"] for o in question["options"] if o["option_id"] != chosen]
    share = _REST / len(others) if others else 0.0
    return {"question_id": name, "selected": chosen, "probabilities": [{"option": o["option_id"], "p": (_SURE if others else 1.0) if o["option_id"] == chosen else share} for o in question["options"]]}


def _yes(name: str, data: Json, sheet: dict[str, Json]) -> bool:
    if name == "requested_remedy_gate":
        return _entry(data, sheet)["remedy"] is not None
    if name == "code_switching":
        return bool(_entry(data, sheet)["mixed"])
    if re.fullmatch(r"[fs][0-9]+", name):  # an ambiguity flag, or whether a text gives instructions: no text of the sheet does either
        return False
    raise NoAnswer(f"the sheet has no answer for question {name}")


def _option(question: Json, entry: Json) -> str:
    wanted = {**entry.get(CHOICES, {}), "intent_node": entry["intent"], "question_type": entry["question_type"], "locale": entry["language"], "requested_remedy": entry["remedy"]}.get(question["question_id"])
    if wanted is None:
        raise NoAnswer(f"the sheet has no answer for question {question['question_id']}")
    found = [o["option_id"] for o in question["options"] if o["label"] == wanted or o["label"].endswith(f"({wanted})")]
    if len(found) != 1:
        raise NoAnswer(f"no single option of {question['question_id']} is {wanted}")
    return str(found[0])


def _mentions(entry: Json) -> Json:
    """A slot is the customer's own words, or a pair: the words and the plain reading of them."""
    out: Json = {}
    for slot in ("amount", "counterparty", "when"):
        said = entry[slot]
        words, reading = said if isinstance(said, list) else (said or "", said or "")
        out[slot] = {"present": said is not None, "surface_form": words, "proposed_value": reading, "confidence": _SURE if said else 0.0}
    return out
