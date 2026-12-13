-- Only record the selected extensions. Images and subtitles stay on disk.
CREATE TABLE local_sidecar_grants (
  library_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movie_libraries(id) ON DELETE CASCADE
);
CREATE TABLE local_sidecars (
  movie_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movies(id) ON DELETE CASCADE,
  library_id TEXT NOT NULL REFERENCES local_sidecar_grants(library_id) ON DELETE CASCADE,
  poster TEXT NOT NULL CHECK(poster IN ('','.jpg','.jpeg','.png')),
  subtitle TEXT NOT NULL CHECK(subtitle IN ('','.srt','.vtt'))
);
CREATE INDEX local_sidecars_library ON local_sidecars(library_id);
