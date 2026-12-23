-- Add file-level vanished status, filesystem identity, partial hash, and recovery candidates (REQ-0073 / REQ-0074).
ALTER TABLE movie_files ADD COLUMN status TEXT NOT NULL DEFAULT 'present' CHECK (status IN ('present', 'vanished'));
ALTER TABLE movie_files ADD COLUMN vanished_at TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN vanished_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN last_seen_at TEXT NOT NULL DEFAULT '';
-- Preserves the historical filesystem path when a vanished entry's original path is reused by a different version/cut.
ALTER TABLE movie_files ADD COLUMN original_location TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN file_size INTEGER NOT NULL DEFAULT 0;
ALTER TABLE movie_files ADD COLUMN file_mtime_ns INTEGER NOT NULL DEFAULT 0;
ALTER TABLE movie_files ADD COLUMN os_file_id TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN partial_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN duration_sec REAL NOT NULL DEFAULT 0;
ALTER TABLE movie_files ADD COLUMN resolution TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_movie_files_status ON movie_files(status, movie_id);
CREATE INDEX idx_movie_files_os_id ON movie_files(os_file_id) WHERE os_file_id != '';
CREATE INDEX idx_movie_files_partial_hash ON movie_files(file_size, partial_hash) WHERE partial_hash != '';

CREATE TABLE movie_file_recovery_candidates (
  id TEXT PRIMARY KEY,
  vanished_file_id TEXT NOT NULL REFERENCES movie_files(id) ON DELETE CASCADE,
  candidate_path TEXT NOT NULL,
  candidate_file_id TEXT NOT NULL DEFAULT '',
  candidate_size INTEGER NOT NULL DEFAULT 0,
  candidate_os_file_id TEXT NOT NULL DEFAULT '',
  candidate_partial_hash TEXT NOT NULL DEFAULT '',
  candidate_duration_sec REAL NOT NULL DEFAULT 0,
  candidate_resolution TEXT NOT NULL DEFAULT '',
  match_kind TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'rejected', 'expired')),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  resolved_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_recovery_candidates_status ON movie_file_recovery_candidates(status, created_at DESC);
CREATE INDEX idx_recovery_candidates_vanished ON movie_file_recovery_candidates(vanished_file_id, status);
