"""Exercise actual business records across both Windows installer transitions."""


def seed_catalog(db, root):
    root.mkdir()
    movie = root / 'TEST-123.mp4'
    movie.write_bytes(b'original media')
    db.execute("INSERT INTO library_paths(id,path,title) VALUES('upgrade-root',?,'Personal')", (str(root),))
    db.execute("""INSERT INTO movies(id,title,code,location,studio,summary,added_at,resolution,year,is_favorite,user_rating)
                  VALUES('upgrade-film','Original','TEST-123',?,'','','2026','HD',2026,1,4.5)""", (str(movie),))
    db.execute("INSERT INTO library_movie_comments(movie_id,body,updated_at) VALUES('upgrade-film','保留备注','2026')")
    db.execute("INSERT INTO playback_progress(movie_id,position_sec,duration_sec,updated_at) VALUES('upgrade-film',42,100,'2026')")


def verify_catalog(db, root):
    assert (root / 'TEST-123.mp4').read_bytes() == b'original media'
    assert db.execute("SELECT library_id FROM movie_library_roots WHERE path_id='upgrade-root'").fetchone() == ('legacy-movies',)
    assert db.execute("""SELECT i.library_id,m.is_favorite,m.user_rating,c.body,p.position_sec,f.location
                         FROM movies m JOIN movie_library_items i ON i.movie_id=m.id
                         JOIN library_movie_comments c ON c.movie_id=m.id
                         JOIN playback_progress p ON p.movie_id=m.id
                         JOIN movie_files f ON p.file_id=f.id AND f.movie_id=m.id
                         WHERE m.id='upgrade-film'""").fetchall() == [
        ('legacy-movies', 1, 4.5, '保留备注', 42, str(root / 'TEST-123.mp4'))]
    assert not db.execute('PRAGMA foreign_key_check').fetchall()
