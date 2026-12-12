import sqlite3
import tempfile
import unittest
from pathlib import Path

from scripts.release.release_lib.upgrade_catalog import seed_catalog, verify_catalog


class UpgradeCatalogTest(unittest.TestCase):
    def test_installer_catalog_at_both_historical_schema_boundaries(self):
        migrations = Path(__file__).resolve().parents[3] / 'backend/internal/storage/migrations'
        for version in ('0036', '0056'):
            with self.subTest(version=version), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp) / 'original media'
                db = sqlite3.connect(':memory:')
                self.addCleanup(db.close)
                db.execute('PRAGMA foreign_keys=ON')
                for script in sorted(migrations.glob('*.sql')):
                    db.executescript(script.read_text(encoding='utf8'))
                    if script.name[:4] == version:
                        seed_catalog(db, root)
                verify_catalog(db, root)
                db.execute('UPDATE playback_progress SET position_sec=0')
                with self.assertRaises(AssertionError):
                    verify_catalog(db, root)
