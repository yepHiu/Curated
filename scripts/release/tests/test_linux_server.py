import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

from scripts.release.release_lib import linux_server
from scripts.release.release_lib.batches import affected
from scripts.release.release_lib.payloads import stage_web


class LinuxServerTests(unittest.TestCase):
    def test_excludes_desktop_sources_before_build(self):
        linux_server.verify_dependencies('curated-backend/internal/nativeplayer presets.go')
        for source in ('desktop tray.go', 'launchprofile profile.go', 'appupdate service.go',
                       'nativeplayer launcher.go', 'assets service.go curated.ico', 'app stdio_commands.go'):
            with self.subTest(source=source), self.assertRaises(ValueError):
                linux_server.verify_dependencies('curated-backend/internal/' + source)

    def test_release_ownership(self):
        self.assertEqual(affected('deploy/linux/lifecycle_smoke.py'), set())
        for path in ('deploy/linux/Dockerfile', 'deploy/linux/compose.yaml', 'deploy/linux/compose.intel.yaml',
                     'scripts/release/release_lib/linux_server.py'):
            self.assertEqual(affected(path), {'server'})
        for path in ('scripts/build/desktop-main.mjs', 'vite.desktop-release.config.ts'):
            self.assertEqual(affected(path), {'desktop'})

    def test_refuse_mock_and_foreign_runtime(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'assets').mkdir()
            (root / 'index.html').touch()
            (root / 'bundle-analysis.json').write_text('{"mode":"mock"}')
            with self.assertRaisesRegex(ValueError, 'VITE_USE_WEB_API'):
                stage_web(root, root / 'output')
            (root / 'bundle-analysis.json').write_text('{"mode":"web"}')
            (root / 'assets/engine.dll').touch()
            with self.assertRaisesRegex(ValueError, 'Unexpected Web asset'):
                stage_web(root, root / 'output')

    def test_native_archive_and_docker_share_only_runtime(self):
        repo = linux_server.get_repo_root()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            web = root / 'web'
            (web / 'assets').mkdir(parents=True)
            (web / 'bundle-analysis.json').write_text('{"mode":"web"}')
            for name in ('index.html', 'icons.svg', 'Curated-icon.png',
                         'Curated-desktop-icon.png', 'assets/client.js', 'assets/client.js.map',
                         'assets/dictionary.json'):
                (web / name).write_text(name)

            def fake_build(command, *, env, **kwargs):
                self.assertEqual((env['GOOS'], env['GOARCH'], env['CGO_ENABLED']), ('linux', arch, '0'))
                self.assertIn('release,headless', command)
                self.assertIn('-trimpath', command)
                self.assertNotIn('windowsgui', ' '.join(command))
                self.assertEqual(command[-1], './cmd/curated')
                Path(command[command.index('-o') + 1]).write_text('server')

            for arch in linux_server.ARCHES:
                out = root / arch
                with patch.object(linux_server.subprocess, 'check_output', return_value=''), \
                     patch.object(linux_server.subprocess, 'run', side_effect=fake_build) as build:
                    archive = linux_server.package(repo, arch, web, out)
                    build.assert_called_once()
                with tarfile.open(archive) as tar:
                    names = {entry.name for entry in tar if entry.isfile()}
                expected = {'curated', 'LICENSE-Curated.txt', 'frontend-dist/index.html',
                            'frontend-dist/Curated-icon.png', 'frontend-dist/icons.svg',
                            'frontend-dist/assets/client.js', 'frontend-dist/assets/dictionary.json'}
                self.assertEqual(names, {'curated-server/' + name for name in expected})
                context = out / 'context'
                self.assertEqual({p.relative_to(context).as_posix() for p in context.rglob('*') if p.is_file()},
                                 expected | {'container.json'})
                config = json.loads((context / 'container.json').read_text())
                self.assertTrue(config['lanEnabled'])
                self.assertFalse(config['organizeLibrary'])
                self.assertFalse(config['discoveryEnabled'])
                compose = (out / 'compose.yaml').read_text()
                self.assertNotIn('CURATED_IMAGE', compose)
                self.assertIn('127.0.0.1:', compose)
                self.assertIn('read_only: true', compose)
                self.assertNotIn('renderD', compose)
                override = out / 'compose.intel.yaml'
                self.assertEqual(override.exists(), arch == 'amd64')
                if override.exists():
                    content = override.read_text()
                    self.assertIn('CURATED_RENDER_GID:?', content)
                    self.assertIn('CURATED_INTEL_RENDER_NODE:-/dev/dri/renderD128', content)
                    self.assertNotIn('privileged:', content)
                    intel_config = json.loads(content.split('content: |', 1)[1])
                    self.assertEqual(intel_config.pop('player'), {
                        'hardwareDecode': True, 'streamPushEnabled': True, 'hardwareEncoder': 'auto',
                    })
                    self.assertEqual(intel_config, config)
                with self.assertRaises(FileExistsError):
                    linux_server.package(repo, arch, web, out)
