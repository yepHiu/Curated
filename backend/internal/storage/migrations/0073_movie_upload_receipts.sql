CREATE TABLE movie_import_receipts (
  upload_id TEXT PRIMARY KEY,
  task_id TEXT NOT NULL UNIQUE,
  result_json TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX idx_movie_import_receipts_expiry ON movie_import_receipts(expires_at);
