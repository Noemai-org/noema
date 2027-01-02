"""INV-22, REQ-AGT-004 (A2381): the oracle and the held-out set are unreachable by symlink or by mount. SYNTHETIC trees only; no oracle or held-out file is opened."""
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools" / "ci"))
import check_oracle_unreachable as chk  # noqa: E402


class Symlinks(unittest.TestCase):
    def tree(self, files: dict[str, str], links: dict[str, str]) -> Path:
        d = Path(tempfile.mkdtemp())
        self.addCleanup(lambda: subprocess.run(["rm", "-rf", str(d)], check=False))
        for name, body in files.items():
            (d / name).parent.mkdir(parents=True, exist_ok=True)
            (d / name).write_text(body, encoding="utf-8")
        for name, target in links.items():
            (d / name).parent.mkdir(parents=True, exist_ok=True)
            os.symlink(target, d / name)
        return d

    def test_a_link_into_a_protected_root_is_found_even_through_dots(self) -> None:
        d = self.tree({"benchmark/hidden/x.txt": "x"}, {"tools/ok.txt": "../benchmark/hidden/x.txt", "a/b/c": "../../benchmark/./hidden/../hidden/x.txt"})
        self.assertEqual(sorted(v.path for v in chk.symlink_violations(d)), ["a/b/c", "tools/ok.txt"])

    def test_a_chain_of_links_through_a_harmless_alias_is_found(self) -> None:  # SR on noema#2135: alias -> benchmark, probe -> alias/hidden/x
        d = self.tree({"benchmark/hidden/x.txt": "x"}, {"alias": "benchmark", "tools/probe": "../alias/hidden/x.txt"})
        self.assertIn("tools/probe", [v.path for v in chk.symlink_violations(d)])

    def test_a_chain_of_two_aliases_and_a_link_named_inside_a_linked_directory_are_found(self) -> None:
        d = self.tree({"benchmark/hidden/x.txt": "x"}, {"a1": "benchmark", "a2": "a1", "z/probe": "../a2/hidden"})
        self.assertIn("z/probe", [v.path for v in chk.symlink_violations(d)])

    def test_a_link_to_the_parent_of_a_protected_root_is_not_itself_a_violation_but_the_chain_through_it_is(self) -> None:
        d = self.tree({"benchmark/other.txt": "x", "benchmark/hidden/x.txt": "x"}, {"alias": "benchmark"})
        self.assertEqual([v.path for v in chk.symlink_violations(d)], [])

    def test_a_link_to_a_harmless_file_or_a_broken_one_is_not_a_violation_of_this_rule(self) -> None:
        d = self.tree({"docs/a.md": "a"}, {"docs/b.md": "a.md"})
        self.assertEqual(chk.symlink_violations(d), [])

    def test_a_link_that_leaves_the_tree_is_a_violation(self) -> None:
        d = self.tree({}, {"x": "../../../etc/passwd"})
        self.assertEqual([v.path for v in chk.symlink_violations(d)], ["x"])

    def test_any_link_inside_a_protected_root_is_a_violation(self) -> None:
        d = self.tree({"docs/a.md": "a"}, {"benchmark-heldout/l": "../docs/a.md"})
        self.assertEqual([v.path for v in chk.symlink_violations(d)], ["benchmark-heldout/l"])


class Mounts(unittest.TestCase):
    def test_short_and_long_binds_of_a_protected_path_are_found(self) -> None:
        doc = {"services": {"a": {"volumes": ["../../benchmark-heldout:/data:ro", {"type": "bind", "source": "./benchmark/hidden/sub", "target": "/h"}]}}}
        self.assertEqual(len(chk.mount_violations("deploy/compose/x.yml", doc)), 2)

    def test_a_variable_prefix_does_not_hide_it(self) -> None:
        doc = {"services": {"a": {"volumes": ["${ROOT:?}/benchmark/hidden:/h"]}}}
        self.assertEqual(len(chk.mount_violations("deploy/compose/x.yml", doc)), 1)

    def test_the_whole_bench_output_is_only_for_the_named_oracle_side_services(self) -> None:
        doc = {"services": {"runner": {"volumes": ["${NOEMA_BENCH_OUT:?x}:/bench-out"]}, "core": {"volumes": ["${NOEMA_BENCH_OUT:?x}:/bench-out"]}}}
        got = chk.mount_violations("deploy/compose/bench-stack.yml", doc, whole_out_allowed={("deploy/compose/bench-stack.yml", "runner")})
        self.assertEqual([v.path for v in got], ["deploy/compose/bench-stack.yml:core"])

    def test_a_subdirectory_of_the_output_is_not_the_whole_output(self) -> None:
        doc = {"services": {"model": {"volumes": ["${NOEMA_BENCH_OUT:?x}/cost:/bench-out/cost"]}}}
        self.assertEqual(chk.mount_violations("deploy/compose/bench-model.yml", doc), [])

    def test_unrelated_and_named_volumes_are_fine(self) -> None:
        doc = {"services": {"a": {"volumes": ["data:/var/lib", "./conf:/etc/conf:ro"]}}, "volumes": {"data": {}}}
        self.assertEqual(chk.mount_violations("deploy/compose/x.yml", doc), [])


class RepositoryRootAndParents(unittest.TestCase):
    """R40 (2 Jan 2027; noema#2135 findings; INV-22): no service mounts the repository root, and one that mounts a parent of a protected root empties it with a tmpfs. SYNTHETIC."""

    def tree(self) -> Path:
        return Path(tempfile.mkdtemp())

    def test_a_bind_of_the_repository_root_is_a_violation_for_any_service(self) -> None:
        for src in ("../..", "../../.", "${PWD}"):
            doc = {"services": {"a": {"volumes": [f"{src}:/repo:ro"]}}}
            got = chk.mount_violations("deploy/compose/x.yml", doc, tree=self.tree())
            self.assertEqual([v.path for v in got], ["deploy/compose/x.yml:a"], src)

    def test_one_level_above_the_tree_and_the_dot_of_a_root_file_are_violations_too(self) -> None:
        tree = self.tree()
        self.assertEqual(len(chk.mount_violations("deploy/compose/services/x.yml", {"services": {"a": {"volumes": ["../../..:/r:ro"]}}}, tree=tree)), 1)
        self.assertEqual(len(chk.mount_violations("docker-compose.yml", {"services": {"a": {"volumes": [".:/r:ro"]}}}, tree=tree)), 1)

    def test_a_parent_of_a_protected_root_needs_a_tmpfs_over_it(self) -> None:
        tree = self.tree()
        bare = {"services": {"a": {"volumes": ["../../../benchmark:/repo/benchmark:ro"]}}}
        self.assertEqual(len(chk.mount_violations("deploy/compose/services/x.yml", bare, tree=tree)), 1)
        covered = {"services": {"a": {"volumes": ["../../../benchmark:/repo/benchmark:ro"], "tmpfs": ["/tmp", "/repo/benchmark/hidden"]}}}
        self.assertEqual(chk.mount_violations("deploy/compose/services/x.yml", covered, tree=tree), [])
        wrong = {"services": {"a": {"volumes": ["../../../benchmark:/repo/benchmark:ro"], "tmpfs": ["/repo/benchmark/other"]}}}
        self.assertEqual(len(chk.mount_violations("deploy/compose/services/x.yml", wrong, tree=tree)), 1)

    def test_a_directory_that_is_not_a_parent_of_a_protected_root_is_fine(self) -> None:
        doc = {"services": {"a": {"volumes": ["../../../packs:/repo/packs:ro", "../../../contracts/schemas:/s:ro", "../../benchmark/connector_kit:/k:ro"]}}}
        self.assertEqual(chk.mount_violations("deploy/compose/x.yml", doc, tree=self.tree()), [])

    def test_only_the_runner_may_mount_the_whole_output(self) -> None:
        self.assertEqual(chk.WHOLE_OUT_ALLOWED, {("deploy/compose/bench-stack.yml", "bench-runner")})


class WorkflowDockerRun(unittest.TestCase):
    """R40: a `docker run` in a workflow that mounts the repository root read-only has an empty directory over benchmark/hidden, or mounts only a subdirectory (INV-22). SYNTHETIC."""

    def test_a_root_mount_with_no_tmpfs_is_a_violation_and_a_covered_or_narrow_one_is_not(self) -> None:
        bare = '        run: |\n          docker run --rm -v "$PWD:/repo:ro" -w /repo img sh -c x\n'
        covered = '        run: |\n          docker run --rm --tmpfs /repo/benchmark/hidden:ro -v "$PWD:/repo:ro" -w /repo img sh -c x\n'
        narrow = '        run: |\n          docker run --rm -v "$PWD/deploy:/repo/deploy:ro" -w /repo img sh -c x\n'
        self.assertEqual(len(chk.workflow_violations(".github/workflows/x.yml", bare)), 1)
        self.assertEqual(chk.workflow_violations(".github/workflows/x.yml", covered), [])
        self.assertEqual(chk.workflow_violations(".github/workflows/x.yml", narrow), [])

    def test_a_continued_command_is_read_as_one(self) -> None:
        text = '          docker run --rm --user postgres \\\n            --tmpfs /repo/benchmark/hidden:ro -v "$PWD:/repo:ro" img\n'
        self.assertEqual(chk.workflow_violations(".github/workflows/x.yml", text), [])


class Repository(unittest.TestCase):
    def test_the_repository_passes(self) -> None:
        done = subprocess.run([sys.executable, "-I", str(ROOT / "tools/ci/check_oracle_unreachable.py")], cwd=ROOT, capture_output=True, check=False)
        self.assertEqual((done.returncode, done.stdout.decode() + done.stderr.decode()), (0, "oracle-unreachable OK: no link reaches a protected root and no mount names one\n"))


if __name__ == "__main__":
    unittest.main()
