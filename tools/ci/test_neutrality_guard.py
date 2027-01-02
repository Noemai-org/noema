"""The neutrality guards test behaviour, not word lists (PCK-07; REQ-TST-011; INV-14; A850, A860). Each test builds a small tree with a synthetic pack and a synthetic core and shows what the guard
does with it. The vocabulary is read from the packs of the tree under test (nothing is typed into the guard), so a pack with other names is guarded the same way.
Usage: python3 -I tools/ci/test_neutrality_guard.py"""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import neutrality_guard as ng  # noqa: E402

PACK = {"pack_id": "zed", "capabilities": [{"capability_id": "zed.cap.rewind_widget"}, {"capability_id": "zed.cap.hold_widget"}, {"capability_id": "zed.cap.touch_widget"}], "intent_nodes": [{"node_id": "zed.widgets.inspect"}]}
CONFIG = {"blocking": False, "go_roots": ["services/core"], "py_roots": ["services/model"], "schema_roots": ["contracts/schemas"], "sql_roots": ["services/core/migrations"],
          "l3_layer": ["services/core/adapters"], "l3_may_be_imported_from": ["services/core/cmd", "services/core/adapters"]}


def tree(files: dict[str, str]) -> Path:
    root = Path(tempfile.mkdtemp())
    for rel, text in {"packs/zed/pack.json": json.dumps(PACK), **files}.items():
        p = root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")
    return root


def kinds(root: Path) -> list[str]:
    return sorted(f.kind for f in ng.scan(root, CONFIG))


class Vocabulary(unittest.TestCase):
    def test_it_is_read_from_the_packs_and_nowhere_else(self) -> None:
        v = ng.vocabulary(tree({}))
        self.assertEqual(v.ids, {"zed.cap.rewind_widget", "zed.cap.hold_widget", "zed.cap.touch_widget", "zed.widgets.inspect"})
        self.assertEqual(v.pack_ids, {"zed"})
        self.assertNotIn("zed.cap.schema_only", ng.vocabulary(tree({"packs/schemas/s.json": json.dumps({"x": "zed.cap.schema_only"}), "packs/tests/t.json": json.dumps({"x": "zed.cap.test_only"})})).ids)
        self.assertEqual(ng.vocabulary(tree({"packs/zed/pack.json": json.dumps({"pack_id": "yet", "capabilities": [{"capability_id": "yet.cap.go"}]})})).pack_ids, {"yet"})


class Guards(unittest.TestCase):
    def test_a_neutral_tree_has_no_finding(self) -> None:
        self.assertEqual(kinds(tree({"services/core/x/x.go": 'package x\n\nfunc F(id string) string { return id }\n', "services/model/m.py": "def f(x):\n    return x\n"})), [])

    def test_a_pack_id_or_a_pack_identifier_in_code_is_reported(self) -> None:
        self.assertEqual(kinds(tree({"services/core/x/x.go": 'package x\n\nvar c = "zed.cap.rewind_widget"\n'})), ["pack_id_literal"])
        self.assertEqual(kinds(tree({"services/model/m.py": 'PACK = "zed"\n'})), ["pack_id_literal"])
        self.assertEqual(kinds(tree({"services/core/x/x.go": 'package x\n\nvar c = "zed"\n'})), ["pack_id_literal"])

    def test_a_set_of_pack_identifiers_is_a_classification_set_not_three_literals(self) -> None:
        go = 'package x\n\nvar s = map[string]bool{\n\t"zed.cap.rewind_widget": true,\n\t"zed.cap.hold_widget": true,\n\t"zed.cap.touch_widget": true,\n}\n'
        self.assertEqual(kinds(tree({"services/core/x/x.go": go})), ["classification_set"])
        py = 'S = {\n    "zed.cap.rewind_widget",\n    "zed.cap.hold_widget",\n    "zed.cap.touch_widget",\n}\n'
        self.assertEqual(kinds(tree({"services/model/m.py": py})), ["classification_set"])

    def test_a_domain_enum_in_a_contract_or_a_migration_is_reported(self) -> None:
        schema = json.dumps({"type": "string", "enum": ["zed.cap.rewind_widget", "zed.cap.hold_widget"]})
        self.assertEqual(kinds(tree({"contracts/schemas/a.v1.json": schema})), ["domain_enum"])
        self.assertEqual(kinds(tree({"services/core/migrations/0001_x.sql": "ALTER TABLE t ADD CHECK (capability IN ('zed.cap.rewind_widget', 'zed.cap.hold_widget'));\n"})), ["domain_enum"])
        self.assertEqual(kinds(tree({"services/core/migrations/0001_y.sql": "ALTER TABLE t ADD CHECK (capability IN ('zed.cap.rewind_widget', 'other'));\n"})), [])

    def test_comments_tests_generated_files_and_test_data_are_not_code(self) -> None:
        files = {"services/core/x/x.go": 'package x\n\n// the old name was "zed.cap.rewind_widget"\nfunc F() {}\n', "services/core/x/x_test.go": 'package x\n\nvar c = "zed.cap.rewind_widget"\n',
                 "services/core/x/testdata/t.go": 'package x\n\nvar c = "zed"\n', "services/core/x/y_gen.go": 'package x\n\nvar c = "zed"\n', "services/model/tests/test_m.py": 'PACK = "zed"\n', "services/model/test_n.py": 'PACK = "zed"\n',
                 "services/model/m.py": '"""zed.cap.rewind_widget"""\n\n\ndef f():\n    """zed"""\n\n\n# zed\n'}
        self.assertEqual(kinds(tree(files)), [])

    def test_the_connector_layer_is_imported_only_from_the_composition_and_itself(self) -> None:
        imp = 'package x\n\nimport "github.com/Noemai-org/noema/services/core/adapters/zedledger"\n\nvar _ = zedledger.X\n'
        self.assertEqual(kinds(tree({"services/core/trust/t.go": imp})), ["forbidden_import"])
        self.assertEqual(kinds(tree({"services/core/cmd/core/main.go": imp, "services/core/adapters/other/o.go": imp})), [])
        self.assertEqual(kinds(tree({"services/core/trust/t_test.go": imp})), [])

    def test_a_package_may_import_the_connector_layer_by_its_named_import_path_and_no_other(self) -> None:
        """A1225 (A949): `exempt_imports` {package, import, reason} removes the forbidden_import of that package's own files for that one import path. Another import or another package is still a finding."""
        one = 'package x\n\nimport "github.com/Noemai-org/noema/services/core/adapters/zedledger"\n\nvar _ = zedledger.X\n'
        two = 'package x\n\nimport (\n\t"github.com/Noemai-org/noema/services/core/adapters/zedledger"\n\t"github.com/Noemai-org/noema/services/core/adapters/other"\n)\n\nvar _, _ = zedledger.X, other.Y\n'
        entry = {"package": "services/core/evidence/src", "import": "github.com/Noemai-org/noema/services/core/adapters/zedledger", "reason": "A949: the evidence package may import adapters"}
        cfg = {**CONFIG, "exempt_imports": [entry]}

        def found(files: dict[str, str]) -> list[str]:
            return sorted(f.kind for f in ng.scan(tree(files), cfg))

        self.assertEqual(found({"services/core/evidence/src/s.go": one}), [])
        self.assertEqual(found({"services/core/evidence/src/s.go": two}), ["forbidden_import"])
        self.assertEqual(found({"services/core/evidence/other/s.go": one}), ["forbidden_import"])
        self.assertEqual(found({"services/core/evidence/srcx/s.go": one}), ["forbidden_import"])
        self.assertEqual(ng.exemption_problems(tree({"services/core/evidence/src/s.go": one}), cfg), [])
        self.assertNotEqual(ng.exemption_problems(tree({}), cfg), [], "an entry whose package no longer imports that path is stale")
        self.assertNotEqual(ng.exemption_problems(tree({"services/core/evidence/src/s.go": one}), {**CONFIG, "exempt_imports": [{**entry, "reason": " "}]}), [])

    def test_a_pack_holds_data_only(self) -> None:
        self.assertEqual(kinds(tree({"packs/zed/hook.py": "print('x')\n"})), ["pack_code"])
        self.assertEqual(kinds(tree({"packs/zed/run.sh": "echo\n"})), ["pack_code"])
        self.assertEqual(kinds(tree({"packs/tests/test_zed.py": "x = 1\n", "packs/zed/notes.md": "# n\n", "packs/zed/b.json": "{}"})), [])

    def test_it_does_not_keep_a_word_list(self) -> None:
        source = (Path(__file__).resolve().parent / "neutrality_guard.py").read_text(encoding="utf-8")
        for word in ("fin.cap", "acct.cap", "tel.cap", "reverse_failed_debit", "refund", "dispute", "ledger", "payments"):
            self.assertNotIn(word, source, f"the guard names `{word}` itself")


class Mode(unittest.TestCase):
    # A877: blocking is a switch, not a date.
    def test_blocking_is_a_switch_and_no_date_turns_it_on(self) -> None:
        self.assertEqual(ng.mode({**CONFIG, "blocking": False}), "report-only")
        self.assertEqual(ng.mode({**CONFIG, "blocking": True}), "blocking")
        for bad in ({}, {"blocking": "true"}, {"blocking": 1}, {"blocking": None}):
            with self.assertRaises(ValueError):
                ng.mode({k: v for k, v in CONFIG.items() if k != "blocking"} | bad)

    def test_the_committed_guard_is_blocking_as_a_ratchet_from_a1051(self) -> None:
        # A1051 replaces "report-only until the last fix flips it": the guard is blocking now, and the committed baseline holds every current hit.
        config = json.loads((Path(__file__).resolve().parent / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertIs(config["blocking"], True)
        self.assertNotIn("blocking_from", config)
        self.assertTrue((Path(__file__).resolve().parent / "neutrality_baseline.json").is_file())

    # N10 (PCK-07): the rotation drill names no pack; it loads a neutral fixture.
    def test_the_grant_drill_holds_no_pack_identifier(self) -> None:
        root = Path(__file__).resolve().parents[2]
        config = json.loads((root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertEqual([f for f in ng.scan(root, config) if f.path.startswith("services/core/cmd/grantdrill/")], [])

    def test_a_report_only_run_exits_zero_with_findings_and_a_blocking_run_does_not(self) -> None:
        def run(root: Path, blocking: bool) -> int:
            (root / "tools" / "ci").mkdir(parents=True, exist_ok=True)
            (root / "tools" / "ci" / "neutrality_guard.json").write_text(json.dumps({**CONFIG, "blocking": blocking}), encoding="utf-8")
            return ng.main(["--root", str(root)])

        root = tree({"services/core/x/x.go": 'package x\n\nvar c = "zed"\n'})
        self.assertEqual(run(root, False), 0)
        self.assertEqual(run(root, True), 1)
        self.assertEqual(run(tree({}), True), 0)


class FailClosed(unittest.TestCase):
    """A guard whose vocabulary comes from the packs must not pass when it could not read them."""

    def run_on(self, root: Path, blocking: bool) -> int:
        (root / "tools" / "ci").mkdir(parents=True, exist_ok=True)
        (root / "tools" / "ci" / "neutrality_guard.json").write_text(json.dumps({**CONFIG, "blocking": blocking}), encoding="utf-8")
        return ng.main(["--root", str(root)])

    def test_packs_that_cannot_be_read_fail_the_run_in_either_mode(self) -> None:
        code = {"services/core/x/x.go": 'package x; var c = "zed.cap.rewind_widget"'}
        no_packs = Path(tempfile.mkdtemp())
        broken = tree({**code, "packs/zed/more.json": "{not json"})
        latin = tree(code)
        (latin / "packs" / "zed" / "latin.json").write_bytes(bytes([34, 233, 34]))  # not UTF-8
        no_id = tree({"packs/zed/pack.json": json.dumps({"capabilities": []}), **code})
        only_schemas = Path(tempfile.mkdtemp())
        (only_schemas / "packs" / "schemas").mkdir(parents=True)
        for name, root in (("no packs folder", no_packs), ("only schemas", only_schemas), ("a pack file that is not JSON", broken), ("a pack file that is not UTF-8", latin), ("no pack names an id", no_id)):
            with self.assertRaises(ng.PacksUnreadable, msg=name):
                ng.scan(root, CONFIG)
            for blocking in (False, True):
                self.assertEqual(self.run_on(root, blocking), 1, f"{name} blocking={blocking}")


TERM_CONFIG = {**CONFIG, "terms": ["ledger", "debit", "credit", "fin.", "NGN", "beneficiary", "customer", "payment", "refund", "reversal", "settlement", "dispute", "loan"],
               "other_industry_terms": ["patient", "shipment"], "connector_roots": ["services/core/adapters"]}


def found(root: Path, config: dict = TERM_CONFIG) -> list[tuple[str, str]]:
    return sorted((f.kind, f.path) for f in ng.scan(root, config))


class Terms(unittest.TestCase):
    """A1051: the term rule reads comments too, in Go and Python, and in contracts and migrations; the connector directories are excluded by their rooted path."""

    def test_a_planted_term_fails_in_every_scanned_place(self) -> None:
        planted = {
            "go code": {"services/core/x/x.go": 'package x\n\nvar ledgerRows int\n'},
            "go comment": {"services/core/x/x.go": 'package x\n\n// refund the customer\nfunc F() {}\n'},
            "go block comment": {"services/core/x/x.go": 'package x\n\n/* a dispute */\nfunc F() {}\n'},
            "go string": {"services/core/x/x.go": 'package x\n\nvar c = "NGN"\n'},
            "python code": {"services/model/m.py": "payment = 1\n"},
            "python comment": {"services/model/m.py": "# a loan\nx = 1\n"},
            "python docstring": {"services/model/m.py": '"""the beneficiary"""\n'},
            "contract": {"contracts/schemas/a.v1.json": json.dumps({"description": "the settlement date"})},
            "migration": {"services/core/migrations/0001_a.sql": "-- debit side\nSELECT 1;\n"},
            "a pack-namespaced term": {"services/core/x/x.go": 'package x\n\n// see fin.cap.x\n'},
            "other industry": {"services/core/x/x.go": 'package x\n\n// the patient\n'},
            "a test file": {"services/core/x/x_test.go": 'package x\n\nvar a = "credit"\n'},
        }
        for name, files in planted.items():
            with self.subTest(name):
                self.assertIn("term", [k for k, _ in found(tree(files))])

    def test_a_neutral_tree_and_a_word_that_only_contains_a_term_are_clean(self) -> None:
        self.assertEqual(found(tree({"services/core/x/x.go": 'package x\n\n// the credential and the define of finite items\nvar a = 1\n', "services/model/m.py": "# subject and magnitude\nx = 1\n"})), [])

    def test_a_connector_directory_is_excluded_by_its_rooted_path_only(self) -> None:
        self.assertEqual(found(tree({"services/core/adapters/acme/a.go": 'package acme\n\n// a payment and a ledger\n'})), [])
        self.assertIn("term", [k for k, _ in found(tree({"services/core/adapters/fin.go": 'package adapters\n\n// a payment\n'}))])
        self.assertIn("term", [k for k, _ in found(tree({"services/core/trust/adapters/acme/a.go": 'package acme\n\n// a payment\n'}))])

    def test_a_locked_file_is_exempt_by_term_and_count_only_and_only_that_file(self) -> None:
        # A1204: a merged migration is exempt by file + term + count like a test file, not as a whole file.
        entry = {"path": "services/core/migrations/0001_a.sql", "term": "debit", "count": 1, "locked": "merged_migration", "reason": "merged migration"}
        cfg = {**TERM_CONFIG, "exempt_terms": [entry]}
        files = {"services/core/migrations/0001_a.sql": "-- debit side\nSELECT 1;\n", "services/core/migrations/0002_b.sql": "-- debit side\nSELECT 1;\n"}
        self.assertEqual(found(tree(files), cfg), [("term", "services/core/migrations/0002_b.sql")])
        more = {**files, "services/core/migrations/0001_a.sql": "-- debit side\n-- debit again\nSELECT 1;\n"}
        self.assertIn(("term", "services/core/migrations/0001_a.sql"), found(tree(more), cfg))

    def test_generated_files_are_not_scanned_their_contract_is(self) -> None:
        self.assertEqual(found(tree({"services/core/internal/contracts/a_gen.go": 'package contracts\n\n// payment\n', "services/model/noema_model/contracts/a.py": "# payment\n"})), [])

    def test_a_pack_namespaced_literal_and_a_pack_id_comparison_are_behaviour_findings(self) -> None:
        self.assertIn("pack_namespace_literal", [k for k, _ in found(tree({"services/core/x/x.go": 'package x\n\nvar c = "yet.cap.go"\n'}))])
        self.assertIn("pack_namespace_literal", [k for k, _ in found(tree({"services/model/m.py": 'C = "yet.pol.limit"\n'}))])
        self.assertIn("pack_namespace_literal", [k for k, _ in found(tree({"services/core/x/x.go": 'package x\n\nvar c = "q.src.feed"\n'}))])
        self.assertIn("pack_id_compared", [k for k, _ in found(tree({"services/core/x/x.go": 'package x\n\nfunc F(id string) bool { return id == "zed" }\n'}))])
        self.assertIn("pack_id_compared", [k for k, _ in found(tree({"services/model/m.py": 'def f(p):\n    return p == "zed"\n'}))])
        self.assertNotIn("pack_namespace_literal", [k for k, _ in found(tree({"services/core/adapters/acme/a.go": 'package acme\n\nvar c = "yet.cap.go"\n'}))])


class Ratchet(unittest.TestCase):
    def counts(self, files: dict[str, str]) -> dict:
        return ng.baseline_of(ng.scan(tree(files), TERM_CONFIG))

    def test_a_tree_equal_to_its_baseline_passes_a_new_hit_fails_and_a_cleared_hit_must_lower_the_baseline(self) -> None:
        base = self.counts({"services/core/x/x.go": 'package x\n\n// payment\n'})
        self.assertEqual(ng.ratchet(base, base), ([], []))
        more = self.counts({"services/core/x/x.go": 'package x\n\n// payment payment\n'})
        self.assertTrue(ng.ratchet(more, base)[0])
        other = self.counts({"services/core/y/y.go": 'package y\n\n// payment\n'})
        self.assertTrue(ng.ratchet(other, base)[0])
        fewer = self.counts({"services/core/x/x.go": 'package x\n'})
        self.assertEqual(ng.ratchet(fewer, base)[0], [])
        self.assertTrue(ng.ratchet(fewer, base)[1])

    def test_a_baseline_may_only_shrink(self) -> None:
        old = {"a.go": {"term:payment": 3}, "b.go": {"term:loan": 1}}
        self.assertEqual(ng.growth({"a.go": {"term:payment": 2}}, old), [])
        self.assertTrue(ng.growth({"a.go": {"term:payment": 4}, "b.go": {"term:loan": 1}}, old))
        self.assertTrue(ng.growth({**old, "c.go": {"term:loan": 1}}, old))

    def test_the_blocking_run_fails_on_a_new_hit_and_on_a_stale_baseline_and_passes_when_equal(self) -> None:
        import contextlib
        import io
        root = tree({"services/core/x/x.go": 'package x\n\n// payment\n'})
        cfg, bl = root / "cfg.json", root / "base.json"
        cfg.write_text(json.dumps({**TERM_CONFIG, "blocking": True}), encoding="utf-8")

        def run(*extra: str) -> int:
            with contextlib.redirect_stdout(io.StringIO()):
                return ng.main(["--root", str(root), "--config", str(cfg), "--baseline", str(bl), *extra])

        bl.write_text(json.dumps(ng.baseline_of(ng.scan(root, TERM_CONFIG))), encoding="utf-8")
        self.assertEqual(run(), 0)
        (root / "services/core/x/y.go").write_text("package x\n\n// a loan\n", encoding="utf-8")
        self.assertEqual(run(), 1)
        (root / "services/core/x/y.go").unlink()
        (root / "services/core/x/x.go").write_text("package x\n", encoding="utf-8")
        self.assertEqual(run(), 1)
        self.assertEqual(run("--write-baseline"), 0)
        self.assertEqual(run(), 0)
        (root / "services/core/x/x.go").write_text("package x\n\n// payment\n", encoding="utf-8")
        self.assertEqual(run("--write-baseline"), 1)


class Exemptions(unittest.TestCase):
    """A1189 (a): a test file that plants a term on purpose, or holds real source paths, is exempt by file + term + count, each with a reason. A new term or a higher count still fails."""

    FILE = "services/core/x/x_test.go"

    def cfg(self, count: int = 2, path: str = FILE, term: str = "payment", reason: str = "plants the term on purpose") -> dict:
        return {**TERM_CONFIG, "exempt_terms": [{"path": path, "term": term, "count": count, "reason": reason}]}

    def counts(self, text: str, cfg: dict) -> dict:
        return ng.baseline_of(ng.scan(tree({self.FILE: text}), cfg))

    def test_the_exempt_count_is_removed_and_nothing_above_it(self) -> None:
        two = 'package x\n\n// payment\nvar a = "payment"\n'
        self.assertEqual(self.counts(two, self.cfg()), {})
        three = two + "// payment\n"
        now = self.counts(three, self.cfg())
        self.assertEqual(now, {self.FILE: {"term:payment": 1}})
        self.assertTrue(ng.ratchet(now, {})[0])

    def test_another_term_in_the_same_file_is_not_exempt(self) -> None:
        text = 'package x\n\n// payment\nvar a = "payment"\n// loan\n'
        self.assertEqual(self.counts(text, self.cfg()), {self.FILE: {"term:loan": 1}})

    def test_an_exemption_above_the_actual_count_is_stale(self) -> None:
        root = tree({self.FILE: 'package x\n\n// payment\n'})
        self.assertTrue(any("stale" in m for m in ng.exemption_problems(root, self.cfg(count=2))))
        self.assertEqual(ng.exemption_problems(root, self.cfg(count=1)), [])
        self.assertTrue(any("stale" in m for m in ng.exemption_problems(tree({}), self.cfg(count=1))))

    def test_only_a_test_file_with_a_reason_and_a_positive_count_can_be_exempt(self) -> None:
        root = tree({"services/core/x/x.go": 'package x\n\n// payment\n', self.FILE: 'package x\n\n// payment\n'})
        self.assertTrue(any("not a test file" in m for m in ng.exemption_problems(root, self.cfg(count=1, path="services/core/x/x.go"))))
        self.assertTrue(any("reason" in m for m in ng.exemption_problems(root, self.cfg(count=1, reason=" "))))
        self.assertTrue(any("count" in m for m in ng.exemption_problems(root, self.cfg(count=0))))
        self.assertTrue(any("count" in m for m in ng.exemption_problems(root, self.cfg(count=True))))

    def test_a_non_test_file_is_never_exempted_by_the_scan(self) -> None:
        path = "services/core/x/x.go"
        root = tree({path: 'package x\n\n// payment\n'})
        self.assertEqual(ng.baseline_of(ng.scan(root, self.cfg(count=1, path=path))), {path: {"term:payment": 1}})

    def test_the_committed_exemptions_are_four_test_files_and_two_files_that_cannot_be_edited(self) -> None:
        root = Path(__file__).resolve().parents[2]
        config = json.loads((root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertNotIn("exempt_files", config)
        entries = config["exempt_terms"]
        self.assertEqual({e["path"] for e in entries if ng.is_test_file(e["path"])},
                         {"services/core/internal/neutralpack/neutralpack_test.go", "services/model/tests/test_neutralpack.py", "services/core/record/chain/writer_versions_test.go",
                          "services/core/cmd/core/compose_packset_load_test.go"})
        self.assertEqual({e["path"]: e["locked"] for e in entries if not ng.is_test_file(e["path"])},
                         {"contracts/schemas/fault-plan.v4.json": "published_contract", "services/core/migrations/0050_connector_qualification.sql": "merged_migration"})
        for e in entries:
            with self.subTest(e["path"], term=e["term"]):
                self.assertTrue(e["reason"].strip())
                self.assertIsInstance(e["count"], int)
        self.assertEqual(ng.exemption_problems(root, config), [])

    def test_a_non_test_file_is_exempt_only_when_it_cannot_be_edited_and_sits_where_such_a_file_sits(self) -> None:
        path = "services/core/migrations/0001_a.sql"
        root = tree({path: "-- debit side\nSELECT 1;\n", "services/core/x/x.go": "package x\n\n// debit\n", "contracts/schemas/a.v1.json": json.dumps({"description": "a debit"})})

        def problems(**e) -> list:
            entry = {"path": path, "term": "debit", "count": 1, "reason": "merged migration", **e}
            return ng.exemption_problems(root, {**TERM_CONFIG, "exempt_terms": [entry]})

        self.assertEqual(problems(locked="merged_migration"), [])
        self.assertTrue(any("cannot be edited" in m for m in problems()))
        self.assertTrue(any("cannot be edited" in m for m in problems(locked="anything else")))
        self.assertTrue(any("merged_migration" in m for m in problems(path="services/core/x/x.go", locked="merged_migration")))
        self.assertTrue(any("published_contract" in m for m in problems(path="services/core/migrations/0001_a.sql", locked="published_contract")))
        self.assertEqual(problems(path="contracts/schemas/a.v1.json", locked="published_contract", reason="published contract, not editable"), [])

    def test_the_whole_file_exemption_is_gone(self) -> None:
        root = tree({})
        self.assertTrue(any("exempt_files" in m for m in ng.exemption_problems(root, {**TERM_CONFIG, "exempt_files": {"a.go": "x"}})))

    def test_a_run_with_an_exemption_problem_fails(self) -> None:
        import contextlib
        import io
        root = tree({self.FILE: 'package x\n\n// payment\n'})
        cfg, bl = root / "cfg.json", root / "base.json"
        cfg.write_text(json.dumps({**self.cfg(count=5), "blocking": True}), encoding="utf-8")
        bl.write_text("{}", encoding="utf-8")
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(ng.main(["--root", str(root), "--config", str(cfg), "--baseline", str(bl)]), 1)


class SeededRoots(unittest.TestCase):
    """A1189 (b): a newly scanned root is recorded at today's counts once; afterwards it only ratchets down."""

    SEEDED = {"packs/schemas": "A1189: recorded once at today's counts"}
    NEW = {"packs/schemas/a.v1.json": {"term:payment": 3}}

    def test_growth_under_a_seeded_root_is_allowed_only_while_the_old_baseline_has_nothing_under_it(self) -> None:
        self.assertEqual(ng.growth(self.NEW, {"a.go": {"term:loan": 1}}, self.SEEDED), [])
        self.assertTrue(ng.growth(self.NEW, {"a.go": {"term:loan": 1}}))
        seeded = {"packs/schemas/a.v1.json": {"term:payment": 3}}
        self.assertTrue(ng.growth({"packs/schemas/a.v1.json": {"term:payment": 4}}, seeded, self.SEEDED))
        self.assertTrue(ng.growth({**seeded, "packs/schemas/b.v1.json": {"term:payment": 1}}, seeded, self.SEEDED))
        self.assertEqual(ng.growth({"packs/schemas/a.v1.json": {"term:payment": 2}}, seeded, self.SEEDED), [])

    def test_growth_outside_a_seeded_root_still_fails(self) -> None:
        self.assertTrue(ng.growth({"services/core/x.go": {"term:loan": 1}}, {"a.go": {"term:loan": 1}}, self.SEEDED))

    def test_write_baseline_seeds_a_new_root_once_and_then_refuses_growth(self) -> None:
        import contextlib
        import io
        root = tree({"packs/schemas/a.v1.json": json.dumps({"description": "a payment"})})
        cfg, bl = root / "cfg.json", root / "base.json"
        cfg.write_text(json.dumps({**TERM_CONFIG, "blocking": True, "schema_roots": ["packs/schemas"], "seeded_roots": self.SEEDED}), encoding="utf-8")
        bl.write_text(json.dumps({"services/core/x/x.go": {"term:loan": 1}}), encoding="utf-8")

        def run(*extra: str) -> int:
            with contextlib.redirect_stdout(io.StringIO()):
                return ng.main(["--root", str(root), "--config", str(cfg), "--baseline", str(bl), *extra])

        self.assertEqual(run("--write-baseline"), 0)
        self.assertEqual(json.loads(bl.read_text(encoding="utf-8"))["packs/schemas/a.v1.json"], {"term:payment": 1})
        (root / "packs/schemas/a.v1.json").write_text(json.dumps({"description": "a payment, a payment"}), encoding="utf-8")
        self.assertEqual(run("--write-baseline"), 1)

    def test_the_committed_config_scans_packs_schemas_and_seeds_it(self) -> None:
        root = Path(__file__).resolve().parents[2]
        config = json.loads((root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertIn("packs/schemas", config["schema_roots"])
        self.assertIn("packs/schemas", config["seeded_roots"])
        self.assertTrue(config["seeded_roots"]["packs/schemas"].strip())


CHANNEL_CONFIG = {**TERM_CONFIG, "channel_products": ["Slack"], "channel_product_roots": ["services/core", "services/model", "contracts", "packs"]}


def channel_hits(files: dict[str, str]) -> list[str]:
    return sorted(path for kind, path in found(tree(files), CHANNEL_CONFIG) if kind == "channel_product")


class ChannelProducts(unittest.TestCase):
    """NEU-11, A1900: no channel product is named in the core, contracts, migrations, Trust rules or packs. A product's name appears only in that product's connector, simulator, tests, tenant
    settings and deployment allowlist. SYNTHETIC trees; the planted name is the first product A1900 names."""

    def test_a_planted_product_name_is_refused_in_every_refused_place(self) -> None:
        planted = {
            "core go code": "services/core/x/x.go", "core go comment": "services/core/y/y.go", "core camelCase": "services/core/z/z.go", "a migration": "services/core/migrations/0001_a.sql",
            "a trust rule": "services/core/trust/rules/r.go", "a contract": "contracts/schemas/a.v1.json", "a pack's data": "packs/zed/rules.json", "a pack's schema": "packs/schemas/p.v1.json",
            "capitals": "services/core/w/w.go", "snake_case in python under the core": "services/core/tools/t.py",
        }
        text = {
            "services/core/x/x.go": 'package x\n\nvar dest = "slack"\n', "services/core/y/y.go": "package y\n\n// post the handoff to Slack\nfunc F() {}\n",
            "services/core/z/z.go": "package z\n\nfunc postToSlack() {}\n", "services/core/migrations/0001_a.sql": "-- a slack_channel column\nSELECT 1;\n",
            "services/core/trust/rules/r.go": "package rules\n\nvar SlackOnly = true\n", "contracts/schemas/a.v1.json": json.dumps({"description": "the Slack channel id"}),
            "packs/zed/rules.json": json.dumps({"destination": "slack"}), "packs/schemas/p.v1.json": json.dumps({"enum": ["SLACK", "WEBHOOK"]}),
            "services/core/w/w.go": 'package w\n\nconst k = "SLACK_TOKEN"\n', "services/core/tools/t.py": "slack_channel = 1\n",
        }
        for name, path in planted.items():
            with self.subTest(name):
                self.assertEqual(channel_hits({path: text[path]}), [path])

    def test_the_name_is_allowed_in_tests_its_own_connector_and_the_trees_the_rule_does_not_refuse(self) -> None:
        allowed = {
            "services/core/x/x_test.go": 'package x\n\nvar dest = "Slack"\n', "services/core/x/testdata/a.json": json.dumps({"to": "Slack"}), "packs/tests/test_a.py": "SLACK = 1\n",
            "services/core/adapters/slack/client.go": "package slack\n\n// chat.postMessage on Slack\n", "services/core/adapters/slackhandoff/c.go": "package slackhandoff\n\nvar Slack = 1\n",
            "deploy/compose/allowlist.txt": "slack.com\n", "synthetic/slack_sim/sim.py": "SLACK = 1\n", "adapters/slack/a.go": "package slack\n",
            "services/core/internal/contracts/a_gen.go": "package contracts\n\n// Slack\n",
        }
        self.assertEqual(channel_hits(allowed), [])

    def test_another_products_connector_may_not_name_it(self) -> None:
        self.assertEqual(channel_hits({"services/core/adapters/acme/a.go": "package acme\n\n// forward to Slack\n"}), ["services/core/adapters/acme/a.go"])

    def test_a_word_that_only_contains_the_name_is_not_a_finding(self) -> None:
        self.assertEqual(channel_hits({"services/core/x/x.go": "package x\n\n// the slackness of the rope; Slackware is a distribution\nvar slacker = 1\nvar unslack = 2\n"}), [])

    def test_the_model_service_is_scanned_too_and_its_generated_models_are_not(self) -> None:
        """A1988 answers status/NEU-11.md stop 4. The generated models are skipped because the contract they come from is scanned."""
        files = {"services/model/noema_model/a.py": "# hand it to Slack\n", "services/model/prompts/p.md": "Post it in slack\n", "services/model/noema_model/contracts/c.py": "SLACK = 1\n", "services/model/tests/test_a.py": "SLACK = 1\n"}
        self.assertEqual(channel_hits(files), ["services/model/noema_model/a.py", "services/model/prompts/p.md"])

    def test_with_no_product_listed_the_rule_finds_nothing(self) -> None:
        cfg = {k: v for k, v in CHANNEL_CONFIG.items() if k != "channel_products"}
        self.assertEqual([p for k, p in found(tree({"services/core/x/x.go": "package x\n\n// Slack\n"}), cfg) if k == "channel_product"], [])

    def test_a_hit_is_new_against_an_empty_baseline_so_a_blocking_run_fails(self) -> None:
        now = ng.baseline_of(ng.scan(tree({"services/core/x/x.go": "package x\n\n// Slack\n"}), CHANNEL_CONFIG))
        new, _ = ng.ratchet(now, {})
        self.assertEqual(new, ["services/core/x/x.go: channel_product 1 > baseline 0"])

    def test_the_committed_config_refuses_slack_in_the_core_the_model_service_the_contracts_and_the_packs(self) -> None:
        config = json.loads((Path(__file__).resolve().parent / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertEqual(config["channel_products"], ["Slack"])
        self.assertEqual(config["channel_product_roots"], ["services/core", "services/model", "contracts", "packs"])
        baseline = json.loads((Path(__file__).resolve().parent / "neutrality_baseline.json").read_text(encoding="utf-8"))
        self.assertEqual([p for p, kinds in baseline.items() if "channel_product" in kinds], [])


WORK_CONFIG = {**CONFIG, "connector_roots": ["services/core/adapters"], "workflow_terms": ["owner_queue", "case", "escalat", "complaint", "queue"], "workflow_not_terms": ["casefold"],
               "workflow_allowed": [{"name": n, "reason": "SYNTHETIC"} for n in ("ESCALATE", "ESCALATING", "decide.Escalate", "zed.cap.*", "TaskQueue")],
               "workflow_skip": [{"path": "contracts/schemas/benchmark-*.json", "reason": "SYNTHETIC"}], "seeded_kinds": {"workflow_term": "SYNTHETIC"}}
GO, PY, SQL, CONTRACT = "services/core/x/x.go", "services/model/m.py", "services/core/migrations/0001_a.sql", "contracts/schemas/a.v1.json"


def words_in(path: str, text: str, config: dict = WORK_CONFIG) -> list[str]:
    return sorted(f.detail for f in ng.scan(tree({path: text}), config) if f.kind == "workflow_term")


class WorkflowTerms(unittest.TestCase):
    """NEU-09 (A1407, A1988; INV-14; REQ-TST-011): case, escalat*, complaint, queue and owner_queue in the names and strings of the core, the model service and the contracts. SYNTHETIC trees."""

    def test_a_planted_word_is_found_in_every_scanned_place(self) -> None:
        planted = [
            (GO, "package x\n\nvar caseID string\n", ["case"]), (GO, "package x\n\ntype OwnerQueue struct{}\n", ["owner_queue"]), (GO, "package x\n\nfunc EscalationStart() {}\n", ["escalat"]),
            (GO, "package x\n\nconst A = COMPLAINT_REF\n", ["complaint"]), (GO, "package x\n\nimport \"x/caseread\"\n", ["case"]), (GO, 'package x\n\nvar a = "the complaint is open"\n', ["complaint"]),
            (GO, "package x\n\ntype T struct {\n\tA int `json:\"owner_queue\"`\n}\n", ["owner_queue"]), (GO, "package x\n\nvar queues = HTTPCase{}\n", ["case", "queue"]),
            (PY, "case_id = 1\n", ["case"]), (PY, "def f(*, queue): pass\n", ["queue"]), (PY, "import a.caseread as b\n", ["case"]), (PY, "class Escalation: pass\n", ["escalat"]), (PY, "x.complaint_ref\n", ["complaint"]),
            (PY, "f(owner_queue=1)\n", ["owner_queue"]), (PY, "x = f\"the {y} queue\"\n", ["queue"]), (PY, "def f():\n    global case_1\n", ["case"]),
            (SQL, "CREATE TABLE cases (id text);\n", ["case"]), (SQL, "SELECT 'ESCALATION';\n", ["escalat"]), (SQL, 'ALTER TABLE t ADD "case" text;\n', ["case"]),
            (CONTRACT, json.dumps({"properties": {"owner_queue": {"type": "string"}}}), ["owner_queue"]), (CONTRACT, json.dumps({"enum": ["CASE_OPENED", "OTHER"]}), ["case"]),
        ]
        for path, text, want in planted:
            with self.subTest(text):
                self.assertEqual(words_in(path, text), want)

    def test_the_keyword_is_never_a_finding(self) -> None:
        go = "package x\n\nfunc F(a any, c chan int) {\n\tswitch a.(type) {\n\tcase int, string:\n\tcase\n\t\t[]int:\n\t}\n\tswitch {\n\tcase a == nil:\n\t}\n\tselect {\n\tcase <-c:\n\tcase c <- 1:\n\tdefault:\n\t}\n}\n"
        self.assertEqual(words_in(GO, go), [])
        self.assertEqual(words_in(GO, go.replace("case int,", "case caseKind,")), ["case"], "a name on the keyword's own line is still read")
        py = "match x:\n    case 1 | 2:\n        pass\n    case (a, b):\n        pass\n    case {'k': v, **rest}:\n        pass\n    case _:\n        pass\n"
        self.assertEqual(words_in(PY, py), [])
        self.assertEqual(words_in(PY, "for case in rows:\n    use(case)\n"), ["case", "case"], "a variable called case is a name, not the keyword")
        self.assertEqual(words_in(PY, "match x:\n    case [case_id, *cases]:\n        pass\n"), ["case", "case"])
        self.assertEqual(words_in(SQL, "SELECT CASE WHEN a THEN 1 ELSE 2 END, case b when 1 then 2 end FROM t;\n"), [])

    def test_a_comment_a_docstring_and_a_description_are_not_names(self) -> None:
        self.assertEqual(words_in(GO, "package x\n\n// in this case the queue\n/* a complaint\nescalates */\nfunc F() {}\n"), [])
        self.assertEqual(words_in(PY, '"""In this case."""\n\n\ndef f():\n    """The queue."""\n\n\n# a complaint\n'), [])
        self.assertEqual(words_in(SQL, "-- in case of a queue\n/* a complaint */\nSELECT 1;\n"), [])
        self.assertEqual(words_in(CONTRACT, json.dumps({"description": "in this case", "$comment": "the queue"})), [])
        self.assertEqual(words_in(CONTRACT, json.dumps({"properties": {"description": {"const": "queue"}}})), ["queue"], "a property that is called description is not prose")

    def test_a_quote_or_a_comment_mark_inside_the_other_does_not_hide_a_name(self) -> None:
        self.assertEqual(words_in(GO, 'package x\n\nvar a, r = "//", \'"\'\nvar caseA = `"` // "\nvar b = "\\"" + caseB\n'), ["case", "case"])
        self.assertEqual(words_in(GO, 'package x\n\nvar a = "x\\ncase \\x63ase \\u0063ase \\143ase"\n'), ["case"] * 4)
        self.assertEqual(words_in(SQL, "SELECT 'it''s -- no comment', case_id;\n"), ["case"])

    def test_a_word_that_only_contains_a_term_is_not_a_finding(self) -> None:
        self.assertEqual(words_in(GO, "package x\n\nvar lowercase, showcase, enqueue, dequeueAll = 1, 2, 3, 4\n"), [])
        self.assertEqual(words_in(PY, "x = y.casefold()\n"), [])

    def test_the_names_that_are_kept_pass_and_nothing_built_on_them_does(self) -> None:
        self.assertEqual(words_in(GO, 'package x\n\nvar a = "ESCALATE"\nvar b = decide.Escalate\nvar c = w.TaskQueue\nvar d = "INVESTIGATION_OPEN"\nvar e = decide.Escalate.String()\n'), [])
        for text, want in (('"ESCALATE_NOW"', "escalat"), ("other.Escalate", "escalat"), ("x.decide.Escalate", "escalat"), ("Escalate", "escalat"), ("TaskQueues", "queue"), ('"escalate"', "escalat"),
                           ("decide.EscalateCaseNow", None), ('"INVESTIGATION_QUEUE"', "queue")):
            with self.subTest(text):
                self.assertEqual(words_in(GO, f"package x\n\nvar a = {text}\n"), [want] if want else ["case", "escalat"])
        self.assertEqual(words_in(PY, 'A = "zed.cap.open_case"\n'), [])
        self.assertEqual(words_in(PY, 'A = "zed.cap.open_case.queue"\nB = "yet.cap.open_case"\n'), ["case", "queue"])

    def test_tests_connectors_generated_files_packs_and_skipped_contracts_are_not_read(self) -> None:
        go = "package x\n\nvar caseID = 1\n"
        files = {"services/core/x/x_test.go": go, "services/core/adapters/acme/a.go": go, "services/core/internal/contracts/a_gen.go": go, "services/core/x/testdata/a.go": go,
                 "services/model/tests/test_a.py": "case = 1\n", "services/model/noema_model/contracts/a.py": "case = 1\n", "packs/zed/a.json": json.dumps({"queue": 1}),
                 "packs/schemas/zed/a.v1.json": json.dumps({"title": "queue"}), "contracts/schemas/benchmark-x.v1.json": json.dumps({"title": "case"})}
        cfg = {**WORK_CONFIG, "schema_roots": ["contracts/schemas", "packs/schemas"]}
        self.assertEqual([f for f in ng.scan(tree(files), cfg) if f.kind == "workflow_term"], [])
        self.assertEqual(words_in("services/core/adapters/case.go", go), ["case"], "the port layer is core, not a connector")
        self.assertEqual(words_in("contracts/schemas/my-benchmark-x.v1.json", json.dumps({"title": "case"})), ["case"])

    def test_python_that_does_not_parse_is_a_finding_and_not_a_pass(self) -> None:
        self.assertEqual(sorted(f.kind for f in ng.scan(tree({PY: "def (:\n"}), WORK_CONFIG)), ["unreadable_code"])

    def test_an_allowed_or_skipped_entry_needs_a_reason(self) -> None:
        for key, entry in (("workflow_allowed", {"name": "QueueX", "reason": " "}), ("workflow_allowed", {"name": "", "reason": "r"}), ("workflow_skip", {"path": "a"}), ("workflow_allowed", "QueueX")):
            with self.subTest(key=key, entry=entry):
                cfg = {**WORK_CONFIG, key: [entry]}
                self.assertTrue(ng.exemption_problems(tree({}), cfg))
                self.assertEqual(words_in(GO, "package x\n\nvar QueueX = 1\n", cfg), ["queue"])
        self.assertEqual(ng.exemption_problems(tree({}), WORK_CONFIG), [])

    def test_the_committed_config_holds_the_five_words_and_the_names_a1859_keeps(self) -> None:
        config = json.loads((Path(__file__).resolve().parent / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertEqual(set(config["workflow_terms"]), {"case", "escalat", "complaint", "queue", "owner_queue"})
        self.assertEqual(config["go_roots"] + config["py_roots"], ["services/core", "services/model"])
        self.assertEqual(list(config["seeded_kinds"]), ["workflow_term"])
        kept = {e["name"] for e in config["workflow_allowed"]}
        self.assertLessEqual({"ESCALATE", "ESCALATING", "ESCALATED", "fin.cap.*", "EscalateCase", "TaskQueue"}, kept)
        self.assertEqual({n for n in kept if "*" in n}, {"fin.cap.*"}, "no other name is open-ended")
        self.assertEqual([e["path"] for e in config["workflow_skip"]], ["contracts/schemas/benchmark-*.json"])
        for text in ('"INVESTIGATION_OPEN"', '"INVESTIGATION_STEP_FAILED"', '"ESCALATED"'):
            self.assertEqual(words_in(GO, f"package x\n\nvar a = {text}\n", {**WORK_CONFIG, "workflow_allowed": config["workflow_allowed"]}), [])

    def test_the_two_metric_names_the_sot_fixes_are_allowed_and_a_lookalike_is_not(self) -> None:
        """OBS-01 (SoT 49, A1859's reading): the SoT fixes `noema_escalation_total` and `noema_case_deduplicated_total` as metric names. Those two exact strings are allowed; no word of them is, and nothing near them is."""
        config = json.loads((Path(__file__).resolve().parent / "neutrality_guard.json").read_text(encoding="utf-8"))
        cfg = {**WORK_CONFIG, "workflow_allowed": config["workflow_allowed"]}
        for name in ("noema_escalation_total", "noema_case_deduplicated_total"):
            self.assertEqual(words_in(GO, f'package x\n\nvar a = "{name}"\n', cfg), [], name)
        for name in ("noema_escalation_total_x", "noema_escalations_total", "noema_case_total", "noema_complaint_total", "noema_queue_depth"):
            self.assertNotEqual(words_in(GO, f'package x\n\nvar a = "{name}"\n', cfg), [], name)
        self.assertEqual(words_in(GO, "package x\n\nvar caseID = 1\n", cfg), ["case"], "a name is still a finding")


class RestatedMembers(unittest.TestCase):
    """exempt_restated_members (ruling of 27 Dec 2026, Interim; AGENT-15, A2309; INV-14): a non-test file that restates a member of an already-published contract cannot rename it, so its hits of the
    member's own word are exempt, for that file, that word and that count only. SYNTHETIC trees."""
    CONTRACT_FILE = "contracts/schemas/answer.v1.json"
    SRC = "services/core/x/answer.go"
    MEMBER = "case_ref_masked"

    def files(self, src: str = None, member_in_contract: bool = True) -> dict:
        props = {self.MEMBER: {"type": "string"}} if member_in_contract else {"other": {"type": "string"}}
        return {self.CONTRACT_FILE: json.dumps({"type": "object", "properties": {"done": {"type": "object", "properties": props}}}),
                self.SRC: src if src is not None else f'package x\n\nvar wire = map[string]bool{{"{self.MEMBER}": true}}\n'}

    def held(self, root: Path, config: dict, path: str = None) -> dict:
        """The findings of one file after the exemptions (the synthetic contract's own member is a finding of the contract, which the real tree holds in its baseline)."""
        return ng.baseline_of(ng.scan(root, config)).get(path or self.SRC, {})

    def cfg(self, **entry) -> dict:
        e = {"path": self.SRC, "member": self.MEMBER, "contract": self.CONTRACT_FILE, "term": "case", "count": 1, "reason": "restates the member of answer.v1, a merged contract (A2309)"}
        e.update(entry)
        return {**WORK_CONFIG, "exempt_restated_members": [e]}

    def test_the_member_word_is_exempt_for_that_file_and_that_count(self) -> None:
        root = tree(self.files())
        self.assertEqual(self.held(root, WORK_CONFIG), {"workflow_term:case": 1})
        self.assertEqual(self.held(root, self.cfg()), {})
        self.assertEqual(ng.exemption_problems(root, self.cfg()), [])

    def test_it_is_not_a_whole_file_exemption(self) -> None:
        extra = f'package x\n\nvar wire = map[string]bool{{"{self.MEMBER}": true}}\n\nvar caseID string\n\nvar escalated string\n'
        root = tree(self.files(extra))
        self.assertEqual(self.held(root, self.cfg()), {"workflow_term:case": 1, "workflow_term:escalat": 1}, "a second hit of the same word, and another word, stay findings")

    def test_the_exemption_does_not_reach_another_file(self) -> None:
        other = "services/core/x/other.go"
        root = tree({**self.files(), other: f'package x\n\nvar wire = "{self.MEMBER}"\n'})
        self.assertEqual(self.held(root, self.cfg(), other), {"workflow_term:case": 1})
        self.assertEqual(self.held(root, self.cfg()), {})

    def test_the_entry_is_refused_when_it_is_not_a_restatement(self) -> None:
        good = tree(self.files())
        bad = {
            "a member the contract does not hold": (tree(self.files(member_in_contract=False)), {}, "does not hold the property"),
            "a contract that is missing": (good, {"contract": "contracts/schemas/none.v1.json"}, "does not hold the property"),
            "a term that is not a word of the member": (good, {"term": "queue"}, "word of the member"),
            "a test file": (good, {"path": "services/core/x/answer_test.go"}, "non-test"),
            "a migration": (good, {"path": "services/core/migrations/0001_a.sql"}, "non-test"),
            "a contract outside contracts/schemas": (good, {"contract": "docs/answer.json"}, "directly in contracts/schemas"),
            "no reason": (good, {"reason": " "}, "reason"),
            "a zero count": (good, {"count": 0}, "count"),
            "a boolean count": (good, {"count": True}, "count"),
        }
        for name, (root, change, want) in bad.items():
            with self.subTest(name):
                problems = ng.exemption_problems(root, self.cfg(**change))
                self.assertTrue(any(want in m for m in problems), problems)

    def test_a_file_that_does_not_name_the_member_is_not_a_restatement(self) -> None:
        root = tree(self.files('package x\n\nvar caseID string\n'))
        self.assertTrue(any("quoted string" in m for m in ng.exemption_problems(root, self.cfg())))
        self.assertEqual(self.held(root, self.cfg()), {"workflow_term:case": 1}, "a file that does not restate the member keeps its finding")

    def test_an_entry_above_what_the_file_holds_is_stale(self) -> None:
        root = tree(self.files())
        self.assertTrue(any("stale" in m for m in ng.exemption_problems(root, self.cfg(count=2))))
        gone = tree(self.files('package x\n\nvar wire = "ok"\n'))
        self.assertTrue(any(("stale" in m) or ("quoted string" in m) for m in ng.exemption_problems(gone, self.cfg())))

    def test_the_committed_config_holds_no_restated_member_that_is_not_valid(self) -> None:
        root = Path(__file__).resolve().parents[2]
        config = json.loads((root / "tools" / "ci" / "neutrality_guard.json").read_text(encoding="utf-8"))
        self.assertEqual(ng.exemption_problems(root, config), [])
        for e in config.get("exempt_restated_members", []):
            self.assertTrue(e["reason"].strip())


class SeededKind(unittest.TestCase):
    """A1407: the workflow words are recorded once, at the counts of that day, and only fall from then on. The base's own baseline is the judge, not the file in the working tree."""

    def setUp(self) -> None:
        self.root = tree({GO: "package x\n\nvar caseA, caseB = 1, 2 // payment\n"})
        self.cfg, self.bl, self.base = self.root / "cfg.json", self.root / ng.BASELINE_PATH, self.root / "base.json"
        self.cfg.write_text(json.dumps({**WORK_CONFIG, "terms": ["payment"], "blocking": True}), encoding="utf-8")
        self.bl.parent.mkdir(parents=True)
        self.base.write_text(json.dumps({GO: {"term:payment": 1}}), encoding="utf-8")

    def run_guard(self, *extra: str) -> int:
        import contextlib
        import io
        with contextlib.redirect_stdout(io.StringIO()) as out:
            rc = ng.main(["--root", str(self.root), "--config", str(self.cfg), *extra])
        self.out = out.getvalue()
        return rc

    def edit(self, text: str) -> None:
        (self.root / GO).write_text(text, encoding="utf-8")

    def test_it_is_seeded_against_a_base_that_never_recorded_it_and_then_only_falls(self) -> None:
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 0, self.out)
        written = json.loads(self.bl.read_text(encoding="utf-8"))
        self.assertEqual(written, {GO: {"term:payment": 1, "workflow_term:case": 2}, "_seeded": {"workflow_term": 1}})
        self.assertEqual(self.run_guard("--base-baseline", str(self.base)), 0, self.out)
        self.base.write_text(self.bl.read_text(encoding="utf-8"), encoding="utf-8")
        self.edit("package x\n\nvar caseA, caseB, caseC = 1, 2, 3 // payment\n")
        self.assertEqual(self.run_guard("--base-baseline", str(self.base)), 1)
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 1, "a count above the base is refused")
        self.bl.write_text(json.dumps({GO: {"term:payment": 1, "workflow_term:case": 3}, "_seeded": {"workflow_term": 1}}), encoding="utf-8")
        self.assertEqual(self.run_guard("--base-baseline", str(self.base)), 1, "a baseline raised by hand to match the tree")
        self.assertIn("above the merge base's", self.out)
        self.edit("package x\n\nvar caseA = 1 // payment\n")
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 0)
        self.assertEqual(json.loads(self.bl.read_text(encoding="utf-8"))[GO]["workflow_term:case"], 1)

    def test_a_kind_that_came_down_to_nothing_is_not_seeded_again(self) -> None:
        self.edit("package x\n\n// payment\n")
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 0)
        self.base.write_text(self.bl.read_text(encoding="utf-8"), encoding="utf-8")
        self.edit("package x\n\nvar caseA = 1 // payment\n")
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 1)

    def test_another_kind_is_never_raised_by_the_seeding(self) -> None:
        self.edit("package x\n\nvar caseA = 1 // payment payment\n")
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 1)
        self.assertIn("term:payment 2 > 1", self.out)
        self.assertFalse(self.bl.exists(), "a refused write leaves no file")

    def test_a_hand_edited_baseline_is_refused(self) -> None:
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 0)
        good = json.loads(self.bl.read_text(encoding="utf-8"))
        self.bl.write_text(json.dumps({GO: good[GO]}), encoding="utf-8")
        self.assertEqual(self.run_guard("--base-baseline", str(self.base)), 1, "the baseline must say that it recorded the kind")
        self.base.write_text(json.dumps(good), encoding="utf-8")
        self.cfg.write_text(json.dumps({**WORK_CONFIG, "terms": ["payment"], "blocking": True, "seeded_kinds": {}}), encoding="utf-8")
        self.assertEqual(self.run_guard("--base-baseline", str(self.base)), 1, "the base recorded it, so the head may not forget it")
        self.assertIn("no longer says", self.out)

    def test_the_write_is_judged_by_the_base_even_when_the_file_in_the_tree_is_a_merge_conflict(self) -> None:
        self.bl.write_text("<<<<<<< HEAD\n", encoding="utf-8")
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.base)), 0, self.out)
        self.assertEqual(self.run_guard("--write-baseline", "--base-baseline", str(self.root / "nothing.json")), 1, "no base to compare with: nothing is written")

    def test_the_base_can_be_read_from_git_and_a_ref_that_cannot_be_read_is_an_error(self) -> None:
        import subprocess

        def git(*a: str) -> None:
            subprocess.run(["git", "-C", str(self.root), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *a], check=True, capture_output=True)

        git("init", "-q", "-b", "main")
        git("add", "packs")
        git("commit", "-qm", "no baseline yet")
        self.assertEqual(self.run_guard("--write-baseline", "--base-ref", "HEAD"), 1, "a base with no baseline is not a base to write against")
        self.bl.write_text(self.base.read_text(encoding="utf-8"), encoding="utf-8")
        git("add", ng.BASELINE_PATH)
        git("commit", "-qm", "a baseline")
        self.assertEqual(self.run_guard("--write-baseline", "--base-ref", "HEAD"), 0, self.out)
        git("add", ng.BASELINE_PATH)
        git("commit", "-qm", "seeded")
        self.edit("package x\n\nvar caseA, caseB, caseC = 1, 2, 3 // payment\n")
        self.assertEqual(self.run_guard("--write-baseline", "--base-ref", "HEAD"), 1)
        self.assertEqual(self.run_guard("--write-baseline", "--base-ref", "HEAD~1"), 0, "an older ref is the caller's choice; CI compares with the pull request's own base")
        with self.assertRaises(subprocess.CalledProcessError):
            self.run_guard("--write-baseline", "--base-ref", "no-such-ref")


class PackSchemaTitle(unittest.TestCase):
    """A1988: a pack schema may be titled with the capability id that its own pack declares for that very file, and with nothing else."""

    FILE = "packs/schemas/fin/look.v1.json"
    CFG = {**TERM_CONFIG, "schema_roots": ["contracts/schemas", "packs/schemas"]}

    def hits(self, schema: dict, capability: str = "fin.cap.look", path: str = "schemas/fin/look.v1.json", pack: str = "fin", at: str = FILE) -> int:
        packs = {"packs/fin.json": json.dumps({"pack_id": pack, "capabilities": [{"capability_id": capability, "input_schema": path}]}),
                 "packs/other.json": json.dumps({"pack_id": "acct", "capabilities": [{"capability_id": "acct.cap.fin.refund", "input_schema": "schemas/acct/refund.v1.json"}]})}
        return sum(1 for f in ng.scan(tree({**packs, at: json.dumps(schema, indent=1)}), self.CFG) if f.kind == "term" and f.path == at)

    def test_its_own_declared_id_is_not_a_finding(self) -> None:
        self.assertEqual(self.hits({"title": "fin.cap.look"}), 0)
        self.assertEqual(self.hits({"title": "fin.cap.refund"}, capability="fin.cap.refund"), 0, "every word of the id is covered")

    def test_any_other_title_is(self) -> None:
        for title in ("fin.cap.loo", "fin.cap.look.now", "fin.cap.look now", " fin.cap.look", "FIN fin.cap.look", "fin.cap.other"):
            with self.subTest(title):
                self.assertGreater(self.hits({"title": title}), 0)
        self.assertGreater(self.hits({"title": "acct.cap.fin.refund"}), 0, "another pack's id")

    def test_an_id_the_pack_does_not_declare_for_this_file_is(self) -> None:
        self.assertEqual(self.hits({"title": "fin.cap.look"}, capability="fin.cap.gone"), 1, "not declared")
        self.assertEqual(self.hits({"title": "fin.cap.look"}, path="schemas/fin/other.v1.json"), 1, "declared for another file")
        self.assertEqual(self.hits({"title": "fin.cap.look"}, pack="acct2"), 1, "declared by a pack in another pack's namespace")
        self.assertEqual(self.hits({"title": "fin.cap.look"}, at="contracts/schemas/look.v1.json"), 1, "a contract is not a pack's schema")

    def test_the_same_id_anywhere_else_in_the_file_is_still_counted(self) -> None:
        self.assertEqual(self.hits({"title": "fin.cap.look", "description": "fin.cap.look"}), 1)
        self.assertEqual(self.hits({"$comment": "see fin.cap.look", "title": "fin.cap.look", "properties": {"title": {"title": "fin.cap.look"}}}), 2)
        self.assertEqual(self.hits({"properties": {"title": "fin.cap.look"}}), 1, "a nested title is not the schema's title")


class FasterReading(unittest.TestCase):
    """The rewritten readers give what the plain ones gave (the guard ran for 25 seconds before)."""

    def test_the_words_found_are_the_pattern_s_own(self) -> None:
        rx = ng._term_regex(TERM_CONFIG)
        for text in ("Ledger ledger_a xledger NGN NGNX ngn fin. fin fin.x FIN. loanLoan debit-credit", "\u0130 a loan", "di\u017fpute dispute", "", "paymentpayment payment", "x\x0cloan"):
            with self.subTest(text):
                self.assertEqual([m.span() for m in ng._term_matches(text, rx)], [m.span() for m in rx.pattern.finditer(text)])

    def test_go_strings_keep_their_line_and_value(self) -> None:
        go = 'package x // "no"\n/* "no"\n*/\nvar a = "a\\"b"\nvar r = \'"\'\nvar b = `c\n"d"`\nvar c = "//e"\n'
        self.assertEqual(ng._go_literals(go), [(4, 'a\\"b'), (6, 'c\n"d"'), (8, "//e")])


if __name__ == "__main__":
    unittest.main()
