"""SEC-07 (REQ-SEC-003, AGENT-14; Founder order of 31 Dec 2026): every place the Go toolchain is pinned says the same thing. Written first and seen failing."""
import tempfile
import unittest
from pathlib import Path

from tools.ci import check_go_pins as script

DIGEST = "sha256:" + "a" * 64
OTHER = "sha256:" + "b" * 64


def tree(files: dict[str, str]) -> Path:
    root = Path(tempfile.mkdtemp())
    for name, text in files.items():
        (root / name).parent.mkdir(parents=True, exist_ok=True)
        (root / name).write_text(text, encoding="utf-8")
    return root


def gomod(go: str = "1.26.0", toolchain: str = "go1.26.12") -> str:
    return f"module example.invalid/m\n\ngo {go}\n\ntoolchain {toolchain}\n"


def dockerfile(version: str = "1.26.12", digest: str = DIGEST, alpine: str = "alpine3.24") -> str:
    return f"FROM golang:{version}-{alpine}@{digest} AS build\nFROM gcr.io/distroless/static-debian12:nonroot@{DIGEST}\n"


GOOD = {"a/go.mod": gomod(), "b/go.mod": gomod(), "a/Dockerfile": dockerfile(), "b/Dockerfile": dockerfile()}


class GoPins(unittest.TestCase):
    def test_files_that_agree_pass(self) -> None:
        self.assertEqual(script.problems(tree(GOOD)), [])

    def test_two_go_directives_that_differ_are_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/go.mod": gomod(go="1.25.0")})))

    def test_two_toolchain_lines_that_differ_are_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/go.mod": gomod(toolchain="go1.26.11")})))

    def test_two_image_tags_that_differ_are_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/Dockerfile": dockerfile(version="1.26.11")})))

    def test_two_digests_that_differ_are_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/Dockerfile": dockerfile(digest=OTHER)})))

    def test_an_image_with_no_digest_is_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/Dockerfile": "FROM golang:1.26.12-alpine3.24 AS build\n"})))

    def test_an_image_version_that_is_not_the_toolchain_is_refused(self) -> None:
        self.assertTrue(script.problems(tree({"a/go.mod": gomod(), "a/Dockerfile": dockerfile(version="1.26.11")})))

    def test_a_module_with_no_toolchain_line_is_refused(self) -> None:
        self.assertTrue(script.problems(tree({**GOOD, "b/go.mod": "module m\n\ngo 1.26.0\n"})))

    def test_a_tree_that_pins_nothing_is_refused_not_passed(self) -> None:
        self.assertTrue(script.problems(tree({"README.md": "x"})))

    def test_a_vendored_or_node_modules_copy_is_not_read(self) -> None:
        self.assertEqual(script.problems(tree({**GOOD, "node_modules/x/go.mod": gomod(go="1.20")})), [])

    def test_this_repository_pins_one_toolchain(self) -> None:
        self.assertEqual(script.problems(Path(__file__).resolve().parents[2]), [])


if __name__ == "__main__":
    unittest.main()
