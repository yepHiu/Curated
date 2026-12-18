"""Verify a staged Server on a fresh, disposable data directory or Compose project."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time
from urllib.request import ProxyHandler, build_opener
from uuid import UUID


http = build_opener(ProxyHandler({}))


def check(port, data_root, version):
    def get(path):
        with http.open(f'http://127.0.0.1:{port}{path}', timeout=3) as response:
            return response.read()

    for attempt in range(60):
        try:
            health = json.loads(get('/api/health'))
            break
        except OSError:
            if attempt == 59:
                raise
            time.sleep(0.5)
    if (health['channel'] != 'release' or health['name'] != 'curated' or
            health['version'] != version or health['installerVersion'] != version or
            health['databasePath'] != str(data_root / 'data/curated.db')):
        raise RuntimeError(f'Unexpected Server identity: {health}')
    if json.loads(get('/api/app-update/status'))['supported']:
        raise RuntimeError('Windows installer updates enabled in headless Server')
    index = get('/').decode()
    script = re.search(r'src="(/assets/[^"/]+\.js)"', index)
    if not script or not get(script[1]) or get('/library') != index.encode():
        raise RuntimeError('Incomplete Web payload')
    return UUID(json.loads(get('/api/server-info'))['serverId'])


def run_native(executable, port, version):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp).resolve()
        config = root / 'test.json'
        config.write_text(json.dumps({'httpAddr': f'127.0.0.1:{port}', 'organizeLibrary': False}))
        env = dict(os.environ, CURATED_DATA_DIR=str(root))
        for _ in range(2):
            process = subprocess.Popen([executable, '-config', config], cwd=root, env=env)
            try:
                identity = check(port, root, version)
                if (root / 'data/curated.db.server-id').read_text().strip() != str(identity):
                    raise RuntimeError('Inconsistent persistent Server ID')
            finally:
                process.terminate()
                try:
                    process.wait(timeout=30)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
                    raise
            if process.returncode:
                raise RuntimeError(f'Server exit code: {process.returncode}')
            yield identity


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--native', type=Path, help='Path to unpacked executable. Omit to check running Docker service.')
    parser.add_argument('--port', type=int, required=True)
    parser.add_argument('--version', required=True)
    args = parser.parse_args()
    if args.native:
        first, second = run_native(args.native.resolve(), args.port, args.version)
        if first != second:
            raise RuntimeError('Server identity changed after restart')
        print(first)
    else:
        print(check(args.port, Path('/data'), args.version))
