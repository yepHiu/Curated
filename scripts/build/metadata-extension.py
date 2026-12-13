"""Install a trusted local development adapter by digest, or test it with a disposable Server."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import runpy
import shutil
import socket
import tempfile
from unittest.mock import patch
from urllib.request import urlopen


PATH = 'CURATED_METADATA_EXTENSION'
SHA = 'CURATED_METADATA_EXTENSION_SHA256'


def install(binary, expected, destination):
    if binary.is_symlink() or not binary.is_file():
        raise ValueError('A regular local executable is required')
    destination.mkdir(mode=0o700, parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination) as tmp:
        copy = Path(tmp) / ('curated-metadata.exe' if os.name == 'nt' else 'curated-metadata')
        shutil.copyfile(binary, copy)
        digest = hashlib.sha256(copy.read_bytes()).hexdigest()
        if digest != expected.lower():
            raise ValueError('SHA-256 mismatch')
        copy.chmod(0o700)
        folder = destination.resolve() / digest
        path = folder / copy.name
        folder.mkdir(mode=0o700, exist_ok=True)
        if folder.is_symlink() or path.is_symlink():
            raise ValueError('Unexpected symbolic link')
        if path.exists():
            if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
                raise ValueError('Installed executable differs from its digest')
        else:
            copy.rename(path)
    return {PATH: str(path), SHA: digest}


def check(binary, host, upgrade):
    server = runpy.run_path(str(Path(__file__).with_name('check-library-upgrade.py')))['server']
    with tempfile.TemporaryDirectory(prefix='curated-extension-') as tmp:
        root = Path(tmp)
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            addr = '127.0.0.1:' + str(sock.getsockname()[1])
        origin = 'http://' + addr
        cfg = dict(httpAddr=addr, databasePath=str(root / 'test.db'), metadataMovieProvider='Preserved')
        (root / 'server.json').write_text(json.dumps(cfg))
        digest = hashlib.sha256(binary.read_bytes()).hexdigest()
        env = install(binary, digest, root / 'versions')
        if install(binary, digest, root / 'versions') != env:
            raise RuntimeError('Repeated installation changed the executable')
        disabled = {PATH: '', SHA: ''}
        bad = {**env, SHA: '0' * 64}
        cases = [(disabled, False), (env, True), (bad, False)]
        if upgrade:
            updated = install(upgrade, hashlib.sha256(upgrade.read_bytes()).hexdigest(), root / 'versions')
            if updated == env:
                raise RuntimeError('Upgrade check requires a second build')
            cases.append((updated, True))
        cases.extend([(env, True), (disabled, False)])
        for settings, enabled in cases:
            with patch.dict(os.environ, settings), server(host.resolve(), root, origin):
                with urlopen(origin + '/api/settings', timeout=10) as response:
                    data = json.load(response)
                if bool(data.get('specialistMetadataUnavailable')) == enabled or bool(data.get('metadataMovieProviders')) != enabled:
                    raise RuntimeError('Unexpected capability state. Expected enabled=' + str(enabled))
                if (root / 'server.json').read_text() != json.dumps(cfg):
                    raise RuntimeError('Activation changed the original configuration')
        print(f'PASS: {len(cases)} activation states, including digest mismatch and disable, unchanged config')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(required=True, dest='action')
    add = sub.add_parser('install')
    add.add_argument('binary', type=Path)
    add.add_argument('sha256')
    add.add_argument('destination', type=Path)
    test = sub.add_parser('check')
    test.add_argument('binary', type=Path)
    test.add_argument('host', type=Path)
    test.add_argument('--upgrade', type=Path)
    args = parser.parse_args()
    if args.action == 'install':
        print(json.dumps(install(args.binary, args.sha256, args.destination), indent=2))
    else:
        check(args.binary, args.host, args.upgrade)


if __name__ == '__main__':
    main()
