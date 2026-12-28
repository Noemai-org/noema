"""A1368: the bench envelope seed reads the columns the migrations leave, not the ones migration 0063 renamed.

`deploy/compose/gw1/seed-envelope.sh` selected `limit_minor` and `currency` from `exposure_envelope`; migration 0063 renamed the first to `limit_magnitude` and made the key `(tenant_id, unit)`, so the
one-shot died with exit 3 (a psql error under ON_ERROR_STOP) and the whole stack waited on it. This test reads the script and the migration; it runs no database. SYNTHETIC."""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "deploy" / "compose" / "gw1" / "seed-envelope.sh"
MIGRATION = ROOT / "services" / "core" / "migrations" / "0063_exposure_unit.sql"


class SeedEnvelope(unittest.TestCase):
    def test_it_names_no_column_that_migration_0063_renamed_or_made_legacy(self) -> None:
        sql = SCRIPT.read_text(encoding="utf-8")
        renamed = re.findall(r"RENAME COLUMN (\w+) TO (\w+)", MIGRATION.read_text(encoding="utf-8"))
        old = {a for a, b in renamed if "exposure_envelope" in MIGRATION.read_text(encoding="utf-8")} & {"limit_minor"}
        self.assertEqual(old, {"limit_minor"})  # the rename is still where this test reads it
        for column in old:
            self.assertNotIn(column, sql, column)
        self.assertNotRegex(sql, r"exposure_envelope WHERE[^;]*\bcurrency\b")  # currency is legacy (0063): the key is (tenant_id, unit)

    def test_it_reads_the_limit_and_the_unit_by_their_current_names(self) -> None:
        sql = SCRIPT.read_text(encoding="utf-8")
        self.assertIn("SELECT limit_magnitude FROM exposure_envelope WHERE tenant_id = :'tenant' AND unit = :'unit'", sql)


if __name__ == "__main__":
    unittest.main()
