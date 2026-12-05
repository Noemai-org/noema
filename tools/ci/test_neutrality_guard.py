"""The neutrality guards test behaviour, not word lists (PCK-07; REQ-TST-011; INV-14; A850, A860). Each test builds a small tree with a synthetic pack and a synthetic core and shows what the guard
does with it. The vocabulary is read from the packs of the tree under test (nothing is typed into the guard), so a pack with other names is guarded the same way.
Usage: python3 -I tools/ci/test_neutrality_guard.py"""
import datetime
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import neutrality_guard as ng  # noqa: E402

PACK = {"pack_id": "zed", "capabilities": [{"capability_id": "zed.cap.rewind_widget"}, {"capability_id": "zed.cap.hold_widget"}, {"capability_id": "zed.cap.touch_widget"}], "intent_nodes": [{"node_id": "zed.widgets.inspect"}]}
CONFIG = {"blocking_from": "2026-12-08", "go_roots": ["services/core"], "py_roots": ["services/model"], "schema_roots": ["contracts/schemas"], "sql_roots": ["services/core/migrations"],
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
    def test_it_reports_before_the_blocking_date_and_blocks_from_it(self) -> None:
        self.assertEqual(ng.mode(datetime.date(2026, 12, 7), CONFIG), "report-only")
        self.assertEqual(ng.mode(datetime.date(2026, 12, 8), CONFIG), "blocking")
        self.assertEqual(ng.mode(datetime.date(2027, 1, 2), {**CONFIG, "blocking_from": "2026-12-23"}), "blocking")

    def test_a_report_only_run_exits_zero_with_findings_and_a_blocking_run_does_not(self) -> None:
        root = tree({"services/core/x/x.go": 'package x\n\nvar c = "zed"\n'})
        (root / "tools" / "ci").mkdir(parents=True)
        (root / "tools" / "ci" / "neutrality_guard.json").write_text(json.dumps(CONFIG), encoding="utf-8")
        self.assertEqual(ng.main(["--root", str(root), "--today", "2026-12-05"]), 0)
        self.assertEqual(ng.main(["--root", str(root), "--today", "2026-12-08"]), 1)
        clean = tree({})
        (clean / "tools" / "ci").mkdir(parents=True)
        (clean / "tools" / "ci" / "neutrality_guard.json").write_text(json.dumps(CONFIG), encoding="utf-8")
        self.assertEqual(ng.main(["--root", str(clean), "--today", "2026-12-08"]), 0)


if __name__ == "__main__":
    unittest.main()
