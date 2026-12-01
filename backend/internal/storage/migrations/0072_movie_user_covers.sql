-- One user-set cover per movie. Scraped cover and thumb rows stay in media_assets.
-- full_blob is the detail image (original frame or baked composition).
-- wall_blob is the manual 2:3 crop used by poster cards.

CREATE TABLE IF NOT EXISTS movie_user_covers (
  movie_id TEXT PRIMARY KEY,
  source_kind TEXT NOT NULL CHECK (source_kind IN ('single_frame', 'composition')),
  frame_ids_json TEXT NOT NULL,
  layout_json TEXT NOT NULL DEFAULT '',
  crop_json TEXT NOT NULL,
  full_mime TEXT NOT NULL,
  full_blob BLOB NOT NULL,
  wall_mime TEXT NOT NULL,
  wall_blob BLOB NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY (movie_id) REFERENCES movies(id) ON DELETE CASCADE
);
