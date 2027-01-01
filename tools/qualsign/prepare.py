"""Prepare the body a connector qualification record is signed over (SEC-21, A2010): the RFC 8785 form of the record without its `sig` member and with `tenant_id`, the tenant it is stored for.

    python3 -I tools/qualsign/prepare.py RECORD.json TENANT > body.jcs

The body is what `qualsign bytes|sign|verify` read. It uses tools/jcs_ref.py, the independent reference of the repository, standard library only. The core builds the same bytes with qualsig.Canonical from the
typed record; this file works from the JSON as written, so a record with a member the typed form drops or adds would differ: compare `qualsign bytes` with the core's own bytes before signing (runbook). SYNTHETIC tests only."""
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import jcs_ref  # noqa: E402


def body(record: dict, tenant: str) -> str:
    if not tenant:
        raise ValueError("a tenant is required: it is signed")
    if not str(record.get("schema_version", "")).startswith("1."):
        raise ValueError("only contract major 1 has a signed form")
    doc = {k: v for k, v in record.items() if k != "sig"}
    doc["tenant_id"] = tenant
    return jcs_ref.jcs(doc)


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print("usage: prepare.py RECORD.json TENANT", file=sys.stderr)
        return 2
    try:
        sys.stdout.write(body(json.loads(Path(argv[1]).read_text(encoding="utf-8")), argv[2]))
    except (ValueError, OSError, jcs_ref.NotCanonical) as err:
        print(f"prepare: {err}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
