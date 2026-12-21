"""Build one Linux Server archive and a minimal context for its Docker image."""
from __future__ import annotations

import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

from .build_steps import utc_build_stamp
from .components import component_plan
from .paths import get_repo_root
from .payloads import stage_web

TAGS = 'release,headless'
ARCHES = {'amd64': 'x64', 'arm64': 'arm64'}


def verify_dependencies(files: str) -> None:
    excluded = {'desktop', 'appupdate', 'installmigration', 'launchprofile', 'shellopen'}
    for line in files.splitlines():
        package, *inputs = line.split()
        if not package.startswith('curated-backend/'):
            continue
        if (package.removeprefix('curated-backend/internal/') in excluded or
                package == 'curated-backend/internal/nativeplayer' and 'launcher.go' in inputs or
                any(name in ('curated.ico', 'desktop_modes.go', 'stdio_commands.go') for name in inputs)):
            raise ValueError(f'Unexpected desktop input in headless Server: {line}')


def package(root: Path, arch: str, web: Path, output: Path) -> Path:
    plan = component_plan(root, 'server', 'linux', ARCHES[arch], 'tar.gz')
    version = plan['version']
    output.parent.mkdir(parents=True, exist_ok=True)
    if output.exists():
        raise FileExistsError(output)
    env = dict(os.environ, GOOS='linux', GOARCH=arch, CGO_ENABLED='0')
    backend = root / 'backend'
    listing = subprocess.check_output([
        'go', 'list', '-mod=readonly', '-tags', TAGS, '-deps', '-f',
        '{{.ImportPath}} {{join .GoFiles " "}} {{join .EmbedFiles " "}}', './cmd/curated',
    ], cwd=backend, env=env, text=True)
    verify_dependencies(listing)
    with tempfile.TemporaryDirectory(dir=output.parent) as temp:
        work = Path(temp) / 'linux'
        payload = work / 'context'
        payload.mkdir(parents=True)
        stage_web(web, payload / 'frontend-dist')
        shutil.copy2(root / 'LICENSE', payload / 'LICENSE-Curated.txt')
        flags = ('-s -w -X curated-backend/internal/version.Distribution=server '
                 f'-X curated-backend/internal/version.InstallerVersion={version} '
                 f'-X curated-backend/internal/version.BuildStamp={utc_build_stamp()}')
        subprocess.run(['go', 'build', '-mod=readonly', '-trimpath', '-tags', TAGS,
                        '-ldflags', flags, '-o', str(payload / 'curated'), './cmd/curated'],
                       cwd=backend, env=env, check=True)
        archive = work / plan['fileName']
        with tarfile.open(archive, 'w:gz', compresslevel=6) as bundle:
            bundle.add(payload, arcname='curated-server')
        with archive.open('rb') as stream:
            digest = hashlib.file_digest(stream, 'sha256').hexdigest()
        (work / 'SHA256SUMS.txt').write_text(f'{digest}  {archive.name}\n')
        # The LAN listener is specific to bridge networking. Never ship it as a native default.
        shutil.copy2(root / 'deploy/linux/container.json', payload / 'container.json')
        image = f'curated-server:{version}-{arch}'
        template = (root / 'deploy/linux/compose.yaml').read_text()
        (work / 'compose.yaml').write_text(template.replace('${CURATED_IMAGE:?set CURATED_IMAGE}', image))
        if arch == 'amd64':
            shutil.copy2(root / 'deploy/linux/compose.intel.yaml', work / 'compose.intel.yaml')
        print(f'{arch}: server={(payload / "curated").stat().st_size} archive={archive.stat().st_size} bytes')
        work.rename(output)
    return output / plan['fileName']


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--arch', required=True, choices=ARCHES)
    parser.add_argument('--web-dist', default='dist', type=Path)
    parser.add_argument('--output', type=Path)
    args = parser.parse_args()
    repo = get_repo_root()
    print(package(repo, args.arch, args.web_dist.resolve(),
                  args.output.resolve() if args.output else repo / 'release' / f'linux-{args.arch}'))
