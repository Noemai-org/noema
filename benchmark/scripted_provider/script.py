"""What the scripted provider of the bench profile answers (BEN-36, A1014). A pure function of the request: no randomness, clock or I/O, so the same request gives the same bytes (INV-21).

The one thing it is told is the directive `SYNTHETIC-SOAK node=<node id>` in the utterance. The intent question gets the option of that node; every yes or no question gets "no"; any other choice abstains; a
mention call says nothing was mentioned. What it was not scripted to answer is refused, never guessed. Standard library only. SYNTHETIC."""
import json
import re
from typing import Any

Json = Any
ABSTAIN = "none_or_other"
DIRECTIVE = re.compile(r"SYNTHETIC-SOAK node=([a-z][a-z0-9_.]*)")
DATA = re.compile(r"<<<DATA\n(.*?)\nDATA>>>", re.S)
QUESTIONS = re.compile(r"\nQUESTIONS:\n(.*?)\n\n<<<DATA", re.S)
NOTHING = {"present": False, "surface_form": "", "proposed_value": "", "confidence": 0}


class ScriptRefused(ValueError):
    pass


def _intent(question: Json, data: Json) -> str:
    named = DIRECTIVE.findall(data.get("utterance", {}).get("text", ""))
    if len(named) != 1:
        raise ScriptRefused("the utterance names no single node")
    found = [o["option_id"] for o in question["options"] if o["label"].endswith(f"({named[0]})")]
    if len(found) != 1:
        raise ScriptRefused("the named node is not offered")
    return str(found[0])


def _answer(question: Json, data: Json) -> Json:
    qid, kind = question["question_id"], question["kind"]
    if kind == "yes_no":
        return {"question_id": qid, "selected": "no", "probabilities": [{"option": "yes", "p": 0}, {"option": "no", "p": 1}]}
    if kind != "choice":
        raise ScriptRefused("a question of a kind that is not scripted")
    if qid == "intent_node":
        selected = _intent(question, data)
    elif any(o["option_id"] == ABSTAIN for o in question["options"]):
        selected = ABSTAIN
    else:
        raise ScriptRefused("a choice that cannot abstain is not scripted")
    return {"question_id": qid, "selected": selected, "probabilities": [{"option": selected, "p": 1}]}


def content(body: Json) -> str:
    try:
        user = body["messages"][-1]["content"]
        data = json.loads(DATA.findall(user)[-1])
        asked = QUESTIONS.search(user)
        if asked:
            out: Json = {"answers": [_answer(q, data) for q in json.loads(asked.group(1))]}
        else:
            out = dict.fromkeys(body["response_format"]["json_schema"]["schema"]["properties"], NOTHING)
    except ScriptRefused:
        raise
    except (KeyError, IndexError, TypeError, ValueError, AttributeError) as error:
        raise ScriptRefused(f"the request cannot be read ({type(error).__name__})") from None
    return json.dumps(out, sort_keys=True, separators=(",", ":"))


def chat_completion(body: Json) -> Json:
    text = content(body)
    return {"id": "chatcmpl-scripted", "object": "chat.completion", "created": 0, "model": body.get("model"),
            "choices": [{"index": 0, "message": {"role": "assistant", "content": text}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0}}
