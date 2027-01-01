-- NULL marks an explicit unlink. Future automatic passes respect it.
CREATE TABLE photo_model_actors (
  photo_id TEXT NOT NULL REFERENCES photo_books(id) ON DELETE CASCADE,
  model TEXT NOT NULL,
  actor_id INTEGER REFERENCES actors(id) ON DELETE RESTRICT,
  PRIMARY KEY(photo_id, model)
);
CREATE INDEX photo_model_actors_by_actor ON photo_model_actors(actor_id, photo_id);

CREATE TABLE actor_curation_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  subject TEXT NOT NULL,
  model TEXT NOT NULL,
  source TEXT NOT NULL,
  created_at TEXT NOT NULL,
  before_json TEXT NOT NULL,
  after_json TEXT NOT NULL
);
CREATE INDEX actor_curation_subject ON actor_curation_history(subject, model, id DESC);
