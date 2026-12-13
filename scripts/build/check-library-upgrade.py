"""Exercise two compiled Server versions on a disposable, entirely synthetic catalog."""
import contextlib
import hashlib
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
from urllib.request import Request, urlopen


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


@contextlib.contextmanager
def server(executable, root, origin):
    env = dict(os.environ, CURATED_DATA_DIR=str(root))
    with (root / 'server.log').open('w') as log:
        proc = subprocess.Popen([executable, '-config', str(root / 'server.json'), '-mode', 'http'],
                                cwd=root, env=env, stdout=log, stderr=log)
    try:
        for _ in range(120):
            if proc.poll() is not None:
                raise RuntimeError((root / 'server.log').read_text()[-1500:])
            try:
                with urlopen(origin + '/api/health', timeout=1) as response:
                    if response.status == 200:
                        break
            except OSError:
                time.sleep(0.1)
        else:
            raise RuntimeError('Server did not become ready')
        yield
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise


def catalog(db):
    """Compare every legacy table as a multiset of complete, typed rows."""
    with contextlib.closing(sqlite3.connect(db)) as conn:
        require(conn.execute('PRAGMA quick_check').fetchall() == [('ok',)], 'SQLite integrity failure')
        require(not conn.execute('PRAGMA foreign_key_check').fetchall(), 'Foreign key check failed')
        names = conn.execute("SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'")
        return {name: sorted(repr(row) for row in conn.execute(f'SELECT * FROM "{name}"')) for name, in names}


def exercise(old, new, root):
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        addr = '127.0.0.1:' + str(sock.getsockname()[1])
    origin = 'http://' + addr
    db = root / 'custom' / 'curated.db'
    identity = Path(str(db) + '.server-id')
    config = root / 'server.json'
    settings = root / 'config' / 'library-config.cfg'
    settings.parent.mkdir()
    settings.write_text(json.dumps(dict(organizeLibrary=False, autoLibraryWatch=False)))
    files = [root / f'volume-{n}' / f'TEST-123-CD{n}.mp4' for n in (1, 2)]
    for index, path in enumerate(files):
        path.parent.mkdir()
        subprocess.run(['ffmpeg', '-v', 'error', '-f', 'lavfi', '-i',
                        f'color=c={"red" if index else "blue"}:s=128x72:d=3',
                        '-c:v', 'mpeg4', str(path)], check=True)
    subtitle = files[1].with_suffix('.srt')
    subtitle.write_text('1\n00:00:00,100 --> 00:00:01,000\nTest\n')
    mpv_log = root / 'native-play.log'
    player = {}
    if os.environ.get('CURATED_TEST_MPV') == '1':
        player = dict(nativePlayerEnabled=True, nativePlayerPreset='mpv', nativePlayerCommand='mpv',
                      nativePlayerArgs=['--no-config', '--vo=null', '--ao=null', '--frames=2', '--log-file=' + str(mpv_log)])
    config.write_text(json.dumps(dict(player=player, httpAddr=addr, databasePath=str(db), autoScanIntervalSeconds=0,
                                      libraryPaths=[str(f.parent) for f in files])))

    extras = [files[0].with_suffix('.nfo'), files[0].parent / 'poster.jpg', root / 'original.zip', root / 'export.png']
    for asset in extras:
        asset.write_bytes(os.urandom(256))

    def maintenance(action, package, config_path=config, success=True):
        result = subprocess.run([new, '-config', config_path, '-maintenance', action, '-backup-path', package,
                                 '-confirm-restore'], env=dict(os.environ, CURATED_DATA_DIR=str(root)),
                                cwd=root, capture_output=True, timeout=30)
        require((result.returncode == 0) == success, f'{action} unexpected result: {result.stderr[-500:]}')
        return result

    def resources():
        return [hashlib.sha256(p.read_bytes()).hexdigest() for p in [*files, *extras, subtitle, config, settings, identity]]

    def get(path):
        with urlopen(origin + '/api/' + path, timeout=10) as response:
            return json.load(response)

    with server(old, root, origin):
        require(len(get('settings')['libraryPaths']) == 2, 'Legacy root setup failed')
    with contextlib.closing(sqlite3.connect(db)) as conn, conn:
        conn.execute('PRAGMA foreign_keys=ON')
        conn.execute('''INSERT INTO movies(id,code,title,location,studio,summary,added_at,resolution,year,is_favorite,user_rating)
                        VALUES('fixture','TEST-123','Test',?,'','','2025-01-01','SD',2025,1,4.5)''', (str(files[0]),))
        conn.execute("INSERT INTO movie_files(id,movie_id,location,part_index) VALUES('second','fixture',?,2)", (str(files[1]),))
        conn.execute("INSERT INTO library_movie_comments(movie_id,body,updated_at) VALUES('fixture','My note','2026')")
        conn.execute("INSERT INTO playback_progress(movie_id,position_sec,duration_sec,updated_at,file_id) VALUES('fixture',1.25,3,'2026','second')")
        conn.execute("INSERT INTO movie_file_progress(file_id,position_sec,duration_sec,updated_at) VALUES('second',1.25,3,'2026')")

        conn.executescript("""
            INSERT INTO actors(id,name,normalized_name) VALUES (1,'Actor A','actor a');
            INSERT INTO movie_actors(movie_id,actor_id) VALUES ('fixture',1);
            INSERT INTO tags(id,name,type) VALUES (1,'Edited tag','user');
            INSERT INTO movie_tags(movie_id,tag_id) VALUES ('fixture',1);
            INSERT INTO wishlist_items(id,code,identity_key,note,state,created_at,updated_at)
                VALUES ('wish','TEST-123','TEST123','Keep','ready','2026','2026');
            INSERT INTO wishlist_movie_links(item_id,movie_id,manual) VALUES ('wish','fixture',1);
            INSERT INTO library_saved_views(id,name,normalized_name,schema_version,filters_json,sort_order,created_at,updated_at)
                VALUES ('saved','Test','test',1,'{}',0,'2026','2026');
            INSERT INTO curated_frames(id,movie_id,file_id,title,code,position_sec,captured_at,image_blob)
                VALUES ('frame','fixture','second','Still','TEST-123',1,'2026',X'00FF01');
            INSERT INTO movie_user_covers(movie_id,source_kind,frame_ids_json,crop_json,full_mime,full_blob,
                wall_mime,wall_blob,created_at,updated_at)
                VALUES ('fixture','single_frame','["frame"]','{}','image/png',X'00FF01','image/png',X'FA','2026','2026');
        """)
        for kind, action in [('comic', 'reading'), ('photo', 'viewing')]:
            conn.execute(f"""INSERT INTO {kind}_books(id,title,source_file_name,location,page_count,
                          is_favorite,user_rating,added_at,updated_at,detached)
                          VALUES ('book','Book','book.zip','offline/book.zip',10,1,4,'2026','2026',1)""")
            conn.execute(f"INSERT INTO {kind}_{action}_progress VALUES ('book',4,0,'2026')")
            conn.execute(f"INSERT INTO {kind}_book_comments VALUES ('book','保留备注','2026')")

    def read_library():
        detail = get('library/movies/fixture')
        require(detail['isFavorite'] and detail['userRating'] == 4.5 and len(detail['files']) == 2, 'Detail changed')
        require(detail['userTags'] == ['Edited tag'] and detail['actors'] == ['Actor A'], 'Broken associations')
        require(get('library/movies/fixture/comment')['body'] == 'My note', 'Missing note')
        play = get('library/movies/fixture/playback?fileId=second')
        require(play['fileId'] == 'second' and play['resumePositionSec'] == 1.25, 'Wrong resume point')
        with urlopen(origin + '/api/library/movies/fixture/stream?fileId=second', timeout=10) as stream:
            require(stream.read() == files[1].read_bytes(), 'Wrong video file')
        return detail

    desktop = '--desktop' in sys.argv[3:]
    def check_desktop(stage):
        subprocess.run(['node', Path(__file__).with_name('check-desktop-library-upgrade.cjs'),
                        stage, origin, root.resolve() / 'desktop-profile'], check=True, timeout=90)

    if desktop:
        (root / 'dist').symlink_to(Path(os.environ['CURATED_OLD_WEB_DIST']).resolve(), target_is_directory=True)
    with server(old, root, origin):
        read_library()
        if desktop:
            check_desktop('old')
    if desktop:
        (root / 'dist').unlink()
    before, original = catalog(db), resources()
    old_package = root / 'legacy.curated-backup'
    maintenance('backup-create', old_package)
    def refuse_start(path, expected):
        result = subprocess.run([new, '-config', path, '-mode', 'http'], cwd=root,
                                env=dict(os.environ, CURATED_DATA_DIR=str(root)),
                                capture_output=True, timeout=10)
        require(result.returncode != 0 and expected in result.stdout + result.stderr,
                f'Expected startup to refuse {expected!r}')

    refuse_start(root / 'missing.json', b'load config')
    db.rename(db.with_suffix('.offline'))
    refuse_start(config, b'database missing')
    require(not db.exists(), 'Created an empty replacement database')
    db.with_suffix('.offline').rename(db)
    saved_identity = identity.read_bytes()
    identity.write_text('damaged')
    refuse_start(config, b'invalid server identity')
    identity.write_bytes(saved_identity)
    require(catalog(db) == before, 'Failed startup modified old data')
    disk, disconnected = files[1].parent, root / 'disconnected'
    disk.rename(disconnected)
    with server(new, root, origin):
        detail = get('library/movies/fixture')
        require(len(detail['files']) == 2, 'Offline part lost during upgrade')
    disconnected.rename(disk)
    for _ in range(2):
        with server(new, root, origin):
            require(read_library()['libraryId'] == 'legacy-movies', 'Wrong movie owner')
            roots = get('settings')['libraryPaths']
            require(len(roots) == 2 and all(r['libraryId'] == 'legacy-movies' for r in roots), 'Wrong root owner')
        after = catalog(db)
        changed = [k for k in before if k != 'schema_migrations' and before[k] != after.get(k)]
        require(not changed, f'Unexpected changes to legacy tables: {changed}')
        require(set(before['schema_migrations']) <= set(after['schema_migrations']), 'Lost migration receipts')
        require(resources() == original, 'Media, subtitle, configuration or Server ID changed')
    copies = list(db.parent.glob('curated-before-upgrade-*/database.sqlite'))
    require(len(copies) == 1 and catalog(copies[0]) == before, 'Recovery copy differs from original')
    for name, source in [('server.json', config), ('server-id', identity), ('library-config.cfg', settings)]:
        require((copies[0].parent / name).read_bytes() == source.read_bytes(), 'Recovery mismatch: ' + name)
    with server(new, root, origin):
        for method, endpoint, body in [
            ('PATCH', 'library/movies/fixture', dict(rating=3.5)),
            ('PUT', 'playback/progress/fixture', dict(fileId='second', positionSec=2, durationSec=3)),
        ]:
            request = Request(origin + '/api/' + endpoint, data=json.dumps(body).encode(), method=method,
                              headers={'Content-Type': 'application/json'})
            with urlopen(request, timeout=10) as response:
                require(response.status < 300, 'Failed to save post-upgrade edits')
    edited = catalog(db)
    blocked = maintenance('backup-restore', old_package, success=False)
    require(b'newer or divergent migrations' in blocked.stderr + blocked.stdout, 'Unexpected failure during downgrade')
    require(catalog(db) == edited, 'Refused restore changed edited database')
    current_package = root / 'edited.curated-backup'
    maintenance('backup-create', current_package)
    restored = root / 'recovered' / 'restored.db'
    target = root / 'recovery.json'
    target.write_text(json.dumps(dict(databasePath=str(restored))))
    maintenance('backup-restore', current_package, target)
    require(catalog(restored) == edited, 'Round trip lost post-upgrade writes')
    with server(new, root, origin):
        require(get('library/movies/fixture')['userRating'] == 3.5, 'New rating lost')
        require(get('library/movies/fixture/playback?fileId=second')['resumePositionSec'] == 2, 'New progress lost')
    require(resources() == original, 'External asset changed')
    if desktop or '--browser' in sys.argv[3:]:
        (root / 'dist').symlink_to(Path(__file__).resolve().parents[2] / 'dist', target_is_directory=True)
        media = root / 'local movies'
        media.mkdir()
        video = media / 'Holiday (2020).webm'
        subprocess.run(['ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', 'color=c=blue:s=128x72:d=15',
                        '-c:v', 'libvpx', str(video)], check=True)
        original_bytes = video.read_bytes()
        cinema = root / 'cinema'
        cinema.mkdir()
        cinema_video = cinema / video.name
        cinema_video.write_bytes(original_bytes)
        nfo = cinema_video.with_suffix('.nfo')
        nfo_data = b'<movie><title>Alpine</title><year>1998</year><uniqueid type="imdb">tt123</uniqueid></movie>'
        nfo.write_bytes(nfo_data)
        poster = cinema_video.with_suffix('.png')
        subprocess.run(['ffmpeg', '-v', 'error', '-i', str(cinema_video), '-frames:v', '1', '-threads', '1', str(poster)], check=True)
        poster_data = poster.read_bytes()
        captions = cinema_video.with_suffix('.srt')
        caption_data = b'1\n00:00:00,000 --> 00:00:12,000\nAlpine subtitles\n'
        captions.write_bytes(caption_data)
        with server(new, root, origin):
            subprocess.run(['node', Path(__file__).with_name('check-local-libraries.mjs'), origin, media, cinema],
                           check=True, timeout=90)
        if player:
            log = mpv_log.read_text(errors='replace')
            require('--start=6.' in log and 'VO: [null]' in log and 'Exiting...' in log, 'mpv did not resume and decode')
            print('PASS: local native handoff, mpv resumed and decoded video')
        require(video.read_bytes() == original_bytes and cinema_video.read_bytes() == original_bytes
                and nfo.read_bytes() == nfo_data and poster.read_bytes() == poster_data
                and captions.read_bytes() == caption_data, 'Local original changed')
        video.rename(media / 'Renamed (2023).webm')
        with server(new, root, origin):
            if desktop:
                check_desktop('new')
            libs = get('local-libraries')['items']
            require({lib['name']: lib['total'] for lib in libs} == {'Family': 1, 'Cinema': 5}, 'Library missing after restart')
            lib = next(lib for lib in libs if lib['name'] == 'Family')
            movie = get('local-libraries/' + lib['id'] + '/movies')['items'][0]
            require(movie['title'] == 'Winter trip' and movie['isFavorite'], 'Local edits lost on restart')
            # Opt in to directory notifications, then verify actual fsnotify delivery.
            endpoint = 'local-libraries/' + lib['id']
            policy = dict(name=lib['name'], roots=lib['roots'], profile=lib['profile'], autoScan=True)
            request = Request(origin + '/api/' + endpoint, data=json.dumps(policy).encode(), method='PUT',
                              headers={'Content-Type': 'application/json'})
            with urlopen(request, timeout=10) as response:
                require(response.status == 200, 'Could not enable watch')
            extra = media / 'Holiday (2022).webm'
            for attempt in range(60):
                if attempt in (0, 10, 30):
                    extra.write_bytes(original_bytes)
                time.sleep(0.25)
                if get(endpoint + '/movies')['total'] == 2:
                    break
            else:
                raise RuntimeError('Directory watcher did not register the new movie')
            require(get('library/movies/fixture')['userRating'] == 3.5, 'Watcher changed legacy movie')
            rebound = get(endpoint + '/movies?q=Winter')['items'][0]
            require(rebound['id'] == movie['id'] and rebound['positionSec'] >= 6 and rebound['year'] == 2023
                    and rebound['userRating'] == 4.5, 'Watcher lost edits or failed to rebind renamed video')
        local_package = root / 'local.curated-backup'
        maintenance('backup-create', local_package)
        local_copy = root / 'recovered' / 'multilibrary.db'
        target.write_text(json.dumps(dict(databasePath=str(local_copy))))
        maintenance('backup-restore', local_package, target)
        require(catalog(local_copy) == catalog(db), 'Backup lost multi-library data')
        print('PASS: real watch event, same title in different years, multi-library backup and restore')
    print(f'PASS: {len(before)} original tables, 2 roots, 2 parts, offline reconnect, HTTP resume, private snapshot, edits and restore')


if __name__ == '__main__':
    with tempfile.TemporaryDirectory(prefix='curated-upgrade-') as tmp:
        exercise(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve(), Path(tmp))
