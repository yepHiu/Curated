"""Run release Server lifecycle checks against disposable installations on loopback."""
import argparse
from contextlib import closing, contextmanager
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, Request, build_opener


MOVIES = '/api/library/movies'
PROGRESS = '/api/playback/progress'
UPLOADS = '/api/import/movies/uploads'
CAPTURES = '/api/insights/captures'
HTTP = build_opener(ProxyHandler({}))


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def wait_for(description, check):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        value = check()
        if value:
            return value
        time.sleep(.1)
    raise TimeoutError(description)


class Installation:
    def __init__(self, root, media):
        self.root = root
        root.mkdir()
        self.database = root / 'data/curated.db'
        self.config = root / 'server.json'
        self.env = dict(os.environ, CURATED_DATA_DIR=str(root), HOME=str(root))
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            addr = '127.0.0.1:%d' % sock.getsockname()[1]
        self.url = 'http://' + addr
        self.config.write_text(json.dumps({
            'httpAddr': addr, 'databasePath': str(self.database), 'libraryPaths': [str(media)] if media else [],
            'organizeLibrary': False, 'autoLibraryWatch': False, 'libraryWatchEnabled': False,
            'discoveryEnabled': False, 'logLevel': 'error',
            # A scan may schedule a scrape. Never use a real provider or a user proxy.
            'proxy': {'mode': 'manual', 'enabled': True, 'url': 'http://127.0.0.1:1'},
        }))

    def api(self, path, method='GET', body=None, headers=None):
        content_type = 'application/json'
        if isinstance(body, bytes):
            content_type = 'application/octet-stream'
        elif body is not None:
            body = json.dumps(body).encode()
        req = Request(self.url + path, body, {'Content-Type': content_type, **(headers or {})}, method=method)
        try:
            with HTTP.open(req, timeout=5) as response:
                return json.loads(response.read() or b'null')
        except HTTPError as error:
            raise RuntimeError(f'{method} {path}: HTTP {error.code} {error.read(400)!r}') from error

    @contextmanager
    def running(self, executable, *, switched=False):
        with tempfile.TemporaryFile() as log, subprocess.Popen(
            [executable, '-config', self.config], cwd=self.root, env=self.env,
            stdout=log, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL,
        ) as process:
            def ready():
                if process.poll() is not None:
                    raise RuntimeError(f'{executable.name} exited early: {process.returncode}')
                try:
                    return self.api('/api/health')
                except URLError:
                    return None
            try:
                health = wait_for('starting Server', ready)
                active = Path(health['databasePath']).resolve()
                require(health['channel'] == 'release' and active.is_relative_to(self.root)
                        and (active != self.database) == switched,
                        'Server did not use the isolated release database')
                yield self.api
            except Exception:
                log.seek(0)
                print(log.read()[-1800:].decode(errors='replace'))
                raise
            finally:
                if process.poll() is None:
                    process.terminate()
                try:
                    process.wait(timeout=30)
                except subprocess.TimeoutExpired:
                    process.kill()
                    raise
            require(process.returncode == 0, f'Server exit code: {process.returncode}')

    def maintenance(self, server, action, backup, *flags):
        result = subprocess.run([server, '-config', self.config, '-maintenance', 'backup-' + action,
                                 '-backup-path', backup, *flags], env=self.env, cwd=self.root,
                                check=True, timeout=30, stdout=subprocess.PIPE)
        return json.loads(result.stdout)

    def migrations(self):
        with closing(sqlite3.connect(self.database.as_uri() + '?mode=ro', uri=True)) as db:
            require(db.execute('PRAGMA integrity_check').fetchall() == [('ok',)], 'invalid SQLite database')
            require(not db.execute('PRAGMA foreign_key_check').fetchall(), 'broken foreign keys')
            return {row[0] for row in db.execute('SELECT name FROM schema_migrations')}


def wait_task(api, task_id, expected='completed'):
    def terminal():
        task = api('/api/tasks/' + task_id)
        if task['status'] in ('pending', 'running'):
            return False
        require(task['status'] == expected, f"unexpected {task['type']} result: {task['status']} {task.get('errorCode')}")
        return task
    return wait_for('waiting for ' + task_id, terminal)


def check_movie(api, movie_id):
    movie = api(f'{MOVIES}/{movie_id}')
    require(movie['isFavorite'] and movie['userRating'] == 4.5, 'lost favorite or rating')
    progress = [p for p in api(PROGRESS)['items'] if p['movieId'] == movie_id]
    require(len(progress) == 1 and progress[0]['positionSec'] == 37 and progress[0]['durationSec'] == 180,
            'lost playback position or duration')


def upgrade(install, media, previous, server):
    print('Seed previous release, then upgrade the same library', flush=True)
    (media / 'CITEST-101.mp4').write_bytes(b'old library')
    with install.running(previous) as api:
        wait_task(api, api('/api/scans', 'POST', {})['taskId'])
        movies = api(MOVIES)
        require(movies['total'] == 1, 'baseline scan did not index exactly one movie')
        movie_id = movies['items'][0]['id']
        api(f'{MOVIES}/{movie_id}', 'PATCH', {'isFavorite': True, 'rating': 4.5})
        api(f'{PROGRESS}/{movie_id}', 'PUT', {'positionSec': 37, 'durationSec': 180})
        check_movie(api, movie_id)
    old = install.migrations()
    with install.running(server) as api:
        check_movie(api, movie_id)
        require(api(CAPTURES + '?range=all')['enabled'] is False, 'recommendations enabled without consent')
        api(CAPTURES + '/recommendations', 'PUT', {'enabled': True})
    current = install.migrations()
    expected = {f.name for f in (Path(__file__).resolve().parents[2] / 'backend/internal/storage/migrations').glob('*.sql')}
    require(old and old <= current == expected, 'release migrations missing or unexpected')
    return movie_id


def restore(install, media, server, movie_id):
    print('Create, verify and restore a backup into a separate data directory', flush=True)
    backup = install.root.parent / 'library.curated-backup'
    install.maintenance(server, 'create', backup)
    require(install.maintenance(server, 'verify', backup)['verification']['valid'], 'invalid backup')
    target = Installation(install.root.parent / 'restored', media)
    require(target.maintenance(server, 'preflight', backup)['preflight']['canRestore'], 'restore blocked')
    target.maintenance(server, 'restore', backup, '-confirm-restore')
    for _ in range(2):
        with target.running(server) as api:
            check_movie(api, movie_id)
            require(api(CAPTURES + '?range=all')['enabled'] is True, 'lost capture opt-in')
        require(target.migrations() == install.migrations(), 'migration history changed on restore or restart')


def interrupted_import(install, media, server):
    print('Resume an interrupted upload and replay its commit after restart', flush=True)
    name = 'CITEST-202.mp4'
    data = b'abcdefgh'
    with install.running(server) as api:
        library, = api('/api/settings')['libraryPaths']
        api('/api/settings', 'PATCH', {'defaultImportLibraryPathId': library['id']})
        created = api(UPLOADS, 'POST', {'files': [{'relativePath': name, 'size': len(data)}]})
        upload = UPLOADS + '/' + created['uploadId']
        task_id = created['task']['taskId']
        chunks = upload + '/files/' + created['files'][0]['fileId'] + '/chunks/'
        api(chunks + '0', 'PUT', data[:4], {'X-Curated-Offset': '0', 'X-Curated-Chunk-Size': '4'})

    # Fail exactly between the file move and the SQLite checkpoint. No timing race
    # with the background worker, and no fault injection hooks in production code.
    with closing(sqlite3.connect(install.database)) as db:
        db.execute("""CREATE TRIGGER interrupt_commit BEFORE UPDATE OF state ON movie_import_upload_files
                      WHEN NEW.state = 'committed' BEGIN SELECT RAISE(ABORT, 'fixture interruption'); END""")
    with install.running(server) as api:
        resumed = api(upload)
        require(resumed['bytesReceived'] == 4 and resumed['task']['taskId'] == task_id, 'upload progress lost')
        api(chunks + '1', 'PUT', data[4:], {'X-Curated-Offset': '4', 'X-Curated-Chunk-Size': '4'})
        task = api(upload + '/commit?async=1', 'POST')
        require(task['taskId'] == task_id, 'unexpected commit task')
        wait_task(api, task_id, 'failed')
        require((media / name).read_bytes() == data, 'commit did not publish the complete file')
    with closing(sqlite3.connect(install.database)) as db:
        state = db.execute('SELECT state FROM movie_import_upload_sessions WHERE upload_id=?',
                           (created['uploadId'],)).fetchone()
        require(state == ('committing',), 'interrupted commit intent lost')
        db.execute('DROP TRIGGER interrupt_commit')
    with install.running(server) as api:
        committed = wait_task(api, task_id)
        scan_id = committed['metadata']['scanTaskId']
        wait_task(api, scan_id)
    with install.running(server) as api:
        replay = api(upload + '/commit', 'POST')
        require(replay['taskId'] == task_id and replay['status'] == 'completed'
                and replay['metadata']['scanTaskId'] == scan_id, 'replay did not return the original receipt')
        require(api(upload)['state'] == 'committed', 'missing persisted receipt')
        rows = [m for m in api(MOVIES)['items'] if m['code'] == 'CITEST-202']
        require(len(rows) == 1 and rows[0]['fileCount'] == 1, 'missing or duplicate library record')
        require(list(media.rglob('CITEST-202*.mp4')) == [media / name] and (media / name).read_bytes() == data,
                'missing, duplicate or changed imported file')


def independent_services(install, server, movie_id):
    print('Exercise MCP, audit and subtitle cancellation while in-page AI is off', flush=True)
    # Hold the real subtitle worker at the media probe until cancelled. This
    # makes the test independent of FFmpeg availability and avoids cloud calls.
    probe = install.root / 'ffprobe'
    probe.write_text('#!/bin/sh\ntouch "$CURATED_DATA_DIR/probing"\nexec sleep 45\n')
    probe.chmod(0o700)
    config = json.loads(install.config.read_text())
    config['player'] = {'ffmpegCommand': str(install.root / 'ffmpeg')}
    config['subtitleProvider'] = {'enabled': True, 'apiKey': 'fixture', 'translationModel': 'qwen-flash'}
    install.config.write_text(json.dumps(config))
    settings = '/api/ai/mcp/settings'
    with install.running(server) as api:
        require(api('/api/ai/settings', 'PATCH', {'enabled': False})['enabled'] is False, 'AI still enabled')
        mcp = api(settings, 'PATCH', {'enabled': True, 'writeEnabled': False})
        require(mcp['readOnly'] and mcp['tools'] and all(t['permission'] == 'read' for t in mcp['tools']),
                'unexpected read-only MCP tool list')
        result = api('/api/mcp', 'POST', {
            'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call',
            'params': {'name': 'get_library_overview', 'arguments': {}},
        }, {'Authorization': 'Bearer ' + mcp['issuedToken']})['result']
        require(not result.get('isError') and result['content'], 'MCP library query failed')
        audit = api('/api/ai/audit?channel=mcp')['items']
        require(any(row['tool'] == 'get_library_overview' and row['permission'] == 'read' for row in audit),
                'MCP read missing from audit')
        require(api('/api/subtitles/settings')['enabled'], 'subtitle settings unavailable')
        request = {'requestId': 'ci-subtitle-cancellation', 'audioTrack': 0}
        job = api(f'{MOVIES}/{movie_id}/subtitle-jobs', 'POST', request)
        endpoint = '/api/subtitle-jobs/' + job['id']
        wait_for('subtitle media probe', (install.root / 'probing').exists)
        require(api(endpoint)['state'] == 'running', 'subtitle task did not start')
        require(api(endpoint + '/cancel', 'POST')['state'] == 'cancelled', 'subtitle cancellation failed')
    with install.running(server) as api:
        mcp = api(settings)
        require(mcp['enabled'] and mcp['readOnly'] and not mcp['writeEnabled'], 'lost MCP read-only setting')
        require(not api('/api/ai/settings')['enabled'], 'AI unexpectedly re-enabled')
        stopped = api(endpoint)
        require(stopped['state'] == 'cancelled' and not stopped['assets'], 'cancelled subtitle task resumed')


def portable_round_trip(source, media, server, movie_id):
    print('Check portable export, interrupted cutover, rebinding and rollback', flush=True)
    base = source.root.parent
    package = base / 'export'
    package.mkdir()
    mount = base / 'new-mount'
    mount.mkdir()
    target = Installation(base / 'destination', None)

    def migrate(install, action, **request):
        path = install.root / 'request.json'
        path.write_text(json.dumps(request))
        return json.loads(subprocess.check_output([
            server, '-config', install.config, '-maintenance', 'migration-' + action, '-migration-request', path,
        ], cwd=install.root, env=install.env, timeout=30))

    with target.running(server) as api:
        require(api(MOVIES)['total'] == 0, 'expected a new destination')
    manifest = migrate(source, 'export', path=str(package))['library']
    inspected = migrate(target, 'inspect', path=str(package))['library']
    require(inspected['id'] == manifest['id'] and inspected['movies'] == 2, 'unexpected snapshot')
    root, = inspected['roots']
    request = {'path': str(package), 'snapshot': manifest['id'], 'bindings': {root['key']: str(mount)}}
    require(migrate(target, 'check', **request)['report']['conflicts'] > 0, 'missing files accepted')
    for file in media.glob('*.mp4'):
        (mount / file.name).write_bytes(file.read_bytes())
    require(migrate(target, 'check', **request)['report']['available'] == 2, 'rebinding failed')
    candidate = migrate(target, 'prepare', **request)['candidate']
    migrate(target, 'activate', candidate=candidate, confirm=True)
    # A volume vanishes between scheduling and restart. Keep the original active.
    offline = base / 'offline'
    mount.rename(offline)
    with target.running(server) as api:
        require(api(MOVIES)['total'] == 0, 'unverified candidate became active')
    require(migrate(target, 'status')['state'].get('failure'), 'switch failure was not recorded')
    offline.rename(mount)
    migrate(target, 'activate', candidate=candidate, confirm=True)
    with target.running(server, switched=True) as api:
        check_movie(api, movie_id)
        require(Path(api(f'{MOVIES}/{movie_id}')['location']).parent == mount, 'movie still uses old path')
    migrate(target, 'rollback', confirm=True)
    with target.running(server) as api:
        require(api(MOVIES)['total'] == 0, 'rollback did not restore original library')


def docker_seed(base, previous, output):
    """Provide a closed, checkpointed database without any host library paths."""
    seed = Installation(base / 'docker', None)
    with seed.running(previous) as api:
        api('/api/library/saved-views', 'POST', {
            'name': 'CI upgrade', 'filters': {'schemaVersion': 1, 'mode': 'library', 'playState': 'unwatched'},
        })
    output.touch(exist_ok=False)
    with closing(sqlite3.connect(seed.database)) as source, closing(sqlite3.connect(output)) as target:
        source.backup(target)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--server', type=Path, required=True)
    parser.add_argument('--previous', type=Path, required=True)
    parser.add_argument('--docker-seed', type=Path, help='New file for a previous-release volume fixture')
    args = parser.parse_args()
    server = args.server.resolve(strict=True)
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp).resolve()
        media = base / 'media'
        media.mkdir()
        install = Installation(base / 'source', media)
        movie_id = upgrade(install, media, args.previous.resolve(strict=True), server)
        restore(install, media, server, movie_id)
        interrupted_import(install, media, server)
        if (Path(__file__).resolve().parents[2] / 'backend/internal/portable').is_dir():
            portable_round_trip(install, media, server, movie_id)
        independent_services(install, server, movie_id)
        if args.docker_seed:
            docker_seed(base, args.previous.resolve(strict=True), args.docker_seed)


if __name__ == '__main__':
    main()
