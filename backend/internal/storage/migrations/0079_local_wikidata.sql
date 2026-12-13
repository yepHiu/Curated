-- No network access is granted to existing libraries. Only a user-initiated
-- request can attach a public entity ID to a local movie.
CREATE TABLE local_wikidata_grants (
  library_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movie_libraries(id) ON DELETE CASCADE
);
CREATE TABLE local_wikidata (
  movie_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movies(id) ON DELETE CASCADE,
  library_id TEXT NOT NULL REFERENCES local_wikidata_grants(library_id) ON DELETE CASCADE,
  entity_id TEXT NOT NULL,
  title TEXT NOT NULL,
  description TEXT NOT NULL
);
CREATE INDEX local_wikidata_library ON local_wikidata(library_id);
DROP VIEW local_movie_catalog;
CREATE VIEW local_movie_catalog AS
SELECT m.id, m.library_id, COALESCE(NULLIF(m.user_title,''),NULLIF(n.title,''),w.title,m.title) AS title,
       COALESCE(NULLIF(n.year,0),m.year) AS year, m.favorite,m.rating,m.position_sec,m.duration_sec,
       COALESCE(n.external_id,'') AS external_id, n.movie_id IS NOT NULL AS has_nfo,
       COALESCE(sc.poster,'')<>'' AS has_poster, COALESCE(sc.subtitle,'')<>'' AS has_subtitle,
       g.library_id IS NOT NULL AS allow_wikidata, COALESCE(w.entity_id,'') AS wikidata_id,
       COALESCE(w.title,'') AS wikidata_title, COALESCE(w.description,'') AS wikidata_description
FROM local_movies m
LEFT JOIN local_nfo_metadata n ON n.movie_id=m.id AND n.library_id=m.library_id
LEFT JOIN local_sidecars sc ON sc.movie_id=m.id AND sc.library_id=m.library_id
LEFT JOIN local_wikidata_grants g ON g.library_id=m.library_id
LEFT JOIN local_wikidata w ON w.movie_id=m.id AND w.library_id=g.library_id;
