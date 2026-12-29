"""Cross-platform tests for Windows Inno Setup templates, assets, locale pruning and PE patching."""
from __future__ import annotations

import os
from pathlib import Path
import re
import struct
import tempfile
import unittest
from unittest.mock import patch

from scripts.release.release_lib import windows_components as wc

ROOT = Path(__file__).resolve().parents[3]
WIN_DIR = ROOT / 'scripts/release/windows'


class WindowsPackagingTests(unittest.TestCase):
    def test_languages_iss_has_aligned_en_zh_ja_custom_messages(self):
        text = (WIN_DIR / 'Languages.iss').read_text(encoding='utf-8')
        self.assertIn('Name: "english"', text)
        self.assertIn('Name: "chinesesimp"', text)
        self.assertIn('Name: "japanese"', text)
        by_lang: dict[str, set[str]] = {'english': set(), 'chinesesimp': set(), 'japanese': set()}
        for line in text.splitlines():
            match = re.match(r'^(english|chinesesimp|japanese)\.([A-Za-z0-9_]+)=', line.strip())
            if match:
                by_lang[match.group(1)].add(match.group(2))
        self.assertGreater(len(by_lang['english']), 25)
        self.assertEqual(by_lang['english'], by_lang['chinesesimp'])
        self.assertEqual(by_lang['english'], by_lang['japanese'])

    def test_wizard_bmp_assets_exist_and_are_24bit_bmp(self):
        for name, expected_size in (('wizard-large.bmp', (164, 314)), ('wizard-small.bmp', (55, 58))):
            path = WIN_DIR / 'assets' / name
            self.assertTrue(path.is_file(), f'Missing {path}')
            header = path.read_bytes()[:30]
            self.assertEqual(header[:2], b'BM')
            width, height, planes, bpp = struct.unpack_from('<iiHH', header, 18)
            self.assertEqual((width, abs(height)), expected_size)
            self.assertEqual(planes, 1)
            self.assertEqual(bpp, 24)

    def test_component_and_full_templates_render_cleanly_with_expected_directives(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp) / 'work'
            out = Path(tmp) / 'out'
            work.mkdir()
            out.mkdir()
            for component, extra in (
                ('server', {
                    'APP_ID': 'Curated.Server', 'SOURCE': 'C:\\src', 'EXE': 'curated.exe',
                    'PARAMS': '-mode tray', 'MANAGED_DELETE': 'frontend-dist',
                    'LEGACY_CHECK': 'True', 'RUN_FLAGS': 'nowait postinstall skipifsilent',
                    'MIGRATION_HELPER': 'C:\\helper.exe',
                }),
                ('desktop', {
                    'APP_ID': 'Curated.Desktop', 'SOURCE': 'C:\\src', 'EXE': 'Curated Desktop.exe',
                    'PARAMS': '', 'MANAGED_DELETE': 'resources\\app',
                    'LEGACY_CHECK': 'False', 'RUN_FLAGS': 'nowait postinstall skipifsilent',
                    'MIGRATION_HELPER': 'C:\\helper.exe',
                }),
                ('full', {
                    'SERVER_INSTALLER': 'C:\\s.exe', 'DESKTOP_INSTALLER': 'C:\\d.exe',
                    'MIGRATION_HELPER': 'C:\\helper.exe',
                    'SERVER_VERSION': '1.7.4', 'DESKTOP_VERSION': '0.2.2',
                }),
            ):
                expected_out = out / wc.artifact_name(component, '1.0.0', 'windows', 'x64', 'exe')

                def fake_run(cmd, cwd):
                    expected_out.write_bytes(b'MZ')

                with patch.object(wc, '_find_iscc', return_value=Path('ISCC.exe')), \
                     patch.object(wc, '_run', side_effect=fake_run):
                    wc.compile_installer(ROOT, work, out, component, '1.0.0', extra)

                rendered = (work / f'{component}.iss').read_text(encoding='utf-8-sig')
                self.assertNotRegex(rendered, r'__[A-Z_]+__')
                self.assertIn('WizardImageFile=', rendered)
                self.assertIn('WizardSmallImageFile=', rendered)
                self.assertIn('VersionInfoVersion=1.0.0', rendered)
                if component == 'full':
                    self.assertIn('Compression=none', rendered)
                    self.assertIn('Flags: dontcopy nocompression', rendered)
                    self.assertIn('SetupMutex=Curated.Setup.Curated.Full', rendered)
                    self.assertIn('SetupIconFile=', rendered)
                    self.assertIn('function PrepareToInstall', rendered)
                    self.assertIn("CloseApproved := MsgBox(CustomMessage('FullCloseQuestion')", rendered)
                    self.assertIn('MB_YESNO or MB_DEFBUTTON2', rendered)
                    self.assertIn("CloseApproved := ExpandConstant('{param:CLOSECURATED|0}') = '1'", rendered)
                    self.assertIn('if CloseApproved then', rendered)
                    self.assertEqual(rendered.count('/CLOSECURATED=1'), 1)
                else:
                    self.assertIn('Name: "desktopicon"', rendered)
                    self.assertIn('function InitializeUninstall: Boolean;', rendered)
                    self.assertNotIn('uninsdeletevalue', rendered.lower())
                    self.assertNotIn('RegGetValueNames', rendered)
                    self.assertIn("ValueName := 'com.curated.desktop'", rendered)
                    self.assertIn('CompareText(Command, Expected) = 0', rendered)
                    if component == 'server':
                        self.assertIn('Check: CanOfferAutoStart', rendered)
                        self.assertIn("Result := True and (InstalledVersion = '')", rendered)
                        self.assertIn("RunHelper('enable-login')", rendered)
                        self.assertIn('Name: "autostart"', rendered)
                    else:
                        self.assertNotIn('Name: "autostart"', rendered)

    def test_prune_electron_locales_keeps_only_supported_languages(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp)
            locales = dest / 'locales'
            locales.mkdir()
            for name in ('en-US.pak', 'zh-CN.pak', 'zh-TW.pak', 'ja.pak', 'fr.pak', 'de.pak', 'es.pak'):
                (locales / name).write_bytes(b'pak')
            wc._prune_electron_locales(dest)
            remaining = {p.name for p in locales.iterdir()}
            self.assertEqual(remaining, {'en-US.pak', 'zh-CN.pak', 'zh-TW.pak', 'ja.pak'})

    def test_patch_windows_exe_metadata_invokes_rcedit_and_enforces_requirement(self):
        with tempfile.TemporaryDirectory() as tmp:
            exe = Path(tmp) / 'Curated Desktop.exe'
            ico = Path(tmp) / 'curated.ico'
            rcedit = Path(tmp) / 'rcedit-x64.exe'
            exe.write_bytes(b'MZ')
            ico.write_bytes(b'ICO')
            rcedit.write_bytes(b'MZ')
            with patch.dict(os.environ, {'CURATED_RCEDIT_PATH': str(rcedit)}, clear=False), \
                 patch.object(wc, '_run') as run_mock:
                patched = wc._patch_windows_exe_metadata(exe, ico, '0.2.3', 'Curated Desktop', 'Curated Desktop Client')
                self.assertTrue(patched)
                cmd = run_mock.call_args[0][0]
                self.assertEqual(cmd[0], str(rcedit))
                self.assertIn('--set-icon', cmd)
                self.assertIn('0.2.3.0', cmd)
                self.assertIn('Curated Desktop', cmd)

            with patch.dict(os.environ, {'CURATED_RCEDIT_PATH': '', 'CURATED_REQUIRE_RCEDIT': '1'}, clear=False), \
                 patch.object(wc.shutil, 'which', return_value=None):
                with self.assertRaises(FileNotFoundError):
                    wc._patch_windows_exe_metadata(exe, ico, '0.2.3', 'Curated Desktop', 'Curated Desktop Client')


if __name__ == '__main__':
    unittest.main()
