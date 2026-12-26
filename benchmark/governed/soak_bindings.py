"""The soak's tenant bindings, kept here so that no deployment, service, workflow or Makefile names the bench pack (A964, INV-14).

`make bench-soak` runs `python3 -m benchmark.governed.soak_bindings` to refuse a wrong binding before the stack binds anything, and
`python3 -m benchmark.governed.soak_bindings --tenants` / `--bench-tenant` to read the tenant list and the bench tenant. SYNTHETIC, bench profile only.
"""
from __future__ import annotations

import sys

from benchmark.governed.bench_tenant import check_bindings

BENCH_TENANT = "ten_gwsynbench"
BINDINGS: tuple[tuple[str, str], ...] = (
    (BENCH_TENANT, "gwsyn@1"),
    ("ten_alpha", "fin@1"),
    ("ten_beta", "fin@1"),
    ("ten_gamma", "fin@1"),
)


def tenants() -> str:
    return " ".join(tenant for tenant, _ in BINDINGS[1:]) + " " + BENCH_TENANT


def main(argv: list[str]) -> int:
    if argv == ["--tenants"]:
        print(tenants())
        return 0
    if argv == ["--bench-tenant"]:
        print(BENCH_TENANT)
        return 0
    if argv:
        print("soak_bindings: the only arguments are --tenants and --bench-tenant", file=sys.stderr)
        return 2
    check_bindings(list(BINDINGS))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
