-- Reuse the live display field, without storing a second copy of media text.
CREATE TABLE movie_translation_cache (
 movie_id TEXT NOT NULL REFERENCES movies(id) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('title','summary')),
 cache_key TEXT NOT NULL,
 revision INTEGER NOT NULL,
 output_digest TEXT NOT NULL,
 PRIMARY KEY(movie_id,kind)
);
CREATE INDEX movie_translation_lookup ON movie_translation_cache(cache_key);
ALTER TABLE ai_organization_translations ADD COLUMN reused INTEGER NOT NULL DEFAULT 0;
CREATE INDEX ai_translation_pending ON ai_organization_translations(job_id,status,kind,movie_id);
