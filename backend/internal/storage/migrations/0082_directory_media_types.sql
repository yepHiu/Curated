-- Older multi-directory sources keep their shared defaults and scan policy.
-- Per-directory overrides follow the root ID through a move.
CREATE TABLE local_root_categories (
    root_id TEXT PRIMARY KEY NOT NULL REFERENCES local_root_ids(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('video','anime','series'))
);
