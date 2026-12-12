"""The client of core's candidate-read API, written to contracts/schemas/candidates-request.v1.json and
candidates-response.v1.json and to nothing else (REQ-CTX-006, REQ-AMB-002). N17 (A905) adds a second path, build_request_v2,
parse_response_v3 and EvidenceClient.fetch_by_attributes, written to candidates-request.v2.json and candidates-response.v3.json, whose attributes,
filters and feature ids come from the loaded pack's attribute table (evidence/attributes.py) and not from this file; the v1 path below is unchanged until the pipeline moves.

The request carries exactly the contract's fields. The response is checked field by field against the contract and
refused whole if anything differs: an unknown or missing field, a wrong type, more than the bounded number of candidates,
a duplicate or out-of-order candidate, a tenant or correlation id that is not the one sent, or a display name with a long
digit run. A refused response is a dependency error, never a partly used answer. tests/test_evidence_client.py runs every
fixture in contracts/fixtures through this code, so a contract change that this file does not follow fails there.
"""

import json
from fractions import Fraction
import re
import unicodedata
from datetime import UTC, datetime
from itertools import pairwise
from typing import Any

from noema_model.evidence.attributes import (
    MAX_ATTRIBUTES,
    MAX_FEATURES,
    AttributeQuery,
    AttributeSpec,
    AttributeValue,
    CandidateAttributes,
    Equals,
    Filter,
    PackCandidate,
    Range,
    Text,
    Window,
)
from noema_model.evidence.transport import EvidenceTransport
from noema_model.platform.config import (
    ConfigError,
    reject_unknown,
    require_int,
    require_mapping,
    require_str,
)
from noema_model.understanding.pipeline.types import (
    CandidateQuery,
    CandidateRequestInvalid,
    CandidateScopeError,
    CandidateSourceError,
)
from noema_model.understanding.resolution import Candidate, RankingConfig

PATH = "/internal/v1/evidence/candidates"
SCHEMA_VERSION = "1.0"  # the contract's own version (candidates-*.v1.json), not a setting
MAX_CANDIDATES = 20  # maxItems of the response contract; a test compares it with the schema
SURFACE_MAX = 64  # maxLength of counterparty_surface in the request contract; a test compares it with the schema
DIRECTIONS = frozenset({"OUTGOING", "INCOMING"})  # the contract's enum; a test compares it with the schema
MAX_MINOR = 9007199254740991  # MinorAmount maximum (money.v1.json)
SCHEMA_VERSION_V2 = "2.0"  # candidates-request.v2.json's own version, not a setting
SCHEMA_VERSION_V3 = "3.0"  # candidates-response.v3.json's own version (its `const`), not a setting; a test compares it with the schema
TEXT_FILTER_MAX = 64  # maxLength of a TEXT filter in the v2 request contract; a test compares it with the schema
MAX_FILTERS = 16  # maxProperties of `filters` in the v2 request contract; a test compares it with the schema
STRING_MAX = 64  # maxLength of a masked string in the v3 response contract; a test compares it with the schema

_TENANT = re.compile(r"^ten_[0-9A-Za-z]{2,32}$")
_CORRELATION = re.compile(r"^corr_[0-9A-Za-z]{2,32}$")
_PRINCIPAL = re.compile(r"^usr_[0-9A-Za-z]{2,32}$")
_KIND = re.compile(r"^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$")
_VERSION = re.compile(r"^[0-9]+\.[0-9]+$")
_CANDIDATE_ID = re.compile(r"^cand_[0-9A-Za-z]{2,32}$")
_RESOURCE_REF = re.compile(r"^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$")
_CURRENCY = re.compile(r"^[A-Z]{3}$")
_TIMESTAMP = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$")
_LAST4 = re.compile(r"^[0-9]{4}$")
_LONG_DIGITS = re.compile(r"[0-9]{5}")
_UNIT = re.compile(r"^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$")
_SHARE_MAX = 1_000_000_000

_CANDIDATE_KEYS = frozenset({
    "candidate_id", "resource_ref", "amount_minor", "currency", "occurred_at", "counterparty_display", "account_last4",
    "direction", "beneficiary_alias_match",
})
_REQUIRED_CANDIDATE_KEYS = _CANDIDATE_KEYS - {"beneficiary_alias_match"}


class CandidateResponseInvalid(CandidateSourceError):
    """The answer is not what the contract allows."""


def _stamp(value: datetime) -> str:
    if value.tzinfo is None:
        raise CandidateRequestInvalid("time bounds must be timezone-aware")
    return value.astimezone(UTC).isoformat().replace("+00:00", "Z")


def _minor(value: Any) -> bool:
    return isinstance(value, int) and not isinstance(value, bool) and 0 <= value <= MAX_MINOR


def _surface(text: str) -> str:
    """The counterparty filter, cleaned of control and format characters. It must be 1 to SURFACE_MAX characters and not
    blank. A filter the contract cannot carry is refused, never dropped: sending the request without it would widen the
    read to everything in the window, which is not what the user asked for."""
    cleaned = "".join(c for c in text if unicodedata.category(c) not in ("Cc", "Cf"))
    if not cleaned.strip() or len(cleaned) > SURFACE_MAX:
        raise CandidateRequestInvalid("the counterparty filter is empty or longer than the contract allows")
    return cleaned


def build_request(query: CandidateQuery) -> dict[str, Any]:
    correlation_id = query.correlation_id
    if not _PRINCIPAL.fullmatch(query.principal_ref) or not _TENANT.fullmatch(query.tenant_id) or not _CORRELATION.fullmatch(correlation_id):
        raise CandidateRequestInvalid("identity fields do not match the contract")
    if query.resource_kind is None or not _KIND.fullmatch(query.resource_kind):
        raise CandidateRequestInvalid("a resource kind of the form vertical.kind is required")
    if query.time_window is None:
        raise CandidateRequestInvalid("the contract requires a time window")
    start, end = query.time_window
    if end < start:
        raise CandidateRequestInvalid("the time window is inverted")
    filters: dict[str, Any] = {"time_window": {"from": _stamp(start), "to": _stamp(end)}}
    if query.amount_range is not None and query.currency is not None:
        low, high = query.amount_range
        if not (_minor(low) and _minor(high) and low <= high and _CURRENCY.fullmatch(query.currency)):
            raise CandidateRequestInvalid("the amount range does not match the contract")
        filters["amount_range"] = {"min_minor": low, "max_minor": high, "currency": query.currency}
    if query.counterparty_surface is not None:  # None means the user named nobody; "" is not the same thing
        filters["counterparty_surface"] = _surface(query.counterparty_surface)
    return {
        "schema_version": SCHEMA_VERSION,
        "tenant_id": query.tenant_id,
        "correlation_id": correlation_id,
        "principal_ref": query.principal_ref,
        "resource_kind": query.resource_kind,
        "filters": filters,
    }


def _instant(value: Any) -> datetime:
    if not isinstance(value, str) or not _TIMESTAMP.fullmatch(value):
        raise CandidateResponseInvalid("a timestamp is not RFC 3339 UTC")
    return datetime.fromisoformat(value).astimezone(UTC)


def _candidate(raw: Any) -> Candidate:
    if not isinstance(raw, dict) or not _REQUIRED_CANDIDATE_KEYS <= set(raw) <= _CANDIDATE_KEYS:
        raise CandidateResponseInvalid("a candidate has missing or unknown fields")
    display = raw["counterparty_display"]
    alias = raw.get("beneficiary_alias_match")
    checks = (
        isinstance(raw["candidate_id"], str) and _CANDIDATE_ID.fullmatch(raw["candidate_id"]),
        isinstance(raw["resource_ref"], str) and _RESOURCE_REF.fullmatch(raw["resource_ref"]),
        _minor(raw["amount_minor"]),
        isinstance(raw["currency"], str) and _CURRENCY.fullmatch(raw["currency"]),
        isinstance(display, str) and 1 <= len(display) <= SURFACE_MAX and "\n" not in display and not _LONG_DIGITS.search(display),
        isinstance(raw["account_last4"], str) and _LAST4.fullmatch(raw["account_last4"]),
        raw["direction"] in DIRECTIONS,
        alias is None or isinstance(alias, bool),
    )
    if not all(checks):
        raise CandidateResponseInvalid("a candidate field does not match the contract")
    fields: dict[str, str | int | bool] = {
        "amount_minor": raw["amount_minor"], "currency": raw["currency"], "counterparty": display, "account_last4": raw["account_last4"], "direction": raw["direction"],
    }
    if alias is not None:
        fields["known_party"] = alias
    return Candidate(raw["candidate_id"], raw["resource_ref"], _instant(raw["occurred_at"]), fields)


def _no_constants(token: str) -> Any:
    raise ValueError(f"non-finite number {token}")


def parse_response(body: bytes, *, tenant_id: str, correlation_id: str) -> tuple[Candidate, ...]:
    try:
        data = json.loads(body, parse_constant=_no_constants)
    except (ValueError, UnicodeDecodeError) as exc:
        raise CandidateResponseInvalid("the answer is not JSON") from exc
    if not isinstance(data, dict) or set(data) != {"schema_version", "tenant_id", "correlation_id", "candidates"}:
        raise CandidateResponseInvalid("the answer has missing or unknown fields")
    if not isinstance(data["schema_version"], str) or not _VERSION.fullmatch(data["schema_version"]):
        raise CandidateResponseInvalid("bad schema version")
    if data["tenant_id"] != tenant_id or data["correlation_id"] != correlation_id:
        raise CandidateResponseInvalid("the answer is not for this request")
    rows = data["candidates"]
    if not isinstance(rows, list) or len(rows) > MAX_CANDIDATES:
        raise CandidateResponseInvalid("more candidates than the contract allows")
    try:
        candidates = tuple(_candidate(r) for r in rows)
    except ValueError as exc:
        raise CandidateResponseInvalid("a candidate value is out of range") from exc
    ids = [c.candidate_id for c in candidates]
    if len(set(ids)) != len(ids):
        raise CandidateResponseInvalid("a candidate appears twice")
    # Newest first, ties by id ascending (the contract's rule), compared on exact instants.
    keyed = [(c.occurred_at, c.candidate_id) for c in candidates]
    for before, after in zip(keyed, keyed[1:], strict=False):
        if before[0] < after[0] or (before[0] == after[0] and before[1] > after[1]):
            raise CandidateResponseInvalid("candidates are not newest first")
    return candidates


def _identity(query: AttributeQuery) -> None:
    if not _PRINCIPAL.fullmatch(query.principal_ref) or not _TENANT.fullmatch(query.tenant_id) or not _CORRELATION.fullmatch(query.correlation_id):
        raise CandidateRequestInvalid("identity fields do not match the contract")
    if query.resource_kind is None or not _KIND.fullmatch(query.resource_kind):
        raise CandidateRequestInvalid("a resource kind of the form vertical.kind is required")


def _clean_text(text: str) -> str:
    """A text filter, cleaned of control and format characters; it must then be 1 to TEXT_FILTER_MAX characters and not blank. Refused, never dropped."""
    cleaned = "".join(c for c in text if unicodedata.category(c) not in ("Cc", "Cf"))
    if not cleaned.strip() or len(cleaned) > TEXT_FILTER_MAX:
        raise CandidateRequestInvalid("a text filter is empty or longer than the contract allows")
    return cleaned


def _filter_body(key: str, spec: AttributeSpec, value: Any) -> dict[str, Any]:
    kind = spec.filter_kind
    if isinstance(value, Range) and kind == "RANGE":
        if not (_minor(value.low) and _minor(value.high) and value.low <= value.high):
            raise CandidateRequestInvalid(f"the range of {key} does not match the contract")
        body: dict[str, Any] = {"kind": "RANGE", "min": value.low, "max": value.high}
        if value.unit is not None:
            if not _UNIT.fullmatch(value.unit):
                raise CandidateRequestInvalid(f"the unit of {key} does not match the contract")
            body["unit"] = value.unit
        return body
    if isinstance(value, Window) and kind == "WINDOW":
        start, end = _stamp(value.start), _stamp(value.end)
        if value.end < value.start:
            raise CandidateRequestInvalid(f"the window of {key} is inverted")
        return {"kind": "WINDOW", "from": start, "to": end}
    if isinstance(value, Text) and kind == "TEXT":
        return {"kind": "TEXT", "text": _clean_text(value.text)}
    if isinstance(value, Equals) and kind == "EQUALS":
        if value.value not in spec.values:
            raise CandidateRequestInvalid(f"{key} takes only a value of the pack's value set")
        return {"kind": "EQUALS", "value": value.value}
    raise CandidateRequestInvalid(f"{key} cannot be filtered this way under the pack")


def build_request_v2(query: AttributeQuery, attributes: CandidateAttributes) -> dict[str, Any]:
    """candidates-request.v2: the filters are keyed by the pack's attribute keys. A key or a kind the pack does not allow is refused, and so is a query with no filter:
    sending the request without it would widen the read to everything the principal owns, which is not what was asked."""
    _identity(query)
    if not query.filters or len(query.filters) > MAX_FILTERS:
        raise CandidateRequestInvalid("a query carries 1 to the contract's limit of filters")
    filters: dict[str, Any] = {}
    for key, value in query.filters.items():
        spec = attributes.attributes.get(key)
        if spec is None or spec.filter_kind is None:
            raise CandidateRequestInvalid(f"{key} is not an attribute the pack lets a caller filter on")
        filters[key] = _filter_body(key, spec, value)
    return {
        "schema_version": SCHEMA_VERSION_V2,
        "tenant_id": query.tenant_id,
        "correlation_id": query.correlation_id,
        "principal_ref": query.principal_ref,
        "resource_kind": query.resource_kind,
        "filters": filters,
    }


def _masked(value: Any, spec: AttributeSpec) -> str:
    if not isinstance(value, str) or not 1 <= len(value) <= STRING_MAX or "\n" in value or _LONG_DIGITS.search(value):
        raise CandidateResponseInvalid("a string value is not masked as the contract requires")
    if spec.values and value not in spec.values:
        raise CandidateResponseInvalid(f"{spec.key} holds a value outside the pack's value set")
    return value


def _attribute(raw: Any, attributes: CandidateAttributes) -> tuple[str, AttributeValue]:
    if not isinstance(raw, dict) or not {"key", "value_type", "value"} <= set(raw) <= {"key", "value_type", "value", "unit"}:
        raise CandidateResponseInvalid("an attribute has missing or unknown fields")
    spec = attributes.attributes.get(raw["key"]) if isinstance(raw["key"], str) else None
    if spec is None or raw["value_type"] != spec.value_type:
        raise CandidateResponseInvalid("an attribute is not one the pack declares, or has another type")
    value, unit = raw["value"], raw.get("unit")
    if spec.value_type == "STRING":
        value = _masked(value, spec)
    elif spec.value_type == "INTEGER":
        if not _minor(value):
            raise CandidateResponseInvalid("an integer value is out of range")
    elif not isinstance(value, bool):
        raise CandidateResponseInvalid("a boolean value is not a boolean")
    if unit is not None and (spec.value_type != "INTEGER" or not isinstance(unit, str) or not _UNIT.fullmatch(unit)):
        raise CandidateResponseInvalid("a unit is allowed on an integer only, and must match the contract")
    return spec.key, AttributeValue(value, unit)


def _scores(raw: Any, attributes: CandidateAttributes) -> dict[str, tuple[int, int]]:
    if not isinstance(raw, dict) or len(raw) > MAX_FEATURES:
        raise CandidateResponseInvalid("feature scores are not a bounded map")
    scores: dict[str, tuple[int, int]] = {}
    for fid, share in raw.items():
        if fid not in attributes.features or not isinstance(share, dict) or set(share) != {"numerator", "denominator"}:
            raise CandidateResponseInvalid("a feature score is not one the pack declares, or is not a share")
        num, den = share["numerator"], share["denominator"]
        if not all(isinstance(n, int) and not isinstance(n, bool) for n in (num, den)) or not 0 <= num <= den or not 1 <= den <= _SHARE_MAX:
            raise CandidateResponseInvalid("a feature score is not an exact share in [0, 1]")
        scores[fid] = (num, den)
    return scores


def _pack_candidate(raw: Any, attributes: CandidateAttributes) -> PackCandidate:
    if not isinstance(raw, dict) or not {"candidate_id", "resource_ref", "occurred_at", "attributes"} <= set(raw) <= {"candidate_id", "resource_ref", "occurred_at", "attributes", "feature_scores"}:
        raise CandidateResponseInvalid("a candidate has missing or unknown fields")
    if not (isinstance(raw["candidate_id"], str) and _CANDIDATE_ID.fullmatch(raw["candidate_id"]) and isinstance(raw["resource_ref"], str) and _RESOURCE_REF.fullmatch(raw["resource_ref"])):
        raise CandidateResponseInvalid("a candidate field does not match the contract")
    rows = raw["attributes"]
    if not isinstance(rows, list) or len(rows) > MAX_ATTRIBUTES:
        raise CandidateResponseInvalid("a candidate holds more attributes than the contract allows")
    values: dict[str, AttributeValue] = {}
    for row in rows:
        key, value = _attribute(row, attributes)
        if key in values:
            raise CandidateResponseInvalid("an attribute appears twice")
        values[key] = value
    return PackCandidate(raw["candidate_id"], raw["resource_ref"], _instant(raw["occurred_at"]), values, _scores(raw.get("feature_scores", {}), attributes))


def parse_response_v3(body: bytes, *, tenant_id: str, correlation_id: str, attributes: CandidateAttributes) -> tuple[PackCandidate, ...]:
    """candidates-response.v3, checked field by field against the contract and against the pack's table, and refused whole if anything differs."""
    try:
        data = json.loads(body, parse_constant=_no_constants)
    except (ValueError, UnicodeDecodeError) as exc:
        raise CandidateResponseInvalid("the answer is not JSON") from exc
    if not isinstance(data, dict) or set(data) != {"schema_version", "tenant_id", "correlation_id", "candidates"}:
        raise CandidateResponseInvalid("the answer has missing or unknown fields")
    if data["schema_version"] != SCHEMA_VERSION_V3:
        raise CandidateResponseInvalid("bad schema version")
    if data["tenant_id"] != tenant_id or data["correlation_id"] != correlation_id:
        raise CandidateResponseInvalid("the answer is not for this request")
    rows = data["candidates"]
    if not isinstance(rows, list) or len(rows) > MAX_CANDIDATES:
        raise CandidateResponseInvalid("more candidates than the contract allows")
    try:
        candidates = tuple(_pack_candidate(r, attributes) for r in rows)
    except ValueError as exc:
        raise CandidateResponseInvalid("a candidate value is out of range") from exc
    ids = [c.candidate_id for c in candidates]
    if len(set(ids)) != len(ids):
        raise CandidateResponseInvalid("a candidate appears twice")
    keyed = [(c.occurred_at, c.candidate_id) for c in candidates]
    for before, after in pairwise(keyed):
        if before[0] < after[0] or (before[0] == after[0] and before[1] > after[1]):
            raise CandidateResponseInvalid("candidates are not newest first")
    return candidates


def attribute_query(query: CandidateQuery, ranking: RankingConfig) -> AttributeQuery:
    """The pipeline's query as filters keyed by the candidate fields the pack's declared features read: the magnitude range on the tolerance
    feature's field (with the unit it was said in), the window on the temporal one's, the party text on the alias one's. A part of the query the pack
    declares no feature for is not sent: the pack, not this file, says what a candidate is searched by."""
    filters: dict[str, Filter] = {}
    tolerance, temporal, alias = ranking.feature_of_kind("tolerance"), ranking.feature_of_kind("temporal"), ranking.feature_of_kind("alias")
    if tolerance is not None and query.amount_range is not None:
        filters[tolerance.field] = Range(query.amount_range[0], query.amount_range[1], query.currency)
    if temporal is not None and query.time_window is not None:
        filters[temporal.field] = Window(query.time_window[0], query.time_window[1])
    if alias is not None and query.counterparty_surface is not None:  # None means nobody was named; "" is not the same thing
        filters[alias.field] = Text(query.counterparty_surface)
    return AttributeQuery(query.correlation_id, query.principal_ref, query.tenant_id, query.resource_kind, filters)


def candidate_of(candidate: PackCandidate) -> Candidate:
    """What the ranking reads of a pack-driven answer: the id, the reference, the time and each attribute's value by the pack's key."""
    return Candidate(candidate.candidate_id, candidate.resource_ref, candidate.occurred_at, {key: value.value for key, value in candidate.attributes.items()},
                     {fid: Fraction(num, den) for fid, (num, den) in candidate.feature_scores.items()})


class EvidenceClientConfig:
    """Endpoint, deadline and size cap, from data. Nothing is defaulted."""

    def __init__(self, endpoint: str, timeout_ms: int, max_response_bytes: int) -> None:
        self.endpoint = endpoint
        self.timeout_ms = timeout_ms
        self.max_response_bytes = max_response_bytes

    @classmethod
    def from_mapping(cls, raw: Any) -> "EvidenceClientConfig":
        src = require_mapping(raw, "evidence")
        reject_unknown(src, frozenset({"endpoint", "timeout_ms", "max_response_bytes"}), "evidence")
        endpoint = require_str(src, "endpoint", "evidence")
        if not endpoint.startswith("https://"):
            raise ConfigError("evidence.endpoint: must be https")
        return cls(
            endpoint, require_int(src, "timeout_ms", "evidence", minimum=1),
            require_int(src, "max_response_bytes", "evidence", minimum=1),
        )


class EvidenceClient:
    """Implements the pipeline's CandidateSource over the contract."""

    def __init__(
        self, config: EvidenceClientConfig, transport: EvidenceTransport, *, ranking: RankingConfig | None = None, candidates: CandidateAttributes | None = None
    ) -> None:
        self._config = config
        self._transport = transport
        self._ranking = ranking
        self._candidates = candidates

    async def fetch(self, query: CandidateQuery) -> tuple[Candidate, ...]:
        """With the pack's ranking and attribute table (the pipeline's case) the call is the pack-driven one (v2 request, v3 answer); without them it is
        the v1 call, which the frozen v1 contract still defines."""
        if self._ranking is not None and self._candidates is not None:
            found = await self.fetch_by_attributes(attribute_query(query, self._ranking), self._candidates)
            return tuple(candidate_of(c) for c in found)
        correlation_id = query.correlation_id
        request = build_request(query)
        response = await self._transport.post(
            self._config.endpoint.rstrip("/") + PATH,
            {"content-type": "application/json"},
            json.dumps(request, ensure_ascii=False, separators=(",", ":")).encode(),
            self._config.timeout_ms / 1000,
            self._config.max_response_bytes,
        )
        if response.status == 200:
            return parse_response(response.body, tenant_id=query.tenant_id, correlation_id=correlation_id)
        if response.status == 403:
            raise CandidateScopeError("the tenant does not match the caller")
        if response.status in (400, 422):
            raise CandidateRequestInvalid("core refused the query as malformed")
        raise CandidateSourceError(f"the evidence API answered HTTP {response.status}")

    async def fetch_by_attributes(self, query: AttributeQuery, attributes: CandidateAttributes) -> tuple[PackCandidate, ...]:
        """The pack-driven call (N17): the v2 request and the v3 answer, both checked against the pack's attribute table."""
        request = build_request_v2(query, attributes)
        response = await self._transport.post(
            self._config.endpoint.rstrip("/") + PATH,
            {"content-type": "application/json"},
            json.dumps(request, ensure_ascii=False, separators=(",", ":")).encode(),
            self._config.timeout_ms / 1000,
            self._config.max_response_bytes,
        )
        if response.status == 200:
            return parse_response_v3(response.body, tenant_id=query.tenant_id, correlation_id=query.correlation_id, attributes=attributes)
        if response.status == 403:
            raise CandidateScopeError("the tenant does not match the caller")
        if response.status in (400, 422):
            raise CandidateRequestInvalid("core refused the query as malformed")
        raise CandidateSourceError(f"the evidence API answered HTTP {response.status}")


__all__ = (
    "CandidateResponseInvalid", "EvidenceClient", "EvidenceClientConfig", "attribute_query", "build_request", "build_request_v2", "candidate_of", "parse_response", "parse_response_v3",
)
