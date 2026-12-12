-- 活动影片既可能为 NULL 也可能为空串，不能依赖 trashed_at 前缀提供统一次序。
CREATE INDEX IF NOT EXISTS idx_movies_added_created_id ON movies(added_at DESC, created_at DESC, id ASC);

-- 只为影响整库分页成员及次序的变化递增，进度、评分和任务写入不使分页失效。
CREATE TABLE movie_list_revision (singleton INTEGER PRIMARY KEY CHECK(singleton=1), revision INTEGER NOT NULL);
INSERT INTO movie_list_revision VALUES (1, 0);
CREATE TRIGGER movie_list_insert AFTER INSERT ON movies BEGIN
  UPDATE movie_list_revision SET revision=revision+1;
END;
CREATE TRIGGER movie_list_delete AFTER DELETE ON movies BEGIN
  UPDATE movie_list_revision SET revision=revision+1;
END;
CREATE TRIGGER movie_list_reorder AFTER UPDATE OF id, trashed_at, added_at, created_at ON movies
WHEN NEW.id IS NOT OLD.id OR NEW.trashed_at IS NOT OLD.trashed_at OR NEW.added_at IS NOT OLD.added_at OR NEW.created_at IS NOT OLD.created_at BEGIN
  UPDATE movie_list_revision SET revision=revision+1;
END;
