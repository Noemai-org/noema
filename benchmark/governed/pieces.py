"""BEN-36: what the soak needs, read from the tree. the list a person wrote on 9 Dec (`ingress.PIECES`, since removed) went stale: the dispatcher, revalidator, plan source, verifier, gwsyn connector and per-pack loader are merged.
This module asks the files. A piece is IN_TREE when every file it names exists and holds the text it names. It is WIRED when a deploy, workflow or Makefile names it, which is a different answer: a piece in the tree
and not wired is never reported as a pass. `python -m benchmark.governed.pieces` prints the report and exits 3 while any piece is not wired. It reads no held-out or oracle material. SYNTHETIC."""
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
Json = dict[str, Any]
WIRING_PLACES = ("deploy", ".github/workflows", "Makefile", "tools/ci")


@dataclass(frozen=True)
class Piece:
    name: str
    owner: str
    evidence: tuple[tuple[str, str], ...]  # (path, text that must be in it)
    wired_by: str | None  # text a deploy, workflow or Makefile file must hold; None: nothing to wire
    gap: str  # what is left once the files exist, said plainly


CORE = "services/core/cmd/core/"
PIECES: tuple[Piece, ...] = (
    Piece("dispatcher", "EXE-15, EL", ((CORE + "compose_governed_route.go", "s.Dispatcher, s.Revalidator = route, route"), ("services/core/execution/bridge/connector_dispatch.go", "func ")), None,
          "composed by the governed route over the connector; not yet shown dispatching a gwsyn write in a running stack"),
    Piece("revalidator", "EXE-16, EL", ((CORE + "compose_governed_route.go", "s.Dispatcher, s.Revalidator = route, route"), ("services/core/execution/bridge/connector_revalidate.go", "func ")), None,
          "the same: composed, not yet shown revalidating a gwsyn write in a running stack"),
    Piece("plan source", "STM-01, C1+AG", ((CORE + "compose_plansource_build.go", "func composePlanSource"),), None,
          "composed when its pinned inputs are present; a stack that lacks one names the gap at start"),
    Piece("verifier", "OUT-06, C2", ((CORE + "compose_verifier.go", "func completeVerifierSeam"), ("services/core/outcome/effectverify/decide.go", "func ")), None,
          "composed from its required settings; the stack must give them"),
    Piece("gwsyn target", "ENV-23, ENV-24, V", (("services/core/adapters/gwsyn/gwsyn.go", "func New"), ("services/core/adapters/gwsyn/binding.json", "gwsyn.cap.place_hold"),
                                               ("synthetic/mock_ledger/README.md", "POST /v1/apply"), ("synthetic/mock_ledger/README.md", "GET /truth/v1/state")), None,
          "the native connector over the mock ledger and the mock customer; the soak reads the ledger's bench listener"),
    Piece("pack loader", "TRU-19, C1", ((CORE + "compose_packset_load.go", "type dirPackLoader"), ("packs/benchmark/gwsyn/manifest.v1.json", "gwsyn")), None,
          "loads <NOEMA_PACK_SET_ROOT>/gwsyn@1 per pack; a stack must mount gwsyn@1 there"),
    Piece("tenant pack set", "TRU-19, EL", (("benchmark/governed/bench_tenant.py", "def check_bindings"), ("benchmark/governed/bench_tenant.v1.json", "ten_gwsynbench")), "soak_bindings",
          "benchmark/governed/soak_overlay.yml binds ten_gwsynbench to gwsyn@1 alone and `make bench-soak` runs soak_bindings (check_bindings) first; text-wired only, no stack has run it; the overlay is outside deploy/ because A964 bars any deployment file from naming the bench pack"),
    Piece("qualification record", "BEN-38, B", (("benchmark/connector_kit/qualify_gw1.py", "gwsyn"),), None,
          "qualify_gw1 measures the fin and acct packs' writes; gwsyn's capabilities carry no adapter_binding in the pack (the binding is the native connector's), so the kit cannot name them and no tier record exists for them. "
          "Without one the tier gate refuses to dispatch. Not built here: a wrong tier lookup would be a safety fault (AGENTS 14, a write through a connector with no qualification record)"),
    Piece("soak entry", "BEN-36, B", (("benchmark/governed/soak.py", "def main"), ("benchmark/governed/proposals.py", "class ProposalDriver"), ("benchmark/agent_requests/driver.py", "class StructuredRequestDriver")), "benchmark.governed.soak",
          "`make bench-soak` and the dispatch-only bench-soak.yml run it with --truth-url and a file credential; text-wired only. Writes go as structured agent requests through the proposal route, no model (A2324). Gaps: the per-principal session tokens (SOAK_SESSION_DIR), the agent key in the tenant's key list and the synthetic clock span are not made by it; the writes' finality, envelope and confirmed absence are drawn but not applied to the target; a proposal that waits for a principal's confirmation counts as not completed"),
)


def _holds(root: Path, path: str, text: str) -> bool:
    file = root / path
    try:
        return file.is_file() and text in file.read_text(encoding="utf-8", errors="replace")
    except OSError:
        return False


def _named_in_wiring(root: Path, text: str) -> bool:
    for place in WIRING_PLACES:
        base = root / place
        files = [base] if base.is_file() else [p for p in base.rglob("*") if p.is_file() and p.suffix in {".yml", ".yaml", ".sh", ".json", ".mk", ""}] if base.is_dir() else []
        for file in files:
            try:
                if text in file.read_text(encoding="utf-8", errors="replace"):
                    return True
            except OSError:
                continue
    return False


def probe(root: Path = ROOT) -> list[Json]:
    out: list[Json] = []
    for piece in PIECES:
        missing = [path for path, text in piece.evidence if not _holds(root, path, text)]
        in_tree = not missing
        wired = in_tree and (piece.wired_by is None or _named_in_wiring(root, piece.wired_by))  # None: the core composes it, nothing in a deploy file to name
        out.append({"name": piece.name, "owner": piece.owner, "in_tree": in_tree, "missing_files": missing, "wired": wired, "gap": piece.gap})
    return out


def render(result: list[Json]) -> str:
    lines = ["Soak pieces, read from the tree (IN_TREE: the files hold what the piece names; WIRED: a deploy, workflow or Makefile file runs it)."]
    for p in result:
        state = "IN_TREE" if p["in_tree"] else "NOT IN TREE"
        wire = "" if p["wired"] else "; NOT WIRED"
        lines.append(f"  - {p['name']} ({p['owner']}): {state}{wire}. {p['gap']}" + (f" Missing: {', '.join(p['missing_files'])}." if p["missing_files"] else ""))
    return "\n".join(lines) + "\n"


def exit_code(result: list[Json]) -> int:
    """0 only when every piece is in the tree and wired; a piece in the tree and not wired is 3, never a pass."""
    return 0 if result and all(p["in_tree"] and p["wired"] for p in result) else 3


def main(argv: list[str]) -> int:
    result = probe()
    sys.stdout.write(render(result))
    return exit_code(result)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
