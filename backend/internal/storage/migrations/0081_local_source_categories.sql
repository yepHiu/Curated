-- Unclassified sources retain their original place in Video.
CREATE TABLE local_source_categories (
    library_id TEXT PRIMARY KEY NOT NULL REFERENCES local_movie_libraries(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('video', 'anime', 'series'))
);
