"""Independent Windows payloads and an offline Full bootstrapper.

Only temporary build trees are cleaned; existing distribution files are immutable.
"""
from __future__ import annotations
import json
import os
from pathlib import Path
import platform
import shutil
import tempfile
from zipfile import ZipFile, ZIP_DEFLATED

from .build_steps import (build_frontend, build_backend, build_electron_main,
                         _bundle_ffmpeg_runtime, _find_iscc, _run, utc_build_stamp)
from .payloads import stage_electron, stage_web
from .components import artifact_name, component_plan
from .git_utils import resolve_commit
from .native_player import stage_native_player, validate_native_bundle, stage_native_sources

FEED_ROOT = 'https://raw.githubusercontent.com/yepHiu/Curated/release-channels'
IDENTITIES = {'server': 'Curated.Server', 'desktop': 'Curated.Desktop'}
ALLOWED_ELECTRON_LOCALES = frozenset({'en-us.pak', 'zh-cn.pak', 'zh-tw.pak', 'ja.pak'})
SERVER_AUTOSTART_TASK = 'Name: "autostart"; Description: "{cm:AutoStartServer}"; GroupDescription: "{cm:AdditionalOptions}"; Flags: unchecked'
SERVER_AUTOSTART_REGISTRY = (
    'Root: HKCU; Subkey: "Software\\Microsoft\\Windows\\CurrentVersion\\Run"; '
    'ValueType: string; ValueName: "Curated"; '
    'ValueData: """{app}\\curated.exe"" -mode tray -autostart"; '
    'Flags: uninsdeletevalue; Tasks: autostart'
)


def _prune_electron_locales(destination: Path) -> None:
    """Keep only UI languages supported by Curated to reduce Desktop installer size."""
    locales_dir = destination / 'locales'
    if not locales_dir.is_dir():
        return
    for entry in locales_dir.iterdir():
        if entry.is_file() and entry.name.lower() not in ALLOWED_ELECTRON_LOCALES:
            entry.unlink()


def _find_rcedit() -> Path | None:
    configured = os.environ.get('CURATED_RCEDIT_PATH', '').strip()
    if configured:
        candidate = Path(configured)
        if candidate.is_file():
            return candidate
    for name in ('rcedit-x64.exe', 'rcedit.exe', 'rcedit'):
        found = shutil.which(name)
        if found:
            return Path(found)
    return None


def _patch_windows_exe_metadata(
    exe_path: Path,
    icon_path: Path,
    version: str,
    product_name: str,
    description: str,
) -> bool:
    """Embed application icon and PE version strings into a Windows executable via rcedit."""
    rcedit = _find_rcedit()
    if rcedit is None:
        if os.environ.get('CURATED_REQUIRE_RCEDIT') == '1':
            raise FileNotFoundError('rcedit is required when CURATED_REQUIRE_RCEDIT=1')
        return False
    pe_version = '.'.join((version.split('-')[0].split('.') + ['0', '0', '0', '0'])[:4])
    _run([
        str(rcedit),
        str(exe_path),
        '--set-icon', str(icon_path),
        '--set-file-version', pe_version,
        '--set-product-version', version,
        '--set-version-string', 'CompanyName', 'Curated',
        '--set-version-string', 'ProductName', product_name,
        '--set-version-string', 'FileDescription', description,
        '--set-version-string', 'LegalCopyright', 'Copyright (C) Curated',
        '--set-version-string', 'OriginalFilename', exe_path.name,
        '--set-version-string', 'InternalName', exe_path.stem,
    ], cwd=exe_path.parent)
    return True


def versions(root: Path) -> dict[str, str]:
    return {c: component_plan(root, c, 'windows', 'x64', 'exe')['version']
            for c in ('server', 'desktop', 'full')}


def validate_payload(directory: Path, component: str) -> None:
    """验证双端依赖隔离，Windows Desktop 必须是排除大源码归档的可运行目录。"""
    files = {p.relative_to(directory).as_posix().lower() for p in directory.rglob('*') if p.is_file()}
    if component == 'desktop':
        required = {'curated desktop.exe', 'resources/app/electron-dist/main.js', 'resources/app/package.json'}
        if any(('frontend-dist/' in p or 'third_party/' in p) and not p.startswith('resources/app/native-player/')
               or p.endswith(('/curated.exe', '/ffmpeg.exe', '/ffprobe.exe')) for p in files):
            raise ValueError('Desktop payload contains Server dependencies')
        engine = directory / 'resources/app/native-player'
        if not engine.exists():
            raise ValueError('Windows Desktop native engine is required')
        engine_manifest = validate_native_bundle(engine)
        if engine_manifest.get('distribution') != 'runtime-with-separate-sources':
            raise ValueError('Windows Desktop requires sources outside the runtime payload')
        required |= {'resources/app/electron-dist/native-player-host.exe',
                     'resources/app/electron-dist/player/index.html',
                     'resources/app/electron-dist/playback-preload.cjs'}
        metadata = json.loads((directory / 'resources/app/electron-dist/desktop-release.json').read_text())
        if metadata['distribution'] != 'desktop':
            raise ValueError('Desktop metadata must be standalone')
    elif component == 'server':
        required = {'curated.exe', 'frontend-dist/index.html', 'third_party/ffmpeg/bin/ffmpeg.exe', 'third_party/ffmpeg/bin/ffprobe.exe'}
        if any('electron' in p or p.endswith('.asar') or p.startswith('resources/app/') for p in files):
            raise ValueError('Server payload contains Electron')
    else:
        raise ValueError('Only independent components have runtime payloads')
    if not required <= files:
        raise ValueError(f'Incomplete {component} payload: {required - files}')


def stage_desktop(root: Path, destination: Path, version: str, stamp: str, *, source_asset: dict) -> None:
    """组装独立客户端，只带必需运行资料并附同一发布的源码下载引用。"""
    shutil.copytree(root / 'node_modules/electron/dist', destination)
    _prune_electron_locales(destination)
    desktop_exe = destination / 'Curated Desktop.exe'
    (destination / 'electron.exe').rename(desktop_exe)
    (destination / 'resources/default_app.asar').unlink(missing_ok=True)
    payload = destination / 'resources/app'
    stage_electron(root / 'electron-dist', payload / 'electron-dist', 'windows')
    stage_native_player(payload, required=True, source_asset=source_asset)
    (payload / 'package.json').write_text(json.dumps({'name': 'curated-desktop', 'productName': 'Curated Desktop',
        'version': version, 'main': 'electron-dist/main.js', 'type': 'module'}) + '\n')
    metadata = payload / 'electron-dist/desktop-release.json'
    metadata.write_text(json.dumps({'schema': 1, 'version': version, 'buildStamp': stamp,
        'distribution': 'desktop', 'updateFeed': f'{FEED_ROOT}/desktop.json'}) + '\n')
    (payload / 'public').mkdir()
    shutil.copy2(root / 'public/Curated-desktop-icon.png', payload / 'public/Curated-desktop-icon.png')
    shutil.copy2(root / 'icon/curated-desktop.ico', destination / 'curated.ico')
    shutil.copy2(root / 'icon/curated-desktop.ico', payload / 'curated-desktop.ico')
    shutil.copy2(root / 'LICENSE', destination / 'LICENSE-Curated.txt')
    if platform.system() == 'Windows':
        _patch_windows_exe_metadata(
            desktop_exe,
            destination / 'curated.ico',
            version,
            'Curated Desktop',
            'Curated Desktop Client',
        )
    validate_payload(destination, 'desktop')


def compile_installer(root: Path, work: Path, output: Path, component: str, version: str,
                      values: dict[str, str]) -> Path:
    compiler = _find_iscc()
    if compiler is None:
        raise FileNotFoundError('Inno Setup is required; refusing a partial release')
    name = artifact_name(component, version, 'windows', 'x64', 'exe')
    template = 'Full.iss.tpl' if component == 'full' else 'Component.iss.tpl'
    script = (root / 'scripts/release/windows' / template).read_text(encoding='utf-8')
    values = {'VERSION': version, 'COMPONENT': component.title(), 'OUTPUT': str(output),
              'BASENAME': name[:-4], 'WINDOWS_SUPPORT': str(root / 'scripts/release/windows'),
              'EXTRA_TASKS': '', 'EXTRA_REGISTRY': '',
              'SETUP_ICON': str(root / 'backend/internal/assets/curated.ico'), **values}
    for key, value in values.items():
        script = script.replace(f'__{key}__', value)
    import re
    if re.search(r'__[A-Z_]+__', script):
        raise ValueError('Unresolved installer template field')
    source = work / f'{component}.iss'
    source.write_text(script, encoding='utf-8-sig')
    _run([str(compiler), str(source)], cwd=root)
    if not (output / name).is_file():
        raise FileNotFoundError(name)
    return output / name


def package_windows(root: Path, output: Path, component: str = 'full', *, release_tag: str | None = None) -> Path:
    """生成独立应用安装包和源码伴随资产，以同一精确发布标签关联二者。"""
    if platform.system() != 'Windows' or platform.machine().lower() not in ('amd64', 'x86_64'):
        raise RuntimeError('Windows components require a Windows x64 host')
    selected = ['server', 'desktop'] if component in ('full', 'both') else [component]
    if component not in ('server', 'desktop', 'full', 'both'):
        raise ValueError('Unknown component')
    current = versions(root)
    output = output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    names = [artifact_name(c, current[c], 'windows', 'x64', f)
             for c in selected + (['full'] if component == 'full' else []) for f in ('exe', 'zip')]
    for name in names + ['windows-components.json']:
        if (output / name).exists():
            raise FileExistsError(output / name)
    stamp = utc_build_stamp()
    reused = {}
    native_sources = None
    with tempfile.TemporaryDirectory(prefix='curated-components-') as temporary:
        work = Path(temporary)
        helper = work / 'curated-migrate.exe'
        _run(['go', 'build', '-trimpath', '-tags', 'release', '-ldflags=-s -w', '-o', str(helper), './cmd/curated-migrate'], cwd=root / 'backend')
        for c in selected:
            from .component_channels import reuse_assets
            entries = reuse_assets(c, current[c], 'windows', 'x64', output)
            if entries:
                reused[c] = entries
                continue
            payload = work / c
            if c == 'server':
                # Batch CD shares the exact Web build tested in CI with both Linux targets.
                frontend = work / 'frontend'
                prebuilt = os.environ.get('CURATED_RELEASE_WEB_DIST')
                if prebuilt:
                    stage_web(Path(prebuilt), frontend)
                else:
                    build_frontend(current[c], str(frontend))
                binary = build_backend(current[c], stamp, str(work / 'backend'), distribution='server')
                payload.mkdir()
                shutil.copy2(binary, payload / 'curated.exe')
                shutil.copytree(frontend, payload / 'frontend-dist')
                _bundle_ffmpeg_runtime(root, payload)
                shutil.copy2(root / 'backend/internal/assets/curated.ico', payload / 'curated.ico')
                shutil.copy2(root / 'LICENSE', payload / 'LICENSE-Curated.txt')
                (payload / 'Start Server.cmd').write_text('@echo off\r\nstart "Curated Server" "%~dp0curated.exe" -mode tray\r\n')
                _patch_windows_exe_metadata(
                    payload / 'curated.exe',
                    payload / 'curated.ico',
                    current[c],
                    'Curated Server',
                    'Curated Media Library Server',
                )
                validate_payload(payload, c)
            else:
                build_electron_main()
                native_sources = stage_native_sources(Path(os.environ['CURATED_NATIVE_BUNDLE']), output,
                                                      current[c], release_tag or os.environ['RELEASE_TAG'])
                native_sources['sourceCommit'] = resolve_commit(root, 'HEAD')
                stage_desktop(root, payload, current[c], stamp, source_asset=native_sources)
            compile_installer(root, work, output, c, current[c], {
                'APP_ID': IDENTITIES[c], 'SOURCE': str(payload),
                'EXE': 'curated.exe' if c == 'server' else 'Curated Desktop.exe',
                'PARAMS': '-mode tray' if c == 'server' else '',
                'MANAGED_DELETE': 'frontend-dist' if c == 'server' else 'resources\\app',
                'LEGACY_CHECK': 'True' if c == 'server' else 'False',
                'RUN_FLAGS': 'nowait postinstall skipifsilent',
                'MIGRATION_HELPER': str(helper),
                'EXTRA_TASKS': SERVER_AUTOSTART_TASK if c == 'server' else '',
                'EXTRA_REGISTRY': SERVER_AUTOSTART_REGISTRY if c == 'server' else '',
            })
            with ZipFile(output / artifact_name(c, current[c], 'windows', 'x64', 'zip'), 'w', ZIP_DEFLATED) as archive:
                for file in sorted(payload.rglob('*')):
                    if file.is_file():
                        archive.write(file, file.relative_to(payload))
        if component == 'full':
            installers = {c: output / artifact_name(c, current[c], 'windows', 'x64', 'exe') for c in selected}
            compile_installer(root, work, output, 'full', current['full'], {
                'SERVER_INSTALLER': str(installers['server']), 'DESKTOP_INSTALLER': str(installers['desktop']),
                'MIGRATION_HELPER': str(helper),
                'SETUP_ICON': str(root / 'backend/internal/assets/curated.ico'),
                'SERVER_VERSION': current['server'], 'DESKTOP_VERSION': current['desktop'],
            })
            # Full ZIP bundles the two standalone installers without duplicating full-setup.exe.
            with ZipFile(output / artifact_name('full', current['full'], 'windows', 'x64', 'zip'), 'w', ZIP_DEFLATED) as archive:
                for installer in installers.values():
                    archive.write(installer, installer.name)
                archive.writestr('README.txt', 'Run Server and Desktop Setup installers to install both independent components.\nServer owns your data. Exiting Desktop does not stop Server.\n')
    from hashlib import file_digest
    artifacts = []
    for c in selected + (['full'] if component == 'full' else []):
        for fmt in ('exe', 'zip'):
            name = artifact_name(c, current[c], 'windows', 'x64', fmt)
            with (output / name).open('rb') as stream:
                digest = file_digest(stream, 'sha256').hexdigest()
            previous = next((e for e in reused.get(c, []) if e['format'] == fmt), {})
            entry = {**previous, 'component': c, 'variant': 'bundle' if c == 'full' else 'standalone',
                     'version': current[c], 'channel': 'stable', 'platform': 'windows', 'arch': 'x64',
                     'format': fmt, 'fileName': name, 'sha256': digest,
                     'sourceCommit': previous.get('sourceCommit', resolve_commit(root, 'HEAD'))}
            if c == 'full':
                entry['components'] = {k: current[k] for k in selected}
            artifacts.append(entry)
    (output / 'windows-components.json').write_text(json.dumps({'schema': 1,
        'sourceCommit': resolve_commit(root, 'HEAD'), 'buildStamp': stamp, 'artifacts': artifacts,
        **({'nativeSources': native_sources} if native_sources else {})}, indent=2) + '\n')
    return output
