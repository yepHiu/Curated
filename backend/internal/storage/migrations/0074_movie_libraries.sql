-- Add ownership without updating or rebuilding movies, paths, files or progress.
-- A single library owns all legacy roots, including currently unavailable ones.
CREATE TABLE movie_libraries (
  id TEXT NOT NULL PRIMARY KEY,
  name TEXT NOT NULL CHECK (length(trim(name)) > 0),
  profile TEXT NOT NULL CHECK (profile = 'legacy')
);
INSERT INTO movie_libraries (id, name, profile) VALUES ('legacy-movies', 'Movies', 'legacy');

CREATE TABLE movie_library_roots (
  path_id TEXT NOT NULL PRIMARY KEY REFERENCES library_paths(id) ON DELETE CASCADE ON UPDATE CASCADE,
  library_id TEXT NOT NULL REFERENCES movie_libraries(id) ON DELETE RESTRICT
);
CREATE INDEX movie_library_roots_by_library ON movie_library_roots(library_id, path_id);
CREATE TABLE movie_library_items (
  movie_id TEXT NOT NULL PRIMARY KEY REFERENCES movies(id) ON DELETE CASCADE ON UPDATE CASCADE,
  library_id TEXT NOT NULL REFERENCES movie_libraries(id) ON DELETE RESTRICT
);
CREATE INDEX movie_library_items_by_library ON movie_library_items(library_id, movie_id);

INSERT INTO movie_library_roots SELECT id, 'legacy-movies' FROM library_paths;
INSERT INTO movie_library_items SELECT id, 'legacy-movies' FROM movies;

-- Older writers (scan, import and seeding) do not supply a library ID.
CREATE TRIGGER movie_library_root_insert AFTER INSERT ON library_paths BEGIN
  INSERT INTO movie_library_roots(path_id, library_id) VALUES(NEW.id, 'legacy-movies');
END;
CREATE TRIGGER movie_library_item_insert AFTER INSERT ON movies BEGIN
  INSERT INTO movie_library_items(movie_id, library_id) VALUES(NEW.id, 'legacy-movies');
END;
