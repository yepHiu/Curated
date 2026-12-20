ALTER TABLE scan_jobs ADD COLUMN import_manifest TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_scan_jobs_import_pending ON scan_jobs(created_at) WHERE import_manifest <> '';
