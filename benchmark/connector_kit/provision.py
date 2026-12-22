"""GW1 (A1332): the ops-route driver. It posts a record the kit MEASURED to the one signing route, `POST /v1/ops/tenants/{tenant}/connector-qualifications` of `cmd/ops` (A1024, EXE-15), with an operator client
certificate. It holds no key and signs nothing: the ops process checks the record against the evidence rules, seals it with the qualification ring and stores it. A record that carries `sig` is refused
here before anything is sent, a tier is never an argument, and nothing but the kit's own record is posted. SYNTHETIC."""
import json
import ssl
import urllib.error
import urllib.request
from typing import Any

Json = dict[str, Any]

STATUS = {200: "PROVISIONED", 401: "NOT_AUTHENTICATED", 403: "FORBIDDEN", 404: "NO_SUCH_TENANT", 409: "ALREADY_PROVISIONED", 422: "REFUSED"}


class Refused(Exception):
    """The record cannot be posted (it is not a record the kit measured)."""


def tls_context(ca_file: str, cert_file: str, key_file: str) -> ssl.SSLContext:
    """The operator's side of the mutual TLS: the ops listener's server CA and the operator's own client certificate."""
    ctx = ssl.create_default_context(ssl.Purpose.SERVER_AUTH, cafile=ca_file)
    ctx.load_cert_chain(cert_file, key_file)
    return ctx


def post_record(base_url: str, tenant_id: str, record: Json, context: ssl.SSLContext | None) -> str:
    """One post. Returns the route's own answer as a word (STATUS); an answer outside the route's contract is UNEXPECTED_<code>, never success."""
    if "sig" in record or not isinstance(record.get("tier"), str) or not record.get("connector_id") or not record.get("command"):
        raise Refused("the record is not an unsigned record of the kit")
    request = urllib.request.Request(f"{base_url.rstrip('/')}/v1/ops/tenants/{tenant_id}/connector-qualifications", data=json.dumps(record).encode("utf-8"),
                                     headers={"Content-Type": "application/json"}, method="POST")
    try:
        with urllib.request.urlopen(request, timeout=10, context=context) as answer:
            code = answer.status
    except urllib.error.HTTPError as err:
        code = err.code
    return STATUS.get(code, f"UNEXPECTED_{code}")
