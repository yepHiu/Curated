import json
import os
from pathlib import Path
import plistlib
import struct
import tempfile
import unittest
from unittest.mock import patch

from scripts.release.release_lib.macos_desktop import compile_app_icon, stage_app, mac_artifact_names, package_macos_desktop
from scripts.release import cd_release as cd


class MacDesktopTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)

    def write(self, name, data=b'fixture'):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        return path

    @patch("scripts.release.release_lib.macos_desktop.stage_native", return_value={"minimumMacOS": "15.0"})
    def test_standalone_bundle_contains_only_client_assets(self, native):
        runtime = 'node_modules/electron/dist/'
        binary = self.write(runtime + 'Electron.app/Contents/MacOS/Electron')
        binary.chmod(0o755)
        self.write(runtime + 'Electron.app/Contents/Info.plist', plistlib.dumps({'CFBundleIdentifier': 'com.github.Electron'}))
        self.write(runtime + 'Electron.app/Contents/Resources/default_app.asar')
        self.write(runtime + 'Electron.app/Contents/Resources/en.lproj/locale.pak')
        self.write(runtime + 'Electron.app/Contents/Resources/zh_CN.lproj/locale.pak')
        self.write(runtime + 'Electron.app/Contents/Resources/fr.lproj/locale.pak')
        self.write(runtime + 'Electron.app/Contents/Frameworks/Electron Framework.framework/Versions/A/Resources/ja.lproj/locale.pak')
        self.write(runtime + 'Electron.app/Contents/Frameworks/Electron Framework.framework/Versions/A/Resources/de.lproj/locale.pak')
        self.write(runtime + 'LICENSE')
        self.write(runtime + 'LICENSES.chromium.html')
        for name in ('assets/shared.js', 'launcher/index.html', 'launcher-preload.cjs', 'main.js', 'preload.cjs', 'connections.html', 'connections-preload.cjs', 'connections-ui.js', 'connections.css', 'connections-tokens.css',
                     'native-player-macos.node', 'playback-preload.cjs', 'player/index.html'):
            self.write('electron-dist/' + name)
        self.write('electron-dist/main.js.map')
        self.write('electron-dist/native-player-host.exe')
        self.write('electron-dist/desktop-release.json', b'{"distribution":"legacy"}')
        self.write('public/Curated-desktop-icon.png', b'white desktop icon')
        self.write('public/Curated-desktop-icon-macos.png', b'white desktop dock icon')
        self.write('public/Curated-icon.png', b'dark server icon')
        self.write('LICENSE')
        self.write('backend/runtime/curated.db')
        self.write('frontend-dist/index.html')
        self.write('backend/third_party/ffmpeg/bin/ffmpeg')
        app = self.root / 'out/Curated Desktop.app'
        stage_app(self.root, app, '0.1.0', '20260927.000000')
        payload = app / 'Contents/Resources/app'
        self.assertEqual((payload / 'public/Curated-desktop-icon.png').read_bytes(), b'white desktop icon')
        self.assertFalse((payload / 'public/Curated-desktop-icon-macos.png').exists())
        self.assertFalse((payload / 'public/Curated-icon.png').exists())
        metadata = json.loads((payload / 'electron-dist/desktop-release.json').read_text())
        self.assertEqual(metadata['distribution'], 'desktop')
        self.assertEqual(metadata['updateFeed'], 'https://raw.githubusercontent.com/yepHiu/Curated/release-channels/desktop.json')
        self.assertEqual(metadata['version'], '0.1.0')
        self.assertEqual(json.loads((self.root / 'electron-dist/desktop-release.json').read_text())['distribution'], 'legacy')
        self.assertEqual({p.name for p in payload.iterdir()}, {'package.json', 'electron-dist', 'public'})
        self.assertFalse((payload / 'electron-dist/main.js.map').exists())
        self.assertFalse((payload / 'electron-dist/native-player-host.exe').exists())
        self.assertTrue((payload / 'electron-dist/native-player-macos.node').is_file())
        self.assertTrue((payload / 'electron-dist/player/index.html').is_file())
        native.assert_called_once_with(payload, self.root / 'scripts/release/native-player/macos-arm64-production.json')
        self.assertFalse((app / 'Contents/Resources/default_app.asar').exists())
        self.assertTrue((app / 'Contents/Resources/en.lproj').is_dir())
        self.assertTrue((app / 'Contents/Resources/zh_CN.lproj').is_dir())
        self.assertFalse((app / 'Contents/Resources/fr.lproj').exists())
        self.assertTrue((app / 'Contents/Frameworks/Electron Framework.framework/Versions/A/Resources/ja.lproj').is_dir())
        self.assertFalse((app / 'Contents/Frameworks/Electron Framework.framework/Versions/A/Resources/de.lproj').exists())
        # Windows does not preserve POSIX executable bits in this fixture.
        if os.name != 'nt':
            self.assertEqual((app / 'Contents/MacOS/Curated Desktop').stat().st_mode & 0o777, 0o755)
        with (app / 'Contents/Info.plist').open('rb') as stream:
            info = plistlib.load(stream)
        self.assertEqual(info['CFBundleIdentifier'], 'com.curated.desktop')
        self.assertEqual(info['CFBundleExecutable'], 'Curated Desktop')
        self.assertEqual(info['LSMinimumSystemVersion'], '15.0')
        with self.assertRaises(FileExistsError):
            stage_app(self.root, app, '0.1.0', '20260927.000000')

    def test_mac_icon_uses_the_shared_mark_and_full_resolution_dock_export(self):
        root = Path(__file__).resolve().parents[3]
        self.assertEqual((root / 'icon/curated.icon/Assets/curated-mark.png').read_bytes(),
                         (root / 'icon/curated-mark.png').read_bytes())
        png = (root / 'public/Curated-desktop-icon-macos.png').read_bytes()
        self.assertEqual(struct.unpack('>II', png[16:24]), (1024, 1024))
        self.assertEqual(png[25], 6)  # RGBA

    @patch('scripts.release.release_lib.macos_desktop._run')
    @patch('subprocess.check_output')
    def test_composer_preserves_bundle_metadata_and_sets_native_icon_name(self, output, run):
        output.return_value = str(self.root / 'Developer')
        (self.root / 'Applications/Icon Composer.app').mkdir(parents=True)
        app = self.root / 'Test.app'
        info = self.write('Test.app/Contents/Info.plist', plistlib.dumps({'LSMinimumSystemVersion': '15.0'}))
        self.write('Test.app/Contents/Resources/curated.icns')
        self.write('Test.app/Contents/Resources/Assets.car')
        self.write('icon-info.plist', plistlib.dumps({'CFBundleIconName': 'curated', 'CFBundleIconFile': 'curated'}))
        compile_app_icon(self.root, app, self.root)
        run.assert_called_once()
        self.assertEqual(run.call_args.args[0][:2], ['xcrun', 'actool'])
        metadata = plistlib.loads(info.read_bytes())
        self.assertEqual(metadata['CFBundleIconName'], 'curated')
        self.assertEqual(metadata['LSMinimumSystemVersion'], '15.0')

    @patch('scripts.release.release_lib.macos_desktop._run')
    @patch('subprocess.check_output')
    def test_older_toolchain_builds_icns_from_default_export(self, output, run):
        output.return_value = str(self.root / 'CommandLineTools')
        compile_app_icon(self.root, self.root / 'Test.app', self.root)
        self.assertIn(str(self.root / 'public/Curated-desktop-icon-macos.png'), run.call_args_list[0].args[0])
        self.assertEqual(run.call_args.args[0][0], 'iconutil')

    def test_rejects_intel_or_non_macos_hosts(self):
        for system, machine in [('Darwin', 'x86_64'), ('Linux', 'arm64')]:
            with patch('platform.system', return_value=system), patch('platform.machine', return_value=machine), self.assertRaises(RuntimeError):
                package_macos_desktop(self.root, self.root / 'out')

    def test_existing_production_package_is_not_overwritten(self):
        self.write('scripts/release/versions/desktop.json', b'{"schema":1,"current":{"major":0,"minor":1,"patch":0}}')
        original = self.write('out/' + mac_artifact_names('0.1.0')[0], b'keep existing package')
        with patch('platform.system', return_value='Darwin'), patch('platform.machine', return_value='arm64'), self.assertRaises(FileExistsError):
            package_macos_desktop(self.root, self.root / 'out')
        self.assertEqual(original.read_bytes(), b'keep existing package')

    def mac_fixture(self):
        self.write('scripts/release/versions/desktop.json', b'{"schema":1,"current":{"major":0,"minor":1,"patch":0}}')
        manifest = {'schema':1, 'component':'desktop', 'version':'0.1.0', 'platform':'macos', 'arch':'arm64', 'distribution':'desktop', 'sourceCommit':'abc', 'artifacts':[]}
        for name in mac_artifact_names('0.1.0'):
            path = self.write('mac/' + name)
            manifest['artifacts'].append({'fileName':name, 'sha256':cd.sha256(path)})
        self.write('mac/desktop-macos.json', json.dumps(manifest).encode())
        metadata = {'version':'1.5.9', 'tag':'v1.5.9', 'commit':'abc'}
        for name in cd.artifact_names('1.5.9'):
            self.write('out/assets/' + name)
        self.write('out/assets/release.json', json.dumps({'version':'1.5.9', 'sourceCommit':'abc'}).encode())
        assets = self.root / 'out/assets'
        self.write('out/assets/SHA256SUMS.txt', ''.join(f'{cd.sha256(assets / name)}  {name}\n' for name in cd.artifact_names('1.5.9')).encode())
        return manifest, metadata

    def test_merges_both_platforms_and_generates_combined_checksums(self):
        _, metadata = self.mac_fixture()
        result = cd.merge_macos(self.root, self.root / 'out', self.root / 'mac', metadata)
        cd.verify_staged(self.root / 'out', result)
        self.assertEqual(result['desktopVersion'], '0.1.0')
        assets = self.root / 'out/assets'
        self.assertEqual(len(list(assets.iterdir())), 7)
        checksums = (assets / 'SHA256SUMS.txt').read_text()
        for name in [*cd.artifact_names('1.5.9'), *mac_artifact_names('0.1.0'), 'desktop-macos.json']:
            self.assertIn(f'{cd.sha256(assets / name)}  {name}', checksums)

    def test_mismatched_commit_architecture_and_corrupt_packages_block_publication(self):
        manifest, metadata = self.mac_fixture()
        for field, value in [('sourceCommit','wrong'), ('arch','x64'), ('version','0.2.0')]:
            bad = {**manifest, field:value}
            self.write('mac/desktop-macos.json', json.dumps(bad).encode())
            with self.assertRaises(ValueError):
                cd.merge_macos(self.root, self.root / 'out', self.root / 'mac', metadata)
        self.write('mac/desktop-macos.json', json.dumps(manifest).encode())
        self.write('mac/' + mac_artifact_names('0.1.0')[0], b'corruption')
        with self.assertRaisesRegex(ValueError, 'checksum'):
            cd.merge_macos(self.root, self.root / 'out', self.root / 'mac', metadata)


class DMGLayoutTests(unittest.TestCase):
    def test_real_items_and_retina_artwork_fit_fixed_window(self):
        from scripts.release.release_lib.macos_desktop import dmg_settings
        root = Path(__file__).resolve().parents[3]
        app = root / '.workspace/fixture/Curated Desktop.app'
        settings = dmg_settings(root, app)
        self.assertEqual(settings['format'], 'ULMO')
        self.assertEqual(settings['files'], [str(app)])
        self.assertEqual(settings['symlinks'], {'Applications': '/Applications'})
        self.assertEqual(settings['default_view'], 'icon-view')
        self.assertEqual(settings['hide_extensions'], [])  # no FinderInfo on signed bundle
        width, frame_height = settings['window_rect'][1]
        height = frame_height - 48  # room for native title/path bars
        for name, factor in [('background.png', 1), ('background@2x.png', 2)]:
            raw = (root / 'scripts/release/macos' / name).read_bytes()
            self.assertEqual(raw[:8], b'\x89PNG\r\n\x1a\n')
            self.assertEqual(struct.unpack('>II', raw[16:24]), (width * factor, height * factor))
        radius = settings['icon_size'] / 2
        for x, y in settings['icon_locations'].values():
            self.assertGreater(x - radius, 0)
            self.assertLess(x + radius, width)
            self.assertGreater(y - radius, 160)  # instruction area stays clear
            self.assertLess(y + radius + 35, 352)  # native filename stays above footer

    def test_styled_dmg_never_overwrites_an_existing_artifact(self):
        from scripts.release.release_lib.macos_desktop import build_styled_dmg
        with tempfile.TemporaryDirectory() as directory:
            destination = Path(directory) / 'existing.dmg'
            destination.write_bytes(b'previous production artifact')
            with self.assertRaises(FileExistsError):
                build_styled_dmg(Path(directory), Path(directory) / 'app', destination)
            self.assertEqual(destination.read_bytes(), b'previous production artifact')
