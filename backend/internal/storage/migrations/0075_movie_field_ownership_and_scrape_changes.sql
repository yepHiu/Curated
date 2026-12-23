-- Track per-field provenance, protection, explicit-clear state, and scrape-batch diffs for movies.
CREATE TABLE movie_field_ownership (
  movie_id TEXT NOT NULL REFERENCES movies(id) ON DELETE CASCADE,
  field_name TEXT NOT NULL CHECK (field_name IN (
    'title', 'studio', 'summary', 'release_date', 'runtime_minutes',
    'director', 'rating', 'metadata_tags', 'actors'
  )),
  source_kind TEXT NOT NULL DEFAULT 'unknown',
  source_detail TEXT NOT NULL DEFAULT '',
  protected INTEGER NOT NULL DEFAULT 0 CHECK (protected IN (0, 1)),
  value_cleared INTEGER NOT NULL DEFAULT 0 CHECK (value_cleared IN (0, 1)),
  revision INTEGER NOT NULL DEFAULT 0 CHECK (revision >= 0),
  updated_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (movie_id, field_name)
);
CREATE INDEX idx_movie_field_ownership_movie ON movie_field_ownership(movie_id);

-- Backfill only explicit existing user display overrides so historical manual edits remain protected
-- without fabricating provenance for untouched scraped fields.
INSERT OR IGNORE INTO movie_field_ownership (movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at)
SELECT id, 'title', 'manual', '', 1, 0, 1, COALESCE(updated_at, '')
FROM movies WHERE TRIM(COALESCE(user_title, '')) != '';

INSERT OR IGNORE INTO movie_field_ownership (movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at)
SELECT id, 'studio', 'manual', '', 1, 0, 1, COALESCE(updated_at, '')
FROM movies WHERE TRIM(COALESCE(user_studio, '')) != '';

INSERT OR IGNORE INTO movie_field_ownership (movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at)
SELECT id, 'summary', 'manual', '', 1, 0, 1, COALESCE(updated_at, '')
FROM movies WHERE TRIM(COALESCE(user_summary, '')) != '';

INSERT OR IGNORE INTO movie_field_ownership (movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at)
SELECT id, 'release_date', 'manual', '', 1, 0, 1, COALESCE(updated_at, '')
FROM movies WHERE TRIM(COALESCE(user_release_date, '')) != '';

INSERT OR IGNORE INTO movie_field_ownership (movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at)
SELECT id, 'runtime_minutes', 'manual', '', 1, 0, 1, COALESCE(updated_at, '')
FROM movies WHERE user_runtime_minutes IS NOT NULL;

CREATE TABLE metadata_scrape_batches (
  id TEXT PRIMARY KEY,
  trigger_kind TEXT NOT NULL DEFAULT 'scrape',
  task_id TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT '',
  movie_count INTEGER NOT NULL DEFAULT 0,
  applied_count INTEGER NOT NULL DEFAULT 0,
  skipped_count INTEGER NOT NULL DEFAULT 0,
  reverted_count INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  finished_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_metadata_scrape_batches_created ON metadata_scrape_batches(created_at DESC, id DESC);

CREATE TABLE metadata_scrape_changes (
  id TEXT PRIMARY KEY,
  batch_id TEXT NOT NULL REFERENCES metadata_scrape_batches(id) ON DELETE CASCADE,
  movie_id TEXT NOT NULL REFERENCES movies(id) ON DELETE CASCADE,
  field_name TEXT NOT NULL,
  action TEXT NOT NULL CHECK (action IN ('applied', 'skipped_protected', 'unchanged')),
  before_value TEXT NOT NULL DEFAULT '',
  after_value TEXT NOT NULL DEFAULT '',
  before_source_kind TEXT NOT NULL DEFAULT 'unknown',
  before_source_detail TEXT NOT NULL DEFAULT '',
  before_protected INTEGER NOT NULL DEFAULT 0,
  before_cleared INTEGER NOT NULL DEFAULT 0,
  before_revision INTEGER NOT NULL DEFAULT 0,
  after_source_kind TEXT NOT NULL DEFAULT 'unknown',
  after_source_detail TEXT NOT NULL DEFAULT '',
  after_revision INTEGER NOT NULL DEFAULT 0,
  skip_reason TEXT NOT NULL DEFAULT '',
  reverted_at TEXT NOT NULL DEFAULT '',
  revert_batch_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX idx_metadata_scrape_changes_batch ON metadata_scrape_changes(batch_id, created_at, id);
CREATE INDEX idx_metadata_scrape_changes_movie ON metadata_scrape_changes(movie_id, field_name, created_at DESC);
