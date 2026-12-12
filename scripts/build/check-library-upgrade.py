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
from urllib.request import urlopen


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
    config.write_text(json.dumps(dict(httpAddr=addr, databasePath=str(db), autoScanIntervalSeconds=0,
                                      libraryPaths=[str(f.parent) for f in files])))

    def resources():
        return [hashlib.sha256(p.read_bytes()).hexdigest() for p in [*files, subtitle, config, settings, identity]]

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

    with server(old, root, origin):
        read_library()
    before, original = catalog(db), resources()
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
    print(f'PASS: {len(before)} original tables, 2 roots, 2 parts, HTTP playback and restart, 1 recovery copy')


if __name__ == '__main__':
    with tempfile.TemporaryDirectory(prefix='curated-upgrade-') as tmp:
        exercise(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve(), Path(tmp))
