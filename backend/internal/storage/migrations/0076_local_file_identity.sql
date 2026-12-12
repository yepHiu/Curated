-- Historical entries acquire an identity on the first successful scan at
-- their known path. Multiple hard links can share the same identity.
CREATE TABLE local_file_identity (
  movie_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movies(id) ON DELETE CASCADE,
  file_key TEXT NOT NULL CHECK(length(file_key)>0)
);
