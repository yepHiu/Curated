"""Select runtime files without copying previous builds or CI diagnostics."""
from pathlib import Path
import shutil


def stage_web(source: Path, destination: Path) -> None:
    if not (source / 'index.html').is_file() or not (source / 'assets').is_dir():
        raise ValueError('Missing production Web build')
    destination.mkdir(parents=True, exist_ok=False)
    for name in ('index.html', 'Curated-icon.png', 'icons.svg'):
        shutil.copy2(source / name, destination / name)
    shutil.copytree(source / 'assets', destination / 'assets', ignore=shutil.ignore_patterns('*.map'))


def stage_electron(source: Path, destination: Path, platform: str) -> None:
    native = {'windows': 'native-player-host.exe', 'macos': 'native-player-macos.node'}[platform]
    destination.mkdir(parents=True, exist_ok=False)
    for name in ('main.js', 'preload.cjs', 'playback-preload.cjs', 'launcher-preload.cjs',
                 'connections-preload.cjs', 'connections.html', 'connections-ui.js', 'connections.css',
                 'connections-tokens.css', native):
        shutil.copy2(source / name, destination / name)
    shutil.copytree(source / 'assets', destination / 'assets', ignore=shutil.ignore_patterns('*.map'))
    for name in ('launcher', 'player'):
        if not (source / name / 'index.html').is_file():
            raise FileNotFoundError(f'Missing Desktop build asset: {name}/index.html')
        shutil.copytree(source / name, destination / name, ignore=shutil.ignore_patterns('*.map'))
