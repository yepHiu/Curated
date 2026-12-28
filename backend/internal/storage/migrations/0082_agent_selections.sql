-- Each database has its own namespace, including when a server changes libraries.
CREATE TABLE agent_selection_scope (id TEXT PRIMARY KEY);
INSERT INTO agent_selection_scope VALUES (lower(hex(randomblob(16))));
CREATE TABLE agent_selections (
 code TEXT PRIMARY KEY, kind TEXT NOT NULL, count INTEGER NOT NULL,
 created INTEGER NOT NULL, expires INTEGER NOT NULL,
 request_id TEXT UNIQUE, fingerprint BLOB, revoke_hash BLOB
);
CREATE INDEX agent_selection_expiry ON agent_selections(expires) WHERE request_id IS NOT NULL;
CREATE INDEX agent_selection_rate ON agent_selections(created);
CREATE TABLE agent_selection_items (
 code TEXT NOT NULL REFERENCES agent_selections(code) ON DELETE CASCADE,
 ordinal INTEGER NOT NULL, merged INTEGER NOT NULL DEFAULT 0,
 movie_id TEXT REFERENCES movies(id) ON DELETE SET NULL,
 frame_id TEXT REFERENCES curated_frames(id) ON DELETE SET NULL,
 comic_id TEXT REFERENCES comic_books(id) ON DELETE SET NULL,
 photo_id TEXT REFERENCES photo_books(id) ON DELETE SET NULL,
 actor_id INTEGER REFERENCES actors(id) ON DELETE SET NULL,
 wishlist_id TEXT REFERENCES wishlist_items(id) ON DELETE SET NULL,
 PRIMARY KEY(code, ordinal)
);
CREATE INDEX selection_movie ON agent_selection_items(movie_id) WHERE movie_id IS NOT NULL;
CREATE INDEX selection_frame ON agent_selection_items(frame_id) WHERE frame_id IS NOT NULL;
CREATE INDEX selection_comic ON agent_selection_items(comic_id) WHERE comic_id IS NOT NULL;
CREATE INDEX selection_photo ON agent_selection_items(photo_id) WHERE photo_id IS NOT NULL;
CREATE INDEX selection_actor ON agent_selection_items(actor_id) WHERE actor_id IS NOT NULL;
CREATE INDEX selection_wishlist ON agent_selection_items(wishlist_id) WHERE wishlist_id IS NOT NULL;
