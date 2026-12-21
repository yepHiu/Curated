-- Legacy jobs keep their original recompute semantics. Empty keys never hit.
ALTER TABLE ai_tag_organization_jobs ADD COLUMN force_refresh INTEGER NOT NULL DEFAULT 1;
ALTER TABLE ai_tag_organization_jobs ADD COLUMN analysis_key TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_topic_analysis ADD COLUMN analysis_key TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_topic_analysis ADD COLUMN tag_revision INTEGER NOT NULL DEFAULT -1;
ALTER TABLE ai_tag_organization_items ADD COLUMN reused INTEGER NOT NULL DEFAULT 0;
