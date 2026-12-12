-- Local indexes share backup and transaction boundaries with the legacy catalog.
-- They never enter the code-based movies table, its triggers or its provider jobs.
CREATE TABLE local_movie_libraries (
  id TEXT PRIMARY KEY NOT NULL CHECK(id <> 'legacy-movies'),
  name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(length(trim(name)) > 0),
  profile TEXT NOT NULL CHECK(profile IN ('filename','title-year')),
  auto_scan INTEGER NOT NULL DEFAULT 0 CHECK(auto_scan IN (0,1)),
  revision INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE local_movie_roots (
  library_id TEXT NOT NULL REFERENCES local_movie_libraries(id) ON DELETE CASCADE,
  path TEXT NOT NULL UNIQUE,
  PRIMARY KEY(library_id,path)
);
CREATE TABLE local_movies (
  id TEXT PRIMARY KEY NOT NULL,
  library_id TEXT NOT NULL,
  root TEXT NOT NULL,
  relative_path TEXT NOT NULL,
  title TEXT NOT NULL,
  year INTEGER NOT NULL,
  user_title TEXT NOT NULL DEFAULT '',
  favorite INTEGER NOT NULL DEFAULT 0,
  rating REAL NOT NULL DEFAULT 0 CHECK(rating BETWEEN 0 AND 5),
  position_sec REAL NOT NULL DEFAULT 0 CHECK(position_sec >= 0),
  duration_sec REAL NOT NULL DEFAULT 0 CHECK(duration_sec >= 0),
  UNIQUE(library_id,root,relative_path),
  FOREIGN KEY(library_id,root) REFERENCES local_movie_roots(library_id,path) ON DELETE RESTRICT
);
CREATE INDEX local_movies_by_title ON local_movies(library_id, title, id);
