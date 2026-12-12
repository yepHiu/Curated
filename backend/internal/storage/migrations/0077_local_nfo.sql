-- Absence of a grant means filename-only scanning. Keep derived data apart
-- from filenames and user edits so revocation also works for offline files.
CREATE TABLE local_nfo_grants (
  library_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movie_libraries(id) ON DELETE CASCADE
);
CREATE TABLE local_nfo_metadata (
  movie_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movies(id) ON DELETE CASCADE,
  library_id TEXT NOT NULL REFERENCES local_nfo_grants(library_id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  year INTEGER NOT NULL,
  external_id TEXT NOT NULL
);
CREATE INDEX local_nfo_library ON local_nfo_metadata(library_id);
CREATE VIEW local_movie_catalog AS
SELECT m.id, m.library_id, COALESCE(NULLIF(m.user_title,''),NULLIF(n.title,''),m.title) AS title,
       COALESCE(NULLIF(n.year,0),m.year) AS year, m.favorite,m.rating,m.position_sec,m.duration_sec,
       COALESCE(n.external_id,'') AS external_id, n.movie_id IS NOT NULL AS has_nfo
FROM local_movies m LEFT JOIN local_nfo_metadata n ON n.movie_id=m.id AND n.library_id=m.library_id;
