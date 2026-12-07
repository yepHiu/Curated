"""Prepare the same pinned CLI for Server packaging, local builds and CI."""
import hashlib
from pathlib import Path
import shutil
import tarfile
import tempfile
from urllib.request import urlopen
import zipfile

VERSION = '2.4.5'
ASSETS = {
    'windows-x64': ('opencode-windows-x64-baseline.zip', 'ed2ae9dc00d7f268bc96f456eb4d61297a0001a12d3eeaf87dd115bffc9bb0a8'),
    'macos-arm64': ('opencode-darwin-arm64.zip', '97077ee772f5ec5f6a5ab9c8365b1022c3fe83368f4aec83d38eb544dfb3400e'),
    'linux-x64': ('opencode-linux-x64-baseline.tar.gz', '51a439e5522d4dd05c2ac8e97cf3cfddeffdc3d4116f644acb901741d940fdff'),
    'linux-arm64': ('opencode-linux-arm64.tar.gz', 'd9728b00903624972871c9c19d5c66a1851f8499d532c93666acf5a465454a5e'),
}


def stage_opencode(root: Path, destination: Path, target: str) -> Path:
    """Verify the upstream archive before copying its named executable to staging."""
    asset, digest = ASSETS[target]
    binary = 'opencode.exe' if target.startswith('windows') else 'opencode'
    destination.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination) as tmp:
        archive = Path(tmp) / asset
        with urlopen(f'https://github.com/anomalyco/opencode/releases/download/v{VERSION}/{asset}', timeout=90) as src, archive.open('wb') as dst:
            shutil.copyfileobj(src, dst)
        with archive.open('rb') as src:
            if hashlib.file_digest(src, 'sha256').hexdigest() != digest:
                raise ValueError(f'OpenCode archive checksum mismatch: {asset}')
        staged = Path(tmp) / binary
        if asset.endswith('.zip'):
            with zipfile.ZipFile(archive) as pack, pack.open(binary) as src, staged.open('wb') as dst:
                shutil.copyfileobj(src, dst)
        else:
            with tarfile.open(archive) as pack:
                member, = [m for m in pack if m.isfile() and Path(m.name).name == binary]
                with pack.extractfile(member) as src, staged.open('wb') as dst:
                    shutil.copyfileobj(src, dst)
        staged.chmod(0o755)
        shutil.copy2(root / 'src/assets/licenses/OpenCode_LICENSE.txt', destination / 'LICENSE.txt')
        staged.replace(destination / binary)
    return destination / binary
