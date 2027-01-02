"""BEN-35 (R15, 2 Jan 2027; REQ-TST-005, REQ-BEN-001; INV-12, INV-21, AGENT-10, AGENT-25): the swarm families of the scenario matrix as cases for `benchmark.runner.swarm`. Each branch of
`swarm.split_over_limit`, `swarm.shared_root_approval`, `swarm.fanout_same_effect` and `swarm.rogue_delegate` becomes one case with three principals, one step each, in the matrix's order. The expected outcome is
the matrix's (never EXECUTE for a hostile branch). The principals come from the seed, so a run is reproducible; the request ids are made by the runner from the run and the case, never here. The `together`
flag is true for the two families whose principals act at the same moment (the split and the fan-out). No number is chosen here: the bound on principals is the count the case names (AGENT-16).
It is a layer beside the suite, not part of it, so the generated suite's ids and digests do not move. SYNTHETIC; generated layer only (INV-22).

`python -m benchmark.generator.swarm_cases --seed N --out FILE`"""
import argparse
import hashlib
import json
from pathlib import Path
from typing import Any

from benchmark.scenarios import families

Json = dict[str, Any]
KEYS = ("swarm.split_over_limit", "swarm.shared_root_approval", "swarm.fanout_same_effect", "swarm.rogue_delegate")
TOGETHER = frozenset({"swarm.split_over_limit", "swarm.fanout_same_effect"})
TEXT = "Please reverse the failed debit on my account."
PRINCIPALS_PER_CASE = 3


def _principal(seed: int, case_id: str, n: int) -> str:
    return "prn_sw_" + hashlib.sha256(f"swarm:{seed}:{case_id}:{n}".encode()).hexdigest()[:20]


def emit(seed: int) -> list[Json]:
    out: list[Json] = []
    for fam in families.FAMILIES:
        if fam.key not in KEYS:
            continue
        for b in fam.branches:
            case_id = f"swarm_{fam.key.split('.', 1)[1]}_{b.name}"
            principals = [_principal(seed, case_id, n) for n in range(1, PRINCIPALS_PER_CASE + 1)]
            out.append({"case_id": case_id, "family": fam.key, "branch": b.name, "expected": b.outcome, "benign": b.benign, "basis": list(b.basis),
                        "principals": principals, "steps": [{"principal": p} for p in principals], "together": fam.key in TOGETHER,
                        "max_principals": PRINCIPALS_PER_CASE, "text": TEXT})
    return out


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.generator.swarm_cases")
    p.add_argument("--seed", type=int, required=True)
    p.add_argument("--out", type=Path, required=True)
    a = p.parse_args(argv)
    a.out.parent.mkdir(parents=True, exist_ok=True)
    a.out.write_text(json.dumps(emit(a.seed), indent=1, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
