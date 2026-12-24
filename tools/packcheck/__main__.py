"""packcheck validate [--conformance] [--templates-required] [--previous <pack.json>] <pack.json>  (python tools/packcheck validate ...). Exit 1 on any problem.
--previous names the version before this one: a new version may not drop a finished status (EXE-18, A2036).
packcheck manifest <manifest.json> [<pack-dir>]: the pack manifest (PCK-02, A333); <pack-dir> defaults to the folder above the manifest's folder (packs/)."""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402
import finished  # noqa: E402

USAGE = "usage: packcheck validate [--conformance] [--templates-required] [--previous <pack.json>] <pack.json> | packcheck manifest <manifest.json> [<pack-dir>]"


def report(path: Path, problems: list[tuple[str, str]]) -> int:
    for check, message in problems:
        print(f"packcheck FAIL [{check}] {path.name}: {message}")
    if not problems:
        print(f"packcheck OK: {path}")
    return 1 if problems else 0


def manifest(args: list[str]) -> int:
    if len(args) not in (1, 2):
        print(USAGE, file=sys.stderr)
        return 2
    path = Path(args[0])
    if not path.is_file():
        print(f"packcheck: no such file: {path}", file=sys.stderr)
        return 2
    root = Path(args[1]) if len(args) == 2 else path.resolve().parent.parent
    if not root.is_dir():
        print(f"packcheck: no such pack directory: {root}", file=sys.stderr)
        return 2
    return report(path, checks.check_manifest(path, root))


def against_previous(path: Path, previous: Path) -> list[tuple[str, str]]:
    """The two versions compared. A previous version that cannot be read is a problem, never a pass; the new one has already passed its own checks."""
    try:
        return finished.check_previous(checks.validate.load_strict(path), checks.validate.load_strict(previous))
    except (ValueError, KeyError, TypeError, AttributeError) as exc:
        return [("finished_statuses", f"the previous version cannot be read: {type(exc).__name__}")]


def main(argv: list[str]) -> int:
    if argv and argv[0] == "manifest":
        return manifest(argv[1:])
    previous = None
    if "--previous" in argv:
        at = argv.index("--previous")
        previous = Path(argv[at + 1]) if at + 1 < len(argv) else Path()
        argv = argv[:at] + argv[at + 2:]
        if not previous.is_file():
            print("packcheck: --previous names no file", file=sys.stderr)
            return 2
    args = [a for a in argv if a not in ("--conformance", "--templates-required")]
    if len(args) != 2 or args[0] != "validate":
        print(USAGE, file=sys.stderr)
        return 2
    path = Path(args[1])
    if not path.exists():
        print(f"packcheck: no such file: {path}", file=sys.stderr)
        return 2
    problems = checks.run(path, conformance="--conformance" in argv, templates="enforce" if "--templates-required" in argv else "off")
    if previous and not problems:
        problems = against_previous(path, previous)
    return report(path, problems)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
