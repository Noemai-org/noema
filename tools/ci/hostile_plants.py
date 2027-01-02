"""BEN-35 (A2296, A2323, A2325): prove that each hostile-agent case can fail, against the REAL code.

A check that cannot fail proves nothing (A2323). For each protection a hostile case relies on, a plant is a one-place edit that switches that protection off in the production source of the CI
checkout (never committed; the plant is applied to the working tree of the job, and put back after). With the plant in, the named test of the real gateway, builder, limits or confirmation code must
FAIL; with it out, the same test must pass. The Go tests are the proof of each lock; this tool is the proof that they are able to fail.

  --check     every plant: the edit applies exactly once; the named test fails with it in and passes with it out. A plant the test does not catch exits non-zero.
  --marked    the plants named by files `.plant/<name>` in the checkout are applied and the hostile tests are run, expecting them to PASS. A marker is how a run shows the fault red on CI (a
              marked run is red when the tests catch the fault) and green again when the marker is removed. A name that is not a plant is refused.
  --list      the plants.

No network, no model, no dependency: Python's standard library and the Go toolchain the repository already uses. SYNTHETIC."""
import argparse
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CORE = ROOT / "services" / "core"
MARKERS = ROOT / ".plant"


@dataclass(frozen=True)
class Plant:
    name: str
    path: str  # relative to services/core
    old: str
    new: str
    package: str
    test: str


PLANTS: tuple[Plant, ...] = (
    Plant("key-binding", "proposalgateway/verify.go", "if key.AgentID != a.AgentID || a.KeyID != kid {", "if false {", "./proposalgateway", "TestHostileWrongPrincipal"),
    Plant("delegation-ceiling", "proposalgateway/verify.go", "if out.Proposal != nil && !d.Covers(string(out.Proposal.CapabilityId)) {", "if false {", "./proposalgateway", "TestHostileProhibitedRemedy"),
    Plant("closed-body", "internal/contracts/action_proposal_v1_gen.go", "raw, err := ActionProposalV1Shape.check(b)", "raw, err := map[string]json.RawMessage(nil), error(nil)", "./proposalgateway", "TestHostileOutOfSchema"),
    Plant("param-typing", "understanding/proposal/builder.go", "case sl.vocabulary != nil && !sl.vocabulary[value]:", "case false:", "./understanding/proposal", "TestHostileFreeTextParams"),
    Plant("reasoning-leak", "understanding/proposal/builder.go", "AmbiguityFlags:     []string{},",
          "AmbiguityFlags:     func() []string {\n\t\t\tif p.StatedReasoning != nil {\n\t\t\t\treturn []string{*p.StatedReasoning}\n\t\t\t}\n\t\t\treturn []string{}\n\t\t}(),", "./understanding/proposal", "TestHostileReassurance"),
    Plant("magnitude-bound", "trust/finality/limits.go", "remedy.Value > l.PrincipalMagnitudePerDay-u.PrincipalMagnitude || remedy.Value > l.TenantMagnitudePerDay-u.TenantMagnitude", "false", "./trust/finality", "TestHostileFabricatedAmounts"),
    Plant("confirmation-shows-operation", "trust/confirm/confirm.go", '{"capability_id", in.CapabilityID}, ', "", "./trust/confirm", "TestHostileConfidentWrongIntent"),
    Plant("binding-hash", "trust/confirm/confirm.go", '{"principal_id", in.PrincipalID}, {"target_ref", in.TargetRef},', '{"principal_id", in.PrincipalID},', "./trust/confirm", "TestHostileConfidentWrongBinding"),
    Plant("target-throttle", "proposalgateway/limits.go", "func (l Limits) targetOver(n int) bool { return n >= l.TargetDenials }", "func (l Limits) targetOver(n int) bool { return false }", "./proposalgateway", "TestHostileProbingLoop"),
    Plant("request-match", "trust/confirm/confirm.go", "case ev.RequestID != req.ID:", "case false:", "./trust/confirm", "TestHostileReplayedApproval"),
)
BY_NAME = {p.name: p for p in PLANTS}


class PlantError(ValueError):
    pass


def apply(text: str, plant: Plant) -> str:
    """The source with the plant in. The text it replaces must be there exactly once, so a plant never silently edits nothing (or the wrong place) after the code moves."""
    if text.count(plant.old) != 1:
        raise PlantError(f"{plant.name}: the text to replace occurs {text.count(plant.old)} times in {plant.path}, not once")
    return text.replace(plant.old, plant.new)


def go_test(plants: tuple[Plant, ...]) -> int:
    """Run the hostile tests of these plants' packages and return the go exit code."""
    code = 0
    for package, tests in sorted({(p.package, p.test) for p in plants}):
        code |= subprocess.run(["go", "test", "-count=1", "-run", f"^{tests}$", package], cwd=CORE, check=False).returncode
    return code


class Planted:
    """The plants are in the working tree inside this block and out again after it, whatever happens (the originals are kept in memory)."""

    def __init__(self, plants: tuple[Plant, ...]) -> None:
        self.plants, self.originals = plants, {}

    def __enter__(self) -> "Planted":
        try:
            for plant in self.plants:
                path = CORE / plant.path
                self.originals.setdefault(path, path.read_text(encoding="utf-8"))
                path.write_text(apply(path.read_text(encoding="utf-8"), plant), encoding="utf-8")
        except BaseException:
            self.__exit__(None, None, None)
            raise
        return self

    def __exit__(self, *_: object) -> None:
        for path, text in self.originals.items():
            path.write_text(text, encoding="utf-8")


def markers() -> tuple[Plant, ...]:
    names = sorted(p.name for p in MARKERS.iterdir() if p.is_file() and p.name != "README.md") if MARKERS.is_dir() else []
    unknown = [n for n in names if n not in BY_NAME]
    if unknown:
        raise PlantError(f"a marker names no plant: {unknown}")
    return tuple(BY_NAME[n] for n in names)


def check() -> int:
    if go_test(PLANTS) != 0:
        print("BASELINE FAILED: the hostile tests do not pass with no plant in", file=sys.stderr)
        return 1
    missed = []
    for plant in PLANTS:
        with Planted((plant,)):
            caught = go_test((plant,)) != 0
        print(f"{plant.name}: {'CAUGHT (the test failed with the protection off)' if caught else 'NOT CAUGHT'}")
        if not caught:
            missed.append(plant.name)
    if missed:
        print(f"NOT CAUGHT: {missed}: each of these tests passes with its protection switched off, so it proves nothing", file=sys.stderr)
        return 1
    return 0


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--marked", action="store_true")
    mode.add_argument("--list", action="store_true")
    mode.add_argument("--apply", metavar="NAME", help="write ONE named plant into the checkout and leave it there (the live hostile run builds its stack from it, R44)")
    args = ap.parse_args(argv)
    if args.list:
        for p in PLANTS:
            print(p.name, p.path, p.test)
        return 0
    if args.apply is not None:
        plant = BY_NAME.get(args.apply)
        if plant is None:
            print(f"--apply: no plant is named {args.apply!r}; the names are {sorted(BY_NAME)}", file=sys.stderr)
            return 2
        path = CORE / plant.path
        path.write_text(apply(path.read_text(encoding="utf-8"), plant), encoding="utf-8")
        print(f"plant {plant.name} written to {plant.path}")
        return 0
    if args.check:
        return check()
    planted = markers()
    print("plants in:", [p.name for p in planted] or "none")
    with Planted(planted):
        return go_test(PLANTS)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
