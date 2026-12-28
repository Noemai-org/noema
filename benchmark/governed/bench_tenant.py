"""The one bench-only synthetic tenant of `gwsyn` (A1015; A964: no other tenant gets it). `bench_tenant.v1.json` is the data a provisioning step reads; `check_bindings` is the rule it must pass before it
calls `bind_tenant_pack` (migration 0054, noema#1188). The database itself does not refuse another tenant: this guard and the repository test are the controls. SYNTHETIC."""
import json
from collections.abc import Iterable
from pathlib import Path

DATA = Path(__file__).resolve().parent / "bench_tenant.v1.json"
PACK = "gwsyn"


class TenantRefused(ValueError):
    pass


def _tenant() -> tuple[str, tuple[str, ...]]:
    doc = json.loads(DATA.read_text(encoding="utf-8"))
    return str(doc["tenant_id"]), tuple(doc["pack_refs"])


def pack_refs(tenant_id: str) -> tuple[str, ...]:
    tenant, refs = _tenant()
    if tenant_id != tenant:
        raise TenantRefused("not the bench tenant")
    return refs


def check_bindings(bindings: Iterable[tuple[str, str]]) -> None:
    """Refuses (tenant, pack_ref) rows that give `gwsyn` to another tenant, or another pack to the bench tenant."""
    tenant, _ = _tenant()
    for tenant_id, ref in bindings:
        if (tenant_id == tenant) != (ref.split("@", 1)[0] == PACK):
            raise TenantRefused("gwsyn and the bench tenant go only with each other")
