"""The runner's client for the policy-publish helper (A791). SYNTHETIC; bench profile only.

`HttpPolicyPublisher(base_url, run_id).publish(case_id, document_id)` asks the helper, `POST /v1/bench/policy-publish` with `{"document_id", "run_id", "case_id"}`, to publish a policy document the helper's own
allowlist has approved. The runner holds no credential and sends none (no `Authorization` header): the helper runs as the tenant's Trust database role and signs with the `core-trust` key, which the runner must not hold
(INV-12, A474). Only `published` and `already_published` count; any other answer, a non-2xx status or no answer is `PolicyNotPublished`, which names no address and no body. The id is checked before anything is sent."""
import re
from typing import Any

from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError

Json = dict[str, Any]
DOCUMENT_ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}")
RUN_ID = re.compile(r"[A-Za-z0-9_.-]{1,64}")
ACCEPTED = frozenset({"published", "already_published"})


class PolicyNotPublished(Exception):
    """The document was not published, or the helper did not say it was."""


class HttpPolicyPublisher:
    def __init__(self, base_url: str, run_id: str, *, timeout: float = 30.0) -> None:
        if RUN_ID.fullmatch(run_id) is None:
            raise ValueError("the run id must be letters, digits, underscore, dot or hyphen")
        self._http = JsonClient(base_url, token=None, timeout=timeout)  # raises for anything but http and https
        self._run_id = run_id

    def publish(self, case_id: str, document_id: str) -> None:
        if DOCUMENT_ID.fullmatch(document_id) is None:
            raise PolicyNotPublished("the document id is not an id")
        try:
            answer, _ = self._http.request("POST", "/v1/bench/policy-publish", {"document_id": document_id, "run_id": self._run_id, "case_id": case_id})
        except (HttpError, TransportError):
            raise PolicyNotPublished("the helper did not publish the document") from None
        result = answer.get("result")
        if not isinstance(result, str) or result not in ACCEPTED:
            raise PolicyNotPublished(f"the helper did not accept the publication (result {result!r})" if isinstance(result, str) else "the helper did not accept the publication")
