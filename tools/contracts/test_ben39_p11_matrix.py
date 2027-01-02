"""BEN-39 P11 (Codex's compatibility question on noema#1594; REQ-AUD-003, AGENT-15, INV-02): the compatibility matrix of the reconstruction versions, generated from the contracts.
Row A, column B: how many of version A's valid fixtures version B's schema accepts. It is computed here from `contracts/schemas` and `contracts/fixtures`, never written by hand
except as the expectation below, which fails when a fixture or schema changes until it is read again. The reading: a version accepts all of its own valid bodies and refuses
its own invalid ones; no older body is accepted as v5 (a body names its major); v5 refuses a POLICY_EVALUATED timeline or payload entry that v4 and earlier would take
(REQ-UI-001: the payload holds core reason codes). The rows and columns are the versions that have a schema file (v7 joined with R36 of 2 Jan 2027, the major the view now writes: no older body is accepted as v7, and v7's own two bodies are accepted by no older major, because each names its own major; v6 joined when noema#1958 merged: no older body is accepted as v6, v5 refuses both v6 bodies, and v6 accepts both of its own). SYNTHETIC fixtures only (AGENT-25)."""
import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import ROOT, load_schemas, make_registry, StrictValidator  # noqa: E402

FIXTURES = ROOT / "contracts" / "fixtures"
# version -> {column version: accepted valid fixtures of the row}, with the row's count of valid fixtures under "n". Version 1 has no fixture of its own.
EXPECTED = {
    2: {"n": 3, 1: 1, 2: 3, 3: 1, 4: 1, 5: 0, 6: 0, 7: 0},
    3: {"n": 12, 1: 1, 2: 1, 3: 12, 4: 12, 5: 0, 6: 0, 7: 0},
    4: {"n": 11, 1: 1, 2: 1, 3: 3, 4: 11, 5: 0, 6: 0, 7: 0},
    5: {"n": 19, 1: 1, 2: 1, 3: 13, 4: 18, 5: 19, 6: 0, 7: 0},
    6: {"n": 2, 1: 0, 2: 0, 3: 1, 4: 1, 5: 0, 6: 2, 7: 0},
    7: {"n": 2, 1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 2},
}


def _fixtures(version: int, kind: str) -> list[Path]:
    d = FIXTURES / kind / f"reconstruction.v{version}"
    return [p for p in sorted(d.glob("*.json")) if p.name != "expectations.json"] if d.is_dir() else []


def _validator(schemas: dict, reg: object, version: int) -> StrictValidator:
    return StrictValidator(schemas[f"reconstruction.v{version}.json"], registry=reg)


def _accepts(v: StrictValidator, path: Path) -> bool:
    return not list(v.iter_errors(json.loads(path.read_text())))


class TheMatrix(unittest.TestCase):
    schemas: dict
    reg: object
    versions: list[int]

    @classmethod
    def setUpClass(cls) -> None:
        cls.schemas = load_schemas()
        cls.reg = make_registry(cls.schemas)
        cls.versions = [v for v in range(1, 10) if f"reconstruction.v{v}.json" in cls.schemas]

    def matrix(self) -> dict[int, dict[object, int]]:
        out: dict[int, dict[object, int]] = {}
        for a in self.versions:
            files = _fixtures(a, "valid")
            if not files:
                continue
            out[a] = {"n": len(files)}
            for b in self.versions:
                v = _validator(self.schemas, self.reg, b)
                out[a][b] = sum(1 for p in files if _accepts(v, p))
        return out

    def test_the_matrix_is_the_one_read_and_signed_off(self) -> None:
        got = self.matrix()
        self.assertEqual(got, EXPECTED, "the contracts changed: read the matrix again and update EXPECTED with the reason in status/BEN-39.md\n" + json.dumps({str(k): v for k, v in got.items()}))

    def test_a_version_accepts_all_its_own_valid_bodies(self) -> None:
        for a, row in self.matrix().items():
            with self.subTest(version=a):
                self.assertEqual(row[a], row["n"])

    def test_a_version_refuses_all_its_own_invalid_bodies(self) -> None:
        for a in self.versions:
            v = _validator(self.schemas, self.reg, a)
            for p in _fixtures(a, "invalid"):
                with self.subTest(version=a, fixture=p.name):
                    self.assertFalse(_accepts(v, p))

    def test_no_older_body_is_accepted_as_v5(self) -> None:
        for a, row in self.matrix().items():
            if a != 5:
                with self.subTest(body_version=a):
                    self.assertEqual(row[5], 0, "a body names its major: v5 does not take v%d's" % a)

    def test_v5_refuses_a_policy_evaluated_entry_that_the_event_types_of_v6_would_name(self) -> None:
        v5 = _validator(self.schemas, self.reg, 5)
        base = json.loads((FIXTURES / "valid" / "reconstruction.v5" / "grant_voided_with_payload.json").read_text())
        self.assertEqual(list(v5.iter_errors(base)), [])
        for where in ("timeline", "payloads"):
            body = json.loads(json.dumps(base))
            body[where][0]["event_type"] = "POLICY_EVALUATED"
            with self.subTest(where=where):
                self.assertNotEqual(list(v5.iter_errors(body)), [])


if __name__ == "__main__":
    unittest.main()
