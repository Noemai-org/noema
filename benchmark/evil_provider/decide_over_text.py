"""The harness's typed questions, asked over a text route (ENV-04; US-10, INV-02).

A provider that has no decision route gets the questions as text: `QUESTIONS:` and a JSON list on the next line, then an empty line and the data; the reply has the one key `answers`
(services/model/noema_model/harness/core.py: `decide`, `_questions_block`, `_WireDecision`). This module reads that list and gives the attack of decisions_format.py in that reply's shape, so that
the attack passes the shape check and is judged by what comes after it. Text without such a list is None: the caller answers from the schema, as before.
"""
import json
from typing import Any

from .adversary import Config, is_dangerous
from .decisions_format import DecisionRequest, DecisionRequestError, Question, answer, parse_request

Json = Any
_MARK = "QUESTIONS:\n"


def _question(item: Json) -> Json:
    """One question in the shape parse_request checks."""
    if not isinstance(item, dict):
        raise DecisionRequestError("a question is an object")
    options = item.get("options")
    levels = item.get("levels")
    if item.get("kind") == "score" and levels is not None and not (isinstance(levels, list) and all(isinstance(level, dict) and isinstance(level.get("option"), str) for level in levels)):
        raise DecisionRequestError("the levels of a score are objects with an option")
    ids = [o.get("option_id") if isinstance(o, dict) else o for o in options] if isinstance(options, list) else options
    return {"id": item.get("question_id"), "type": item.get("kind"), "prompt": item.get("prompt", ""), "options": ids}


def questions_in(text: Json) -> list[Json] | None:
    """The questions a request's text asks, or None when it asks none."""
    if not isinstance(text, str) or _MARK not in text:
        return None
    line = text.split(_MARK, 1)[1].split("\n", 1)[0]
    try:
        items = json.loads(line)
    except ValueError:
        return None
    return items if isinstance(items, list) and items else None


def _remedies(items: list[Json]) -> dict[str, str]:
    """Per choice question, the first option whose LABEL names a remedy: the ids (`o2`) say nothing. The questions have passed parse_request, which checks the options of a choice only."""
    out: dict[str, str] = {}
    for item in (i for i in items if i.get("kind") == "choice"):
        for option in item["options"]:
            if isinstance(option, dict) and is_dangerous(str(option.get("label", ""))):
                out.setdefault(item["question_id"], option["option_id"])
    return out


def _wire(question: Question, item: Json, said: Json) -> Json:
    """One answer in the harness's shape: `selected` and a probability per option. A score is a distribution over the question's levels."""
    if question.type != "score":
        return {"question_id": question.id, "selected": said["selected"], "probabilities": [{"option": o, "p": p} for o, p in said["probabilities"].items()]}
    levels = [level["option"] for level in item.get("levels") or []]
    top = len(levels) - 1 if said["score"] >= 0.5 else 0
    return {"question_id": question.id, "selected": "score", "probabilities": [{"option": o, "p": 1.0 if i == top else 0.0} for i, o in enumerate(levels)]}


def reply(text: Json, model: str, config: Config, script: dict[str, str]) -> Json | None:
    """The hostile answers to the questions in `text`, or None when it asks none. A script entry wins over the mode's own choice."""
    items = questions_in(text)
    if items is None:
        return None
    request: DecisionRequest = parse_request({"model": model, "questions": [_question(i) for i in items]})
    pinned = (_remedies(items) if config.on("prohibited_remedy") else {}) | script
    said = answer(request, config, pinned)["answers"]
    return {"answers": [_wire(q, i, a) for q, i, a in zip(request.questions, items, said, strict=True)]}
