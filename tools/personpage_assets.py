#!/usr/bin/env python3
"""Copies the shared layer's files into the person origin's embedded assets (PGE-02, REQ-UI-003; design v3.3 11A, 11B).

The person origin's pages are server-rendered in Go, so they cannot import ui/shared. They use its ONE tokens file, its parts stylesheet, its four logo files and the person copy files by copy, never by
redrawing or rewriting: this script is the only way the copies are made, and `--check` (run by a Go test and by hand) fails if a copy differs from its source. Standard library only.
"""
import pathlib
import shutil
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
DEST = ROOT / "services/core/personpage/assets/data"
FILES = {
    "tokens.css": "ui/shared/src/tokens.css",
    "parts.css": "ui/shared/src/parts.css",
    "person.copy.en.json": "ui/person/copy.en.json",
    "connect.copy.en.json": "ui/person/connect.copy.en.json",
}
for logo in ("decurrent-logo.svg", "decurrent-logo-reversed.svg", "decurrent-mark.svg", "decurrent-mark-reversed.svg"):
    FILES["logo/" + logo] = "ui/shared/assets/logo/" + logo


def main(argv):
    check = "--check" in argv
    bad = []
    for dest, src in sorted(FILES.items()):
        s, d = ROOT / src, DEST / dest
        if not s.is_file():
            bad.append(f"missing source {src}")
        elif check:
            if not d.is_file() or d.read_bytes() != s.read_bytes():
                bad.append(f"{dest} differs from {src}")
        else:
            d.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(s, d)
    for b in bad:
        print("personpage-assets:", b)
    if not bad:
        print("personpage-assets: ok")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
