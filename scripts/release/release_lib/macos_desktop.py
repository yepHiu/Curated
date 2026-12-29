"""Build the standalone Apple Silicon Desktop using the locked Electron runtime."""
from __future__ import annotations

import hashlib
import json
import os
import platform
import plistlib
import shutil
import subprocess
import tempfile
from pathlib import Path

from .build_steps import _run, utc_build_stamp
from .payloads import stage_electron
from .components import artifact_name
from .git_utils import resolve_commit
from .versioning import format_version, read_version_state
from .macos_native import (
    LOCK,
    mac_source_asset_name,
    stage as stage_native,
    stage_sources as stage_native_sources,
    validate_bundle,
)

ALLOWED_MAC_LPROJ = frozenset({
    'base.lproj',
    'en.lproj',
    'en_gb.lproj',
    'zh_cn.lproj',
    'zh_tw.lproj',
    'ja.lproj',
})


def _prune_electron_locales(app: Path) -> None:
    """Keep only UI languages supported by Curated to reduce macOS Desktop bundle size."""
    resource_dirs = (
        app / 'Contents/Resources',
        app / 'Contents/Frameworks/Electron Framework.framework/Versions/A/Resources',
    )
    for directory in resource_dirs:
        if not directory.is_dir():
            continue
        for entry in directory.iterdir():
            if entry.is_dir() and entry.name.lower().endswith('.lproj') and entry.name.lower() not in ALLOWED_MAC_LPROJ:
                shutil.rmtree(entry)


def desktop_version(root: Path) -> str:
    return format_version(read_version_state(root / 'scripts/release/versions/desktop.json')['current'])


def mac_artifact_names(version: str) -> list[str]:
    return [artifact_name('desktop', version, 'macos', 'arm64', fmt) for fmt in ('dmg', 'zip')]


def stage_app(root: Path, app: Path, version: str, stamp: str, *, source_asset: dict | None = None) -> None:
    runtime = root / 'node_modules/electron/dist/Electron.app'
    if not runtime.is_dir():
        raise FileNotFoundError('Install the macOS arm64 Electron runtime before packaging')
    if app.exists():
        raise FileExistsError(app)
    # Preserve framework symlinks and executable modes.
    shutil.copytree(runtime, app, symlinks=True)
    _prune_electron_locales(app)
    contents = app / 'Contents'
    resources = contents / 'Resources'
    payload = resources / 'app'
    payload.mkdir()
    stage_electron(root / 'electron-dist', payload / 'electron-dist', 'macos')
    native = (stage_native(payload, root / LOCK, source_asset=source_asset)
              if source_asset is not None else stage_native(payload, root / LOCK))
    metadata = {'schema': 1, 'version': version, 'buildStamp': stamp,
                'distribution': 'desktop', 'updateFeed': 'https://raw.githubusercontent.com/yepHiu/Curated/release-channels/desktop.json'}
    (payload / 'electron-dist/desktop-release.json').write_text(json.dumps(metadata, indent=2) + '\n')
    (payload / 'package.json').write_text(json.dumps({
        'name': 'curated-desktop', 'productName': 'Curated Desktop', 'version': version,
        'type': 'module', 'main': 'electron-dist/main.js',
    }, indent=2) + '\n')
    (payload / 'public').mkdir()
    shutil.copy2(root / 'public/Curated-desktop-icon.png', payload / 'public')
    shutil.copy2(root / 'LICENSE', resources / 'LICENSE-Curated.txt')
    for name in ('LICENSE', 'LICENSES.chromium.html'):
        shutil.copy2(root / 'node_modules/electron/dist' / name, resources / f'Electron-{name}')
    default_app = resources / 'default_app.asar'
    if default_app.exists():
        default_app.unlink()
    executable = contents / 'MacOS/Electron'
    executable.rename(contents / 'MacOS/Curated Desktop')
    info_path = contents / 'Info.plist'
    with info_path.open('rb') as stream:
        info = plistlib.load(stream)
    info.update(CFBundleExecutable='Curated Desktop', CFBundleName='Curated Desktop',
                CFBundleDisplayName='Curated Desktop', CFBundleIdentifier='com.curated.desktop',
                CFBundleShortVersionString=version, CFBundleVersion=version,
                CFBundleIconFile='curated.icns', NSHighResolutionCapable=True,
                LSMinimumSystemVersion=native['minimumMacOS'])
    with info_path.open('wb') as stream:
        plistlib.dump(info, stream)


def compile_app_icon(root: Path, app: Path, work: Path) -> None:
    resources = app / 'Contents/Resources'
    developer = Path(subprocess.check_output(['xcode-select', '-p'], text=True).strip())
    if (developer.parent / 'Applications/Icon Composer.app').is_dir():
        info_path = app / 'Contents/Info.plist'
        info = plistlib.loads(info_path.read_bytes())
        partial = work / 'icon-info.plist'
        _run(['xcrun', 'actool', '--compile', str(resources), '--app-icon', 'curated',
              '--platform', 'macosx', '--minimum-deployment-target', info['LSMinimumSystemVersion'],
              '--output-partial-info-plist', str(partial), str(root / 'icon/curated.icon')], cwd=root)
        # The catalog supplies layered appearances, the ICNS also serves the DMG.
        if not all((resources / name).is_file() for name in ('Assets.car', 'curated.icns')):
            raise RuntimeError('Incomplete macOS app icon compilation')
        info.update(plistlib.loads(partial.read_bytes()))
        info_path.write_bytes(plistlib.dumps(info))
        return

    # Older Xcode and Command Line Tools builds use the default Composer export.
    iconset = work / 'curated.iconset'
    iconset.mkdir()
    for size in (16, 32, 128, 256, 512):
        for scale in (1, 2):
            name = f'icon_{size}x{size}' + ('@2x' if scale == 2 else '') + '.png'
            _run(['sips', '-z', str(size * scale), str(size * scale),
                  str(root / 'public/Curated-desktop-icon-macos.png'), '--out', str(iconset / name)], cwd=root)
    _run(['iconutil', '-c', 'icns', str(iconset), '-o', str(resources / 'curated.icns')], cwd=root)


def dmg_settings(root: Path, app: Path) -> dict:
    """Use real Finder items; all decoration lives in a hidden Retina background."""
    return {
        # ULMO (LZMA) is natively supported since macOS 10.15 (minimumMacOS is 15.0)
        # and compresses Electron/dylib binaries much better than UDZO (zlib).
        'format': 'ULMO', 'filesystem': 'HFS+',
        'files': [str(app)], 'symlinks': {'Applications': '/Applications'},
        'icon': str(app / 'Contents/Resources/curated.icns'),
        'background': str(root / 'scripts/release/macos/background.png'),
        'window_rect': ((160, 120), (680, 488)),
        'default_view': 'icon-view', 'include_icon_view_settings': True,
        'include_list_view_settings': False,
        'icon_locations': {'Curated Desktop.app': (190, 244), 'Applications': (490, 244)},
        'icon_size': 104, 'text_size': 13, 'label_pos': 'bottom',
        # SetFile extension-hiding adds FinderInfo to the signed app and breaks
        # strict codesign validation. Leave the app metadata untouched.
        'arrange_by': None, 'hide_extensions': [],
        'show_status_bar': False, 'show_tab_view': False, 'show_toolbar': False,
        'show_pathbar': False, 'show_sidebar': False,
    }


def build_styled_dmg(root: Path, app: Path, destination: Path) -> None:
    if destination.exists():
        raise FileExistsError(destination)
    from dmgbuild import build_dmg
    for name in ('background.png', 'background@2x.png'):
        if not (root / 'scripts/release/macos' / name).is_file():
            raise FileNotFoundError(f'Missing DMG artwork: {name}')
    build_dmg(str(destination), 'Curated Desktop', settings=dmg_settings(root, app))


def verify_styled_dmg(root: Path, destination: Path) -> None:
    """Inspect the mounted artifact itself, including Finder layout and real items."""
    from ds_store import DSStore
    with tempfile.TemporaryDirectory(prefix='curated-dmg-verify-') as temporary:
        mount = Path(temporary) / 'volume'
        mount.mkdir()
        _run(['hdiutil', 'attach', '-readonly', '-nobrowse', '-mountpoint', str(mount),
              str(destination)], cwd=root)
        try:
            if not (mount / 'Curated Desktop.app/Contents/MacOS/Curated Desktop').is_file():
                raise ValueError('DMG is missing its application')
            if not (mount / 'Applications').is_symlink() or (mount / 'Applications').readlink() != Path('/Applications'):
                raise ValueError('DMG Applications link is invalid')
            if not (mount / '.background.tiff').is_file() or not (mount / '.VolumeIcon.icns').is_file():
                raise ValueError('DMG artwork is missing')
            expected = dmg_settings(root, mount / 'Curated Desktop.app')
            with DSStore.open(str(mount / '.DS_Store'), 'r') as store:
                if store['.']['icvl'] != (b'type', b'icnv'):
                    raise ValueError('DMG must open in icon view')
                options = store['.']['icvp']
                if options['backgroundType'] != 2 or not options.get('backgroundImageAlias'):
                    raise ValueError('DMG background is not bound to Finder')
                if options['iconSize'] != expected['icon_size'] or options['arrangeBy'] != 'none':
                    raise ValueError('DMG icon layout is invalid')
                for name, location in expected['icon_locations'].items():
                    if store[name]['Iloc'] != location:
                        raise ValueError(f'DMG item moved: {name}')
                (x, y), (width, height) = expected['window_rect']
                bounds = '{{%d, %d}, {%d, %d}}' % (x, y, width, height)
                if store['.']['bwsp']['WindowBounds'] != bounds:
                    raise ValueError('DMG window bounds are invalid')
            _run(['codesign', '--verify', '--deep', '--strict', str(mount / 'Curated Desktop.app')], cwd=root)
        finally:
            _run(['hdiutil', 'detach', str(mount)], cwd=root)


def package_macos_desktop(root: Path, output: Path, *, release_tag: str | None = None) -> Path:
    if platform.system() != 'Darwin' or platform.machine() != 'arm64':
        raise RuntimeError('macOS Desktop packaging requires an Apple Silicon macOS host')
    version = desktop_version(root)
    names = mac_artifact_names(version)
    tag = release_tag or os.environ.get('RELEASE_TAG', '').strip() or None
    output = output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    # Never overwrite existing production packages, even on a same-version rebuild.
    reserved = [*names, 'desktop-macos.json']
    if tag:
        reserved.append(mac_source_asset_name(version))
    for name in reserved:
        if (output / name).exists():
            raise FileExistsError(f'Release artifact already exists: {output / name}')
    try:
        import dmgbuild  # noqa: F401 -- fail before building app/ZIP if not installed
    except ImportError as error:
        raise RuntimeError('Install macOS packaging dependencies in this Python environment: '
                           'python -m pip install -r scripts/release/macos/requirements.txt') from error
    _run(['pnpm', 'build:desktop:release'], cwd=root)
    stamp = utc_build_stamp()
    native_sources = None
    if tag:
        configured_bundle = Path(os.environ.get('CURATED_NATIVE_MAC_BUNDLE', ''))
        if not configured_bundle.is_absolute():
            raise ValueError('Mac Desktop requires an absolute prepared CURATED_NATIVE_MAC_BUNDLE')
        native_sources = stage_native_sources(configured_bundle, output, version, tag, root / LOCK)
        native_sources['sourceCommit'] = resolve_commit(root, 'HEAD')
    with tempfile.TemporaryDirectory(prefix='curated-desktop-macos-') as temporary:
        work = Path(temporary)
        volume = work / 'volume'
        volume.mkdir()
        app = volume / 'Curated Desktop.app'
        stage_app(root, app, version, stamp, source_asset=native_sources)
        binary = app / 'Contents/MacOS/Curated Desktop'
        arch = subprocess.check_output(['lipo', '-archs', str(binary)], text=True).strip()
        if arch != 'arm64':
            raise ValueError(f'Expected arm64 Electron, got {arch}')
        compile_app_icon(root, app, work)
        # Ad-hoc signing supports arm64 execution; this is not Developer ID signing/notarization.
        _run(['codesign', '--force', '--deep', '--sign', '-', str(app)], cwd=root)
        _run(['codesign', '--verify', '--deep', '--strict', str(app)], cwd=root)
        # codesign may rewrite Mach-O signatures. Re-seal only runtime hashes after
        # signing, then sign the outer bundle again to include the final manifest.
        native_directory = app / 'Contents/Resources/app/native-player-macos'
        native_manifest = json.loads((native_directory / 'engine-manifest.json').read_text())
        for item in native_manifest['runtime']:
            with (native_directory / item['file']).open('rb') as stream:
                item['sha256'] = hashlib.file_digest(stream, 'sha256').hexdigest()
        (native_directory / 'engine-manifest.json').write_text(json.dumps(native_manifest, indent=2) + '\n')
        _run(['codesign', '--force', '--sign', '-', str(app)], cwd=root)
        _run(['codesign', '--verify', '--deep', '--strict', str(app)], cwd=root)
        validate_bundle(native_directory, root / LOCK)
        _run(['ditto', '-c', '-k', '--sequesterRsrc', '--keepParent', str(app), str(output / names[1])], cwd=root)
        build_styled_dmg(root, app, output / names[0])
        _run(['hdiutil', 'verify', str(output / names[0])], cwd=root)
        verify_styled_dmg(root, output / names[0])
    artifacts = []
    for name in names:
        with (output / name).open('rb') as stream:
            digest = hashlib.file_digest(stream, 'sha256').hexdigest()
        artifacts.append({'fileName': name, 'sha256': digest})
    manifest = {'schema': 1, 'component': 'desktop', 'version': version, 'buildStamp': stamp,
                'platform': 'macos', 'arch': 'arm64', 'distribution': 'desktop',
                'signing': 'ad-hoc', 'notarized': False,
                'sourceCommit': resolve_commit(root, 'HEAD'), 'artifacts': artifacts,
                **({'nativeSources': native_sources} if native_sources else {})}
    (output / 'desktop-macos.json').write_text(json.dumps(manifest, indent=2) + '\n')
    return output
