"""Compile localized component installers and reject retired build targets."""
import tempfile
import subprocess
import unittest
from pathlib import Path
from unittest.mock import patch

from scripts.release.release_lib import windows_components as windows

ROOT = Path(__file__).resolve().parents[3]


class MigrationPackagingTests(unittest.TestCase):
    @unittest.skipUnless(windows._find_iscc(), 'Inno Setup is not installed')
    def test_real_compiler_accepts_all_localized_installers(self):
        """Compile the active component template and the separate legacy fixture."""
        with tempfile.TemporaryDirectory(prefix='curated-installer-compile-') as temporary:
            work = Path(temporary)
            payload = work / 'payload'
            payload.mkdir()
            (payload / 'curated.exe').write_bytes(b'compile-only fixture, never executed')
            (payload / 'curated.ico').write_bytes((ROOT / 'icon/curated-desktop.ico').read_bytes())
            values = {'APP_ID': 'Curated.CompileFixture', 'SOURCE': str(payload), 'EXE': 'curated.exe',
                      'PARAMS': '', 'MANAGED_DELETE': 'frontend-dist', 'LEGACY_CHECK': 'False',
                      'RUN_FLAGS': 'nowait postinstall skipifsilent', 'MIGRATION_HELPER': str(payload / 'curated.exe')}
            def compile_quietly(command, cwd):
                """Capture compiler diagnostics for assertion failures."""
                result = subprocess.run(command[:1] + ['/Q'] + command[1:], cwd=cwd, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            with patch.object(windows, '_run', side_effect=compile_quietly):
                for component in ('server', 'desktop'):
                    with self.subTest(component=component):
                        self.assertTrue(windows.compile_installer(ROOT, work, work, component, '9.0.0', values).is_file())
            legacy = (ROOT / 'scripts/release/windows/Curated.iss.tpl').read_text(encoding='utf-8')
            for key, value in {'WINDOWS_SUPPORT': str(ROOT / 'scripts/release/windows'), 'APP_VERSION': '9.0.0',
                               'APP_DIR': str(payload), 'OUTPUT_DIR': str(work), 'SETUP_BASENAME': 'legacy-fixture'}.items():
                legacy = legacy.replace(f'__{key}__', value)
            source = work / 'legacy.iss'
            source.write_text(legacy, encoding='utf-8-sig')
            compile_quietly([str(windows._find_iscc()), str(source)], ROOT)

    def test_retired_target_is_rejected_before_compilation_or_packaging(self):
        """Do not invoke Windows tools or create output for an obsolete build request."""
        with tempfile.TemporaryDirectory() as temporary, patch.object(windows, '_find_iscc') as compiler:
            output = Path(temporary) / 'output'
            with self.assertRaises(ValueError):
                windows.compile_installer(ROOT, Path(temporary), output, 'full', '1.7.3', {})
            with self.assertRaises(ValueError):
                windows.package_windows(ROOT, output, 'full')
            compiler.assert_not_called()
            self.assertFalse(output.exists())
