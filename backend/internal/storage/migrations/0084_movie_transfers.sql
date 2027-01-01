-- 文件清单不级联依赖影片。移除影片不应抹掉仍留在磁盘的副本记录。
CREATE TABLE movie_transfers (
 id TEXT PRIMARY KEY, source_id TEXT NOT NULL, target_id TEXT NOT NULL,
 payload TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE TABLE movie_transfer_items (
 job_id TEXT NOT NULL REFERENCES movie_transfers(id) ON DELETE CASCADE,
 movie_id TEXT NOT NULL, payload TEXT NOT NULL, PRIMARY KEY(job_id,movie_id)
);
-- 只拦截本任务已取得身份的文件。原路径被复用时允许按新文件处理。
CREATE TABLE movie_transfer_guards (
 path TEXT NOT NULL, os_id TEXT NOT NULL, size INTEGER NOT NULL, mtime INTEGER NOT NULL,
 job_id TEXT NOT NULL REFERENCES movie_transfers(id) ON DELETE CASCADE,
 active_target INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(path,job_id)
);
