-- 回收和失联是相互独立的状态。原文件仍占用路径，重扫不能新建同路径副本。
ALTER TABLE movie_files ADD COLUMN trashed_at TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_files ADD COLUMN purge_pending INTEGER NOT NULL DEFAULT 0;
CREATE INDEX idx_movie_files_active ON movie_files(movie_id,trashed_at,part_index);
CREATE INDEX idx_movie_files_trash ON movie_files(trashed_at DESC,id) WHERE trashed_at<>'';
