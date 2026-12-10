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

    def test_an_exempt_file_loses_its_term_findings_only_and_only_that_file(self) -> None:
        cfg = {**TERM_CONFIG, "exempt_files": {"services/core/migrations/0001_a.sql": "merged, forward-only"}}
        files = {"services/core/migrations/0001_a.sql": "-- debit side\nSELECT 1;\n", "services/core/migrations/0002_b.sql": "-- debit side\nSELECT 1;\n"}
        got = found(tree(files), cfg)
        self.assertEqual(got, [("term", "services/core/migrations/0002_b.sql")])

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


if __name__ == "__main__":
    unittest.main()
