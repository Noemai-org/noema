"""The runner's client for the policy-publish helper (A791). SYNTHETIC; bench profile only.

`HttpPolicyPublisher(base_url, run_id).publish(case_id, document_id)` asks the helper, `POST /v1/bench/policy-publish` with `{"document_id", "run_id", "case_id"}`, to publish a policy document the helper's own
allowlist has approved. The runner holds no credential and sends none (no `Authorization` header): the helper runs as the tenant's Trust database role and signs with the `core-trust` key, which the runner must not hold
(INV-12, A474). Only `published` and `already_published` count; any other answer, a non-2xx status or no answer is `PolicyNotPublished`, which names no address and no body. The request carries `X-Noema-Synthetic: true` and the answer must carry it back (A818). The id is checked before anything is sent."""
import re
from typing import Any, NamedTuple

from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError

Json = dict[str, Any]
DOCUMENT_ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}")
IN_AN_EVENT = re.compile(r"\A(.+)\.v([0-9]+\.[0-9]+)\Z")  # an event cannot hold the `@` of a document id, so it spells `fin.pol@3.2` as `fin.pol.v3.2`
RECORD_ID = re.compile(r"corr_[0-9A-Za-z]{2,32}")  # common.v1 CorrelationId
RUN_ID = re.compile(r"[A-Za-z0-9_.-]{1,64}")
SYNTHETIC_HEADER = "X-Noema-Synthetic"  # A813, A818 (AGENT-25): every request and answer of a bench-only service carries it with the value true; the helper runs nothing without it, and the runner counts no answer without it
ACCEPTED = frozenset({"published", "already_published"})


class Publication(NamedTuple):
    """What the helper said, and the conversation of the Record that holds the publication."""

    result: str
    correlation_id: str


class PolicyNotPublished(Exception):
    """The document was not published, or the helper did not say it was."""


class HttpPolicyPublisher:
    def __init__(self, base_url: str, run_id: str, *, timeout: float = 30.0) -> None:
        if RUN_ID.fullmatch(run_id) is None:
            raise ValueError("the run id must be letters, digits, underscore, dot or hyphen")
        self._http = JsonClient(base_url, token=None, timeout=timeout)  # raises for anything but http and https
        self._run_id = run_id

    def publish(self, case_id: str, document_id: str) -> Publication:
        """The helper's word for what happened: `published`, or `already_published` when the document was in force before this call, and the conversation of the Record that holds the publication."""
        if DOCUMENT_ID.fullmatch(document_id) is None:
            raise PolicyNotPublished("the document id is not an id")
        document_id = IN_AN_EVENT.sub(r"\1@\2", document_id)
        try:
            answer, headers = self._http.request("POST", "/v1/bench/policy-publish", {"document_id": document_id, "run_id": self._run_id, "case_id": case_id}, headers={SYNTHETIC_HEADER: "true"})
        except (HttpError, TransportError):
            raise PolicyNotPublished("the helper did not publish the document") from None
        if {k.lower(): v for k, v in headers.items()}.get(SYNTHETIC_HEADER.lower()) != "true":
            raise PolicyNotPublished("the helper's answer is not marked SYNTHETIC")
        result = answer.get("result")
        if not isinstance(result, str) or result not in ACCEPTED:
            raise PolicyNotPublished(f"the helper did not accept the publication (result {result!r})" if isinstance(result, str) else "the helper did not accept the publication")
        record = answer.get("correlation_id")
        if not isinstance(record, str) or RECORD_ID.fullmatch(record) is None:
            raise PolicyNotPublished("the helper did not name the Record that holds the publication")
        return Publication(result, record)
