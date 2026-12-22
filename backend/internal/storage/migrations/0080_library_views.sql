-- All library is implicit. No copies of catalogs or media are made.
CREATE TABLE library_views (
    id TEXT PRIMARY KEY NOT NULL CHECK (id <> 'all'),
    name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (length(trim(name)) BETWEEN 1 AND 80)
);
CREATE TABLE library_view_paths (
    view_id TEXT NOT NULL REFERENCES library_views(id) ON DELETE CASCADE,
    source_key TEXT NOT NULL,
    PRIMARY KEY (view_id, source_key)
);
-- Local roots used to have only a mutable path. Keep their public identity
-- separate so existing rows remain byte-for-byte intact during upgrade.
CREATE TABLE local_root_ids (
    path TEXT PRIMARY KEY NOT NULL REFERENCES local_movie_roots(path) ON DELETE CASCADE,
    id TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16))))
);
INSERT INTO local_root_ids(path) SELECT path FROM local_movie_roots;
CREATE TRIGGER local_root_id_insert AFTER INSERT ON local_movie_roots BEGIN
    INSERT INTO local_root_ids(path) VALUES (NEW.path);
END;
CREATE VIEW library_view_sources AS
    SELECT 'movie:' || id AS source_key, title, path, '' AS owner FROM library_paths
    UNION ALL SELECT 'comic:' || id, title, path, '' FROM comic_library_paths
    UNION ALL SELECT 'photo:' || id, title, path, '' FROM photo_library_paths
    UNION ALL SELECT 'local:' || i.id, l.name, r.path, l.id FROM local_movie_roots r
        JOIN local_root_ids i ON i.path=r.path JOIN local_movie_libraries l ON l.id=r.library_id;
CREATE TRIGGER library_view_movie_removed AFTER DELETE ON library_paths BEGIN
    DELETE FROM library_view_paths WHERE source_key='movie:' || OLD.id;
END;
CREATE TRIGGER library_view_comic_removed AFTER DELETE ON comic_library_paths BEGIN
    DELETE FROM library_view_paths WHERE source_key='comic:' || OLD.id;
END;
CREATE TRIGGER library_view_photo_removed AFTER DELETE ON photo_library_paths BEGIN
    DELETE FROM library_view_paths WHERE source_key='photo:' || OLD.id;
END;
CREATE TRIGGER library_view_local_removed AFTER DELETE ON local_root_ids BEGIN
    DELETE FROM library_view_paths WHERE source_key='local:' || OLD.id;
END;
